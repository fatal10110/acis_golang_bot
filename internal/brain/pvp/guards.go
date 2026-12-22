package pvp

import (
	"time"

	"github.com/fatal10110/acis_golang/shared/skill/formulas"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"

	modelskill "github.com/fatal10110/acis_golang/shared/model/skill"
)

// The guards against accidental karma (docs/pvp/guards.md, X4b): a karma-free
// opponent whose flag ends, or who leaves the arena, dies to the bot's direct
// hit as a PK, so the bot starts no damage step that could land after that,
// Esc-cancels the one in flight while the server still honours it, and drops
// its attack intention with a move. A player's DOT never kills, so DOTs and
// control always go. The area and pole rules of the same document are
// area.go's.
//
// Pacing: the only frames the guards send are one Esc per cast (escFor) and
// one disengage move, both under the kernel's frame pacer (FrameRate frames a
// second, burst 10); the stop waits on the cast's own end (Pvp.wakeBy) and
// the Esc on the server's honour window (escLead).

// Guard figures (docs/pvp/guards.md "Arena edge"): a watched opponent's run
// covers edgeSlack more than the time to landing; an Esc stops the bot's cast
// until escLead before its hit (network/targeting.go
// cancelCastForTargetCancel).
const (
	edgeSlack = 500 * time.Millisecond
	escLead   = 200 * time.Millisecond
	// unknownRunSpeed is the run speed of an opponent the bot has none for,
	// over any run speed of the classes before buffs (144).
	unknownRunSpeed = 150
	// launchSplitMin is the scaled hit time a cast must exceed for the server
	// to hold a player caster for the cool time after it (cast/controller.go
	// buildPlan).
	launchSplitMin = 410 * time.Millisecond
)

// hitTime is the predicted hit time of the bot's cast of skill
// (docs/pvp/layer.md "Interrupts"): the server's formulas.CastTime of the
// template hit time at cast speed for a magic skill or attack speed else, with
// the cut of a magic skill while a spiritshot is expected charged. A static
// hit time, a fusion channel and a timed signet stay as the template has
// them. A speed not known yet leaves the template time unscaled. 0 for a skill
// with no datapack entry.
func (p *Pvp) hitTime(skill int32) time.Duration {
	s, ok := p.skillData(skill)
	if !ok {
		return 0
	}
	hit, _ := p.castTimes(s)
	return hit
}

// castTimes is the hit and cool time of the bot's cast of s as the server
// plans it: formulas.CastTime at cast speed for a magic skill or attack speed
// else, with the spiritshot cut of a magic skill while one is expected
// charged. A static cast keeps both as the template has them.
func (p *Pvp) castTimes(s datapack.Skill) (hit, cool time.Duration) {
	hitMs, coolMs := int(s.HitTime.Milliseconds()), int(s.CoolTime.Milliseconds())
	if !staticCast(s) {
		speed := int(p.w.Self.PAtkSpd)
		if s.Magic {
			speed = int(p.w.Self.CastSpd)
		}
		if speed <= 0 {
			speed = formulas.AttackSpeedBase
		}
		hitMs, coolMs = formulas.CastTime(s.Magic, p.combat.SpiritshotCharged(), speed, speed, hitMs, coolMs)
	}
	return time.Duration(hitMs) * time.Millisecond, time.Duration(coolMs) * time.Millisecond
}

// staticCast reports whether the server leaves the timing of s as its template
// has it: a skill with a static hit time, and a fusion channel or a timed
// signet whatever the flag (cast/controller.go buildPlan, FusionTimeline).
func staticCast(s datapack.Skill) bool {
	typ := modelskill.SkillType(s.Type).Normalized()
	return s.StaticHitTime || typ == modelskill.SkillTypeFusion || typ == modelskill.SkillTypeSignetCastTime
}

// CastCool is the handler "castCool" of the bot's own cast answered: it records
// the cool time of the cast on its start (MagicSkillUse). The server keeps the
// caster casting through it, and an action sent then is answered ActionFailed
// and run at its end (SelfState.Casting; docs/pvp/server-casts.md). A cast whose
// hit time the packet carries is over launchSplitMin has one, so the hit time
// the server planned and not the predicted one gates it; the cool time itself
// is the predicted one (castTimes). Off: nothing.
func (p *Pvp) CastCool(e botclient.MagicSkillUse, now time.Time) {
	if p == nil || e.CasterID != p.w.Self.ObjectID || e.HitTime <= launchSplitMin {
		return
	}
	s, ok := p.skillData(e.SkillID)
	if !ok {
		return
	}
	if _, cool := p.castTimes(s); cool > 0 {
		p.w.Self.SetCoolEnd(now.Add(e.HitTime + cool))
	}
}

// rootCast is the bot's own last cast of a root skill: its target, when it
// lands, how long the root lasts, and whether the server told it resisted
// (139).
type rootCast struct {
	target   int32
	lands    time.Time
	lasts    time.Duration
	resisted bool
}

// rootLasts is how long skill's root lasts (its Root effect's time); ok is
// false for a skill that lands no root.
func (p *Pvp) rootLasts(skill int32) (time.Duration, bool) {
	s, ok := p.skillData(skill)
	if !ok {
		return 0, false
	}
	for _, e := range s.Effects {
		if e.Name == "Root" {
			return time.Duration(e.Time) * time.Second, true
		}
	}
	return 0, false
}

// rootCasted keeps the bot's own cast e (its target fixed to the player it was
// cast at) at now as a root's landing, which a later CharInfo confirms
// (rootSeen): Hooks.RootCast.
func (p *Pvp) rootCasted(e botclient.MagicSkillUse, now time.Time) {
	if lasts, ok := p.rootLasts(e.SkillID); ok {
		p.root = rootCast{target: e.TargetID, lands: now.Add(e.HitTime), lasts: lasts}
	}
}

// rootSeen keeps r's root from player id's CharInfo abnormal mask at now: a
// root bit turning on just after the bot's own root landed on it with no 139
// holds it for the root's duration from the landing; the bit gone ends it.
// Stun and sleep never count (a hit may end them): Hooks.RootSeen.
func (p *Pvp) rootSeen(id int32, r *Opponent, abnormal int32, now time.Time) {
	if abnormal&rootAbnormal == 0 {
		r.RootUntil = time.Time{}
		return
	}
	rc := p.root
	if r.Abnormal&rootAbnormal != 0 || rc.target != id || rc.resisted || now.Before(rc.lands.Add(-escLead)) || now.After(rc.lands.Add(rootLandSlack)) {
		return
	}
	r.RootUntil = rc.lands.Add(rc.lasts)
}

// rootHold is how long the root the bot landed on id still holds it at now.
func (p *Pvp) rootHold(id int32, now time.Time) time.Duration {
	r := p.opponents[id]
	if r == nil {
		return 0
	}
	return max(r.RootUntil.Sub(now), 0)
}

// blinking reports whether the flag guard holds damage on o (object id) at now
// (docs/pvp/guards.md "Flag guard"): a karma-free player or summon whose flag
// blinks (state 2), outside a duel or an Olympiad match, unless both stand in
// an arena or a running battlefield (PvP zones, where a kill is free) and
// unless the bot fights it as a mutual-war enemy (rule 6b: a kill is a PvP
// kill, docs/pvp/war.md "Guards").
func (p *Pvp) blinking(id int32, o *botclient.Object, now time.Time) bool {
	if o.Karma > 0 || o.PvPFlag != 2 || p.InDuel(now) || p.inOlympiad(now) || p.p.PvP.FightWar && p.AtWar(id) {
		return false
	}
	if v := p.karma.victim; p.pkVictim(v, now) && p.w.Object(v) == o {
		// The guards are off for PK mode's victim (docs/pvp/karma.md).
		return false
	}
	if p.hooks.FieldHolds != nil && p.hooks.FieldHolds(o.Position(now), now) {
		// Both in a running battlefield: no karma there (docs/pvp/siege.md
		// "Guards").
		return false
	}
	return !p.InArena(now) || p.arenaAt(o.Position(now)).Arena == 0
}

// edgeWatched is the arena opponent whose edge distance the arena-edge rule
// reads for o (object id) at now: o itself for a karma-free player, a summon's
// owner (the server credits its death by its owner's zone), nil outside the
// rule (no arena, a duel, karma). ok is false for one the bot may not hit at
// all: a summon whose owner is not in sight.
func (p *Pvp) edgeWatched(id int32, o *botclient.Object, now time.Time) (w *botclient.Object, ok bool) {
	if o.Karma > 0 || p.InDuel(now) || !p.InArena(now) {
		return nil, true
	}
	if o.Summon {
		owner := p.w.Object(p.playerNamed(p.owners[id]))
		return owner, owner != nil
	}
	return o, true
}

// runOf is o's run speed, unknownRunSpeed when none is known.
func runOf(o *botclient.Object) float64 {
	if o.RunSpeed <= 0 {
		return unknownRunSpeed
	}
	return float64(o.RunSpeed)
}

// edgeHeld reports whether a damage step landing in landing would risk an arena
// kill outside at now (docs/pvp/guards.md "Arena edge"): the watched opponent w
// is outside the bot's arena, or its edge distance does not exceed its run
// speed x (free time + edgeSlack), free time being landing less the time the
// bot's root still holds it; or the bot itself stands within arenaEdge of the
// edge.
func (p *Pvp) edgeHeld(id int32, w *botclient.Object, landing time.Duration, now time.Time) bool {
	own := p.arenaAt(p.w.Self.Position(now))
	at := p.arenaAt(w.Position(now))
	if at.Arena == 0 || at.Arena != own.Arena || own.Edge <= arenaEdge {
		return true
	}
	free := max(landing-p.rootHold(id, now), 0)
	return at.Edge <= runOf(w)*(free+edgeSlack).Seconds()
}

// damageHeld reports whether the guards hold a damage step on id landing in
// landing at now: the flag guard, or the arena-edge rule.
func (p *Pvp) damageHeld(id int32, landing time.Duration, now time.Time) bool {
	o := p.w.Object(id)
	if !guarded(o) {
		return false
	}
	if p.blinking(id, o, now) {
		return true
	}
	w, ok := p.edgeWatched(id, o, now)
	if !ok {
		return true
	}
	return w != nil && p.edgeHeld(id, w, landing, now)
}

// stepDamageHeld is damageHeld for the bot's step of skill: its predicted hit
// time is the landing. Hooks.DamageHeld.
func (p *Pvp) stepDamageHeld(id, skill int32, now time.Time) bool {
	return p.damageHeld(id, p.hitTime(skill), now)
}

// SwingHeld reports whether the guards hold the bot's swing at id at now: the
// flag guard or the arena edge for the swing's length, or the duel follow while
// the swing does not reach: combat's Hooks.SwingHeld. Off: no.
func (p *Pvp) SwingHeld(id int32, now time.Time) bool {
	if p == nil {
		return false
	}
	return p.damageHeld(id, p.w.SwingLength(), now) ||
		p.hooks.DuelHeld != nil && p.hooks.DuelHeld(id, now) && !p.MeleeInRange(id, now)
}

// MeleeInRange reports whether the bot's swing reaches id from where it stands
// at now: combat's Hooks.MeleeInRange. Off: no.
func (p *Pvp) MeleeInRange(id int32, now time.Time) bool {
	return p != nil && p.inReach(id, p.combat.AttackReach().Rng, now)
}

// guardState is the guards' memory: the opponent of the bot's attack intention
// (its last swing or damage cast, until a move drops it), the target of its
// last cast and whether that cast was a damage step, and the hit time of the
// cast an Esc already went for (one Esc per cast).
type guardState struct {
	intent     int32
	castOn     int32
	castDamage bool
	escFor     time.Time
	// selecting is the creature of the last selecting Action, sent at
	// selectAt.
	selecting int32
	selectAt  time.Time
	// clicked is the creature of the last Action packet, a select or an
	// attack: the one a 692 (frozen duellist) answers.
	clicked int32
	// stopping is the opponent of a stop under way: its disengage move still
	// goes once the Esc ended the cast, even with the cause gone.
	stopping int32
}

// SelectPending reports whether a selecting Action on id is still unanswered at
// now while the guards hold a swing at it: a second one would reach the server
// with id selected and attack it (late Esc, docs/pvp/guards.md "Flag guard"):
// combat's Hooks.SelectPending. Off: no.
func (p *Pvp) SelectPending(id int32, now time.Time) bool {
	if p == nil {
		return false
	}
	g := &p.guard
	return g.selecting == id && now.Sub(g.selectAt) < combat.CastTimeout && p.w.Target != id && p.SwingHeld(id, now)
}

// GuardSent keeps the guards' memory of action a sent at now: the sent hook
// "guardSent", which runs before "fightSent" (which reads castDamage). A cast
// counts as a damage step only on a creature the bot may fight (a heal on a
// party member is none, whatever the datapack lacks). Off: nothing.
func (p *Pvp) GuardSent(a Action, now time.Time) {
	if p == nil {
		return
	}
	g := &p.guard
	switch a.Kind() {
	case botclient.ActAttack:
		g.intent, g.clicked = a.Object(), a.Object()
	case botclient.ActCast:
		g.castOn = a.Object()
		g.castDamage = a.Object() != p.w.Self.ObjectID && p.damageStep(a.Skill()) && p.combat.MayFight(a.Object(), now)
		if g.castDamage {
			g.intent = a.Object()
		}
	case botclient.ActMove, botclient.ActSitStand:
		g.intent, g.stopping = 0, 0
	case botclient.ActSelect:
		g.selecting, g.selectAt, g.clicked = a.Object(), now, a.Object()
	case botclient.ActTargetCancel:
		g.escFor = p.w.Self.CastEnd()
	}
}

// casting reports whether the bot's own cast is in flight at now: asked for, or
// started and not hit yet.
func (p *Pvp) casting(now time.Time) bool {
	return p.w.Self.Landing(now) || p.combat.CastPending(now)
}

// guardDue is the player or summon the guards must stop on at now, 0 for none:
// the target of the bot's damage cast in flight, or of its attack intention,
// that it may no longer fight, whose flag blinks, that the arena edge or a
// duel's ground forbids, or that a pole swing would reach a bystander next to.
func (p *Pvp) guardDue(now time.Time) int32 {
	g := &p.guard
	id := g.intent
	inFlight := p.casting(now) && g.castDamage && g.castOn != p.w.Self.ObjectID
	if inFlight {
		id = g.castOn
	}
	o := p.w.Object(id)
	if !guarded(o) || o.Dead {
		return 0
	}
	if !p.combat.MayFight(id, now) || p.blinking(id, o, now) || p.groundStop(id, now) {
		return id
	}
	if id == g.intent && id == p.combat.EngagedOn() && p.PoleHeld(id, now) {
		return id
	}
	w, ok := p.edgeWatched(id, o, now)
	switch {
	case !ok:
		return id
	case w == nil:
		return 0
	}
	if id == g.intent && p.edgeHeld(0, w, p.w.SwingLength(), now) {
		return id
	}
	if inFlight && p.w.Self.Landing(now) && p.edgeHeld(id, w, p.w.Self.CastEnd().Sub(now), now) {
		return id
	}
	return 0
}

// groundStop is the duel ground's stop on id: the duel's, with the guards'
// intention.
func (p *Pvp) groundStop(id int32, now time.Time) bool {
	return p.hooks.DuelGroundStop != nil && p.hooks.DuelGroundStop(id, id == p.guard.intent, now)
}

// GuardRule is the rule "guard" (docs/pvp/guards.md "Stop"): it stops a fight
// the guards forbid with an Esc for the bot's own damage cast while the server
// still honours it (until escLead before its hit), a hold while a cast past
// that window lands, then a disengage move that drops the attack intention and
// the follow-up swing. It takes no reaction delay: the events that call for it
// wake the brain at the next frame (GuardWake). Pacing: one Esc per cast and
// one move, under the frame pacer. Off: no match.
func (p *Pvp) GuardRule(now time.Time) (Action, bool) {
	if p == nil {
		return Action{}, false
	}
	id := p.guardTarget(now)
	if id == 0 {
		return Action{}, false
	}
	g, s := &p.guard, &p.w.Self
	g.stopping = id
	if p.casting(now) {
		if g.castOn == id && g.castDamage && s.Landing(now) && now.Before(s.CastEnd().Add(-escLead)) && !g.escFor.Equal(s.CastEnd()) {
			var a Action
			a.SetKind(botclient.ActTargetCancel)
			a.SetPayload(botwire.EncodeRequestTargetCancel())
			return a, true
		}
		// Past the window (or answered with no MagicSkillUse yet): it lands;
		// the move goes first once it did.
		if s.Landing(now) && p.wakeBy != nil {
			p.wakeBy(s.CastEnd())
		}
		return Action{}, true
	}
	if g.intent != id {
		return Action{}, false
	}
	return p.combat.Disengage(now), true
}

// guardTarget is the opponent a guard stop is for at now: one due (guardDue),
// or the stop under way while its intention stays.
func (p *Pvp) guardTarget(now time.Time) int32 {
	if id := p.guardDue(now); id != 0 {
		return id
	}
	g := &p.guard
	if g.stopping != 0 && (g.stopping == g.intent || g.stopping == g.castOn && p.casting(now)) {
		return g.stopping
	}
	g.stopping = 0
	return 0
}

// GuardWake is when ev, received at now, wakes the brain for a guard stop (the
// source AddWake takes): at the next frame when it is an event the stop reads
// and one is due, at the frame a walk carries the arena opponent into the swing
// margin (EdgeCross) when none is due yet, zero otherwise. Off: zero.
func (p *Pvp) GuardWake(ev botclient.Event, now time.Time) time.Time {
	if p == nil {
		return time.Time{}
	}
	switch ev.(type) {
	case botclient.RelationChanged, botclient.CharInfo, botclient.MoveToLocation, botclient.MagicSkillUse, botclient.MagicSkillCanceled,
		botclient.TargetUnselected, botclient.StopMove, botclient.ValidateLocation, botclient.SystemMessage, botclient.UserInfo,
		botclient.JoinPledge, botclient.PledgeShowMemberListAll, botclient.PledgeShowMemberListDeleteAll:
		if p.guardTarget(now) != 0 {
			return now.Add(time.Second / botclient.FrameRate)
		}
		return p.EdgeCross(now)
	}
	return time.Time{}
}

// EdgeCross is the first frame after now at which the walk of the arena
// opponent the bot's attack intention watches brings it within the swing margin
// of the arena edge, or out of the arena, zero when it walks nowhere near: the
// kernel's Brain.edge, run after the decision's frame (walk.EdgeCross). Off:
// zero.
func (p *Pvp) EdgeCross(now time.Time) time.Time {
	if p == nil {
		return time.Time{}
	}
	id := p.guard.intent
	o := p.w.Object(id)
	if !guarded(o) || o.Dead {
		return time.Time{}
	}
	w, ok := p.edgeWatched(id, o, now)
	if !ok || w == nil {
		return time.Time{}
	}
	swing := p.w.SwingLength()
	return walk.EdgeCross(now, w, func(t time.Time) bool { return p.edgeHeld(0, w, swing, t) })
}

// guardClickedOn is the object the bot last clicked while a guard held a frozen
// duellist: Hooks.GuardClicked.
func (p *Pvp) guardClickedOn() int32 { return p.guard.clicked }
