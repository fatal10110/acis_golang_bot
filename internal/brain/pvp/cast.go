package pvp

import (
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The PvP cast order (docs/pvp/layer.md, X6): against a player the bot runs its
// row (the same Step list, gates and Melee policy) with its PvP row on top, in
// the PvP order: sustain under the long-cast rule, interrupts, control at a land
// rate of MinLand or more, the opener, then damage (finishers first once the pool
// estimate is under their expected damage), then the Melee policy. A caster whose
// root or slow landed on a melee opponent kites first. Every cast still goes
// through the one cast path (combat's TryStep): one at a time under the frame
// bucket, so the order adds no sender of its own; the kite walk goes through the
// walker's pacing.

// Cast order figures (docs/pvp/layer.md).
const (
	// MinLand is the least land rate, in percent (charmodel.LandRate), a control
	// step is cast at against a player.
	MinLand = 35
	// MinBreak is the least cast-break chance, in percent
	// (charmodel.CastBreakChance), a damage step's interrupt is used at.
	MinBreak = 30
	// worthyHit is the template hit time from which an opponent's sleep, root,
	// fear, mute or MDAM at the bot or its party is worth an interrupt.
	worthyHit = 3000 * time.Millisecond
	// kiteSlack is how much closer than its cast range a kiting caster lets a
	// melee opponent come before it walks out again; kitePoints is how many
	// stand points around the opponent the kite tries.
	kiteSlack  = 200
	kitePoints = 16
	// dotMask are the CharInfo abnormal bits of the HP DOTs: bleeding, poison and
	// flame.
	dotMask = 0x1 | 0x2 | 0x4000
	// targetHeight is the collision height the kite's line of sight is checked
	// at.
	targetHeight = 25
)

// worthyHeals are the skill types an opponent's cast is worth an interrupt by at
// anyone, worthyHostile those it is worth one by at the bot or its party from
// worthyHit on; controlTypes are the skill types of a control step and
// controlEffects the effects that make one of any type (Stun Attack is a PDAM
// landing a Stun).
var (
	worthyHeals    = map[string]bool{"HEAL": true, "HOT": true, "HEAL_PERCENT": true, "BALANCE_LIFE": true, "RESURRECT": true}
	worthyHostile  = map[string]bool{"SLEEP": true, "ROOT": true, "FEAR": true, "MUTE": true, "MDAM": true}
	controlTypes   = map[string]bool{"STUN": true, "SLEEP": true, "ROOT": true, "FEAR": true, "MUTE": true, "PARALYZE": true, "DEBUFF": true}
	controlEffects = map[string]bool{"Stun": true, "Sleep": true, "Root": true, "Fear": true, "Mute": true, "Paralyze": true}
)

// isControl reports whether s is a control skill: a control type, or one landing a
// control effect.
func isControl(s datapack.Skill) bool {
	return controlTypes[s.Type] || slices.ContainsFunc(s.Effects, func(e datapack.Effect) bool { return controlEffects[e.Name] })
}

// lands reports whether s is of type typ or lands an effect named name.
func lands(s datapack.Skill, typ, name string) bool {
	return s.Type == typ || slices.ContainsFunc(s.Effects, func(e datapack.Effect) bool { return e.Name == name })
}

// aborts reports whether s, landed, aborts its target's cast: a stun or a sleep
// (docs/pvp/server-casts.md "Cast break").
func aborts(s datapack.Skill) bool {
	return lands(s, "STUN", "Stun") || lands(s, "SLEEP", "Sleep")
}

// refKey is the reference opponent's class and whether it shoots a bow.
type refKey struct {
	class int32
	bow   bool
}

// ref is the engage estimate's reference opponent of class at level
// (TravelMap.RefFighter), cached per class and bow while level holds. The caller
// sets Row; ok is false without class's template.
func (p *Pvp) ref(class int32, bow bool, level int) (charmodel.Fighter, bool) {
	key := refKey{class, bow}
	if p.refs == nil || p.refsLevel != level {
		p.refs, p.refsLevel = make(map[refKey]charmodel.Fighter), level
	}
	if f, ok := p.refs[key]; ok {
		return f, true
	}
	f, ok := p.travel().RefFighter(class, bow, level)
	if !ok {
		return charmodel.Fighter{}, false
	}
	p.refs[key] = f
	return f, true
}

// Fighters are the bot, by its reported stats, and the reference opponent of
// player id's row: its class template at the bot's level in the grade-typical
// gear of that level, a bow where the row shoots (docs/pvp/model.md). ok is false
// without the bot's stats, the opponent's class template or a travel map. Off:
// none.
func (p *Pvp) Fighters(id int32) (bot, opp charmodel.Fighter, ok bool) {
	if p == nil {
		return bot, opp, false
	}
	m, o, s := p.travel(), p.w.Object(id), &p.w.Self
	if m == nil || o == nil {
		return bot, opp, false
	}
	self := p.combat.Profile()
	if self.MaxHP <= 0 || self.PAtkSpd <= 0 {
		return bot, opp, false
	}
	level := max(int(s.Level), 1)
	var row charmodel.Row
	if r := p.opponents[id]; r != nil {
		row = r.Row
	}
	if opp, ok = p.ref(o.ClassID, row.Shoots(), level); !ok {
		return bot, opp, false
	}
	opp.Row = row
	bot = charmodel.Fighter{Profile: self, MaxCP: float64(s.MaxCP), Level: level, CON: int(s.CON), MEN: int(s.MEN)}
	bot.Row, _ = charmodel.ClassRow(s.ClassID, view.BowEquipped(p.w, m))
	return bot, opp, true
}

// partyFight reports whether the bot fights in a party fight (partypvp).
func (p *Pvp) partyFight(now time.Time) bool {
	return p.hooks.PartyFight != nil && p.hooks.PartyFight(now)
}

// sleeps reports whether skill is a sleep (partypvp).
func (p *Pvp) sleeps(skill int32) bool { return p.hooks.Sleeps != nil && p.hooks.Sleeps(skill) }

// PvPCast is the PvP order over rot, the row's rotation, fighting player id at
// now (docs/pvp/layer.md "PvP order"): a cure or CP potion (pvpItem) and the
// break-off (breaksOff, breakAway) first, the kite walk, then the PvP row's steps
// and rot's (pvpSteps) in groups, each under the M10 gates (TryStep):
// self-target steps and sustain under the long-cast rule, interrupts, control
// steps that are due, the opener, finishers once the pool estimate is under their
// expected damage, the other attacks; a DOT step not while its own DOT still
// ticks on id (dotHolds). ok is false when none goes: the fight follows the Melee
// policy. It is combat's Hooks.PvPCast. Pacing: one cast or item a decision,
// under the frame pacer, the skill's reuse and the cast's answer wait. Off:
// none.
func (p *Pvp) PvPCast(id int32, rot []botclient.Step, underReserve bool, now time.Time) (Action, bool) {
	if p == nil {
		return Action{}, false
	}
	if a, ok := p.pvpItem(id, now); ok {
		return a, true
	}
	rot = pvpSteps(p.kitBuild().Kit.PvP, rot)
	if p.combat.Forced(id, now) && !p.AtWar(id) {
		// A clean player: only the non-debuff direct damage goes
		// (docs/pvp/karma.md "PK mode"). At mutual war every offensive skill
		// passes with ctrl (character_social.go OffensiveCastAllowed;
		// docs/pvp/war.md "Hunting").
		rot = p.pkSteps(rot)
	}
	st := p.combat.StepState(id, rot, now)
	if p.breaksOff(id, rot, st, now) {
		return p.breakAway(id, rot, st, now), true
	}
	if a, ok := p.kiteWalk(id, now); ok {
		return a, true
	}
	if len(rot) == 0 {
		return Action{}, false
	}
	first := func(pick func(botclient.Step) bool) (Action, bool) {
		for _, step := range rot {
			if !pick(step) {
				continue
			}
			if a, ok := p.combat.TryStep(id, step, st, underReserve, now); ok {
				return a, true
			}
		}
		return Action{}, false
	}
	for _, rank := range []int{combat.RankSelf, combat.RankSustain} {
		if a, ok := first(func(s botclient.Step) bool { return s.Rank() == rank && !p.LongCastHeld(s.Skill, now) }); ok {
			return a, true
		}
	}
	if a, ok := p.interruptCast(id, rot, st, underReserve, now); ok {
		return a, true
	}
	if st.Peel {
		if a, ok := first(func(s botclient.Step) bool { return s.Peel }); ok {
			return a, true
		}
	}
	bot, opp, fighters := p.Fighters(id)
	control := func(s botclient.Step) bool {
		sk, ok := p.skillData(s.Skill)
		return ok && s.Target == botclient.TargetEnemy && isControl(sk)
	}
	// In a party fight a sleep never goes on the bot's own target, which it hits
	// next: it goes on another enemy nobody hits (PartySleep).
	party := p.partyFight(now)
	if a, ok := first(func(s botclient.Step) bool {
		return s.Rank() == combat.RankAttack && control(s) && !(party && p.sleeps(s.Skill)) && p.controlDue(id, s.Skill, bot, opp, fighters, now)
	}); ok {
		return a, true
	}
	if p.hooks.PartySleep != nil {
		if a, ok := p.hooks.PartySleep(id, rot, underReserve, now); ok {
			return a, true
		}
	}
	attack := func(s botclient.Step) bool {
		return s.Rank() == combat.RankAttack && !control(s) && !p.dotHolds(id, s.Skill, now)
	}
	if a, ok := first(func(s botclient.Step) bool { return attack(s) && s.Opener }); ok {
		return a, true
	}
	if pool, ok := p.pool(id); ok && fighters {
		if a, ok := first(func(s botclient.Step) bool {
			sk, _ := p.skillData(s.Skill)
			return attack(s) && charmodel.SkillDamage(bot, sk, opp) >= pool
		}); ok {
			return a, true
		}
	}
	return first(attack)
}

// pvpSteps are the steps a row plays against a player (docs/pvp/rows.md: a row
// lists only what differs from M10): its PvP row's steps, then its rotation's
// steps of the skills the PvP row does not name, and its side casts on another
// attacker (TargetOtherAttacker, EO's Dryad Root), but its undead-only steps
// (Step.Undead), which never go at a player. A PvP row naming a skill plays it
// only as its own steps say (KN's Aggression only as a Peel, Ultimate Defense
// only vs M; a mystic opener's Vs gate).
func pvpSteps(pvp, rot []botclient.Step) []botclient.Step {
	out := slices.Clip(pvp)
	for _, st := range rot {
		if st.Undead {
			continue
		}
		if st.Target == botclient.TargetOtherAttacker || !slices.ContainsFunc(pvp, func(p botclient.Step) bool { return p.Skill == st.Skill }) {
			out = append(out, st)
		}
	}
	return out
}

// dotHolds reports whether the bot's DOT of skill (an HP or MP damage over time)
// it landed on player id still ticks at now: the step waits for it to wear off
// (docs/pvp/layer.md "PvP order"), as a control step does.
func (p *Pvp) dotHolds(id, skill int32, now time.Time) bool {
	s, ok := p.skillData(skill)
	r := p.opponents[id]
	if !ok || r == nil || !slices.ContainsFunc(s.Effects, func(e datapack.Effect) bool {
		return e.Name == "DamOverTime" || e.Name == "ManaDamOverTime"
	}) {
		return false
	}
	l, ok := r.fight.landed[skill]
	return ok && l.holds(r.Abnormal, now)
}

// pool is the pool estimate of player id (docs/pvp/layer.md "CP, cures, pool,
// break off"): its record's CP and HP, as last reported less the damage the bot
// dealt since (dealt). ok is false before any report of its HP.
func (p *Pvp) pool(id int32) (float64, bool) {
	r := p.opponents[id]
	if r == nil || r.MaxHP <= 0 {
		return 0, false
	}
	return float64(r.HP + r.CP), true
}

// controlDue reports whether the bot's control step of skill goes on player id at
// now (docs/pvp/layer.md "PvP order"): its effect does not hold id (a fresh
// opponent, or the effect wore off), a sleep or root id did not resist twice this
// fight, a sleep only under the sleep rule (sleepHolds), and its land rate of bot
// on opp, the reference opponent, is MinLand or more (unknown without fighters:
// the row decides as against a monster).
func (p *Pvp) controlDue(id, skill int32, bot, opp charmodel.Fighter, fighters bool, now time.Time) bool {
	s, ok := p.skillData(skill)
	r := p.opponents[id]
	if !ok || r == nil {
		return true
	}
	if l, ok := r.fight.landed[skill]; ok && l.holds(r.Abnormal, now) {
		return false
	}
	sleep := lands(s, "SLEEP", "Sleep")
	if (sleep || lands(s, "ROOT", "Root")) && r.fight.resists[skill] >= 2 {
		return false
	}
	if sleep && !p.sleepHolds(id, now) {
		return false
	}
	return !fighters || charmodel.LandRate(s, bot, opp) >= MinLand
}

// sleepHolds reports whether a holding sleep may go on player id at now
// (docs/pvp/layer.md "Sleep and damage"): every hit and DOT tick ends a sleep, so
// none while its CharInfo mask shows an HP DOT (bleeding, poison, flame) or a DOT
// the bot landed on it still ticks. That nobody hits it while it sleeps is the
// caller's to know: a Break sleep is followed by the flee (X6b), a party sleeps a
// target no member hits (X9).
func (p *Pvp) sleepHolds(id int32, now time.Time) bool {
	r := p.opponents[id]
	if r == nil || r.Abnormal&dotMask != 0 {
		return false
	}
	for _, l := range r.fight.landed {
		if l.dot && now.Before(l.until) {
			return false
		}
	}
	return true
}

// interruptCast is the interrupt the bot answers player id's last cast with at
// now (docs/pvp/layer.md "Interrupts"): on an interrupt-worthy cast still to land
// and not answered yet, the first Interrupt or Hold step on the enemy that lands
// in time (answersInTime) and goes (TryStep). At most one per opponent cast.
func (p *Pvp) interruptCast(id int32, rot []botclient.Step, st kit.StepState, underReserve bool, now time.Time) (Action, bool) {
	r := p.opponents[id]
	if r == nil {
		return Action{}, false
	}
	c := r.LastCast
	if !now.Before(c.Lands) || r.fight.answered.Equal(c.Lands) {
		return Action{}, false
	}
	cast, ok := p.interruptWorthy(c)
	if !ok {
		return Action{}, false
	}
	bot, opp, fighters := p.Fighters(id)
	st.Interrupt = true
	for _, step := range rot {
		if !step.Interrupt && !step.Hold || step.Target != botclient.TargetEnemy || !p.answersInTime(id, step.Skill, c, cast, bot, opp, fighters, now) {
			continue
		}
		if a, ok := p.combat.TryStep(id, step, st, underReserve, now); ok {
			r.fight.answered = c.Lands
			a.SetInterrupts(true)
			return a, true
		}
	}
	return Action{}, false
}

// interruptWorthy is the datapack entry of c, a player's cast, when it is worth
// an interrupt: a heal, HOT, percent heal or resurrection at anyone, or a sleep,
// root, fear, mute or MDAM of template hit time worthyHit or more at the bot or a
// party member.
func (p *Pvp) interruptWorthy(c CastSeen) (datapack.Skill, bool) {
	s, ok := view.SkillAt(p.travel(), c.Skill, c.Level)
	switch {
	case !ok:
		return s, false
	case worthyHeals[s.Type]:
		return s, true
	case worthyHostile[s.Type] && s.HitTime >= worthyHit:
		_, member := p.w.Party.Members[c.Target]
		return s, c.Target == p.w.Self.ObjectID || member
	}
	return s, false
}

// answersInTime reports whether the bot's step of skill answers cast c (its
// datapack entry cast) on player id in time at now: sent once the reaction delay
// from c's arrival passed (at most PvPReactMax), plus the walk into cast range
// and the step's own hit time (hitTime), a stun or sleep lands before c does; a
// damage step lands escLead before a magic c, with a cast-break chance of bot's
// expected damage against opp's MEN of MinBreak or more. No other step answers.
func (p *Pvp) answersInTime(id, skill int32, c CastSeen, cast datapack.Skill, bot, opp charmodel.Fighter, fighters bool, now time.Time) bool {
	s, ok := p.skillData(skill)
	if !ok {
		return false
	}
	walkFor, ok := p.walkTime(id, skill, now)
	if !ok {
		return false
	}
	start := now
	if react := c.At.Add(p.cfg.PvPReactMax); react.After(start) {
		start = react
	}
	done := start.Add(walkFor + p.hitTime(skill))
	switch {
	case aborts(s):
		return done.Before(c.Lands)
	case isDamageTypes[s.Type] && s.Power > 0:
		return cast.Magic && !done.After(c.Lands.Add(-escLead)) && fighters &&
			charmodel.CastBreakChance(charmodel.SkillDamage(bot, s, opp), opp.MEN) >= MinBreak
	}
	return false
}

// walkTime is how long the bot runs at now before its cast of skill reaches
// player id: none in range or for a skill cast with no approach, else the gap
// over its run speed. ok is false with no run speed known.
func (p *Pvp) walkTime(id, skill int32, now time.Time) (time.Duration, bool) {
	r, approach := p.combat.CastReach(skill)
	if !approach || p.inReach(id, r.Rng, now) {
		return 0, true
	}
	s, o := &p.w.Self, p.w.Object(id)
	if o == nil || s.RunSpeed <= 0 {
		return 0, false
	}
	gap := dist3(s.Position(now), o.Position(now)) - r.Rng - s.CollisionRadius - p.RadiusOf(id)
	return time.Duration(gap / float64(s.RunSpeed) * float64(time.Second)), true
}

// rangedRow reports whether the bot plays a caster's row or a bow branch: the rows
// that kite (docs/pvp/layer.md "Kite").
func (p *Pvp) rangedRow() bool {
	row, ok := charmodel.ClassRow(p.w.Self.ClassID, view.BowEquipped(p.w, p.travel()))
	return ok && row.Archetype() != charmodel.Melee
}

// kiting is the skill whose landing the bot kites player id on at now: a root or
// slow of its own holding a melee opponent while the bot plays a ranged row, the
// longest lasting first. ok is false for none.
func (p *Pvp) kiting(id int32, now time.Time) (skill int32, ok bool) {
	r := p.opponents[id]
	if r == nil || r.Archetype != charmodel.Melee || !p.rangedRow() {
		return 0, false
	}
	var until time.Time
	for sk, l := range r.fight.landed {
		if l.kites && !now.Before(l.at) && l.holds(r.Abnormal, now) && (l.until.After(until) || l.until.Equal(until) && sk < skill) {
			skill, until, ok = sk, l.until, true
		}
	}
	return skill, ok
}

// kiteWalk is the kite (docs/pvp/layer.md "Kite"): while the bot's root or slow
// holds melee player id at now (kiting) and id stands kiteSlack closer than that
// skill's cast range, a walk to a stand point at the cast range (kitePoint) before
// the next cast; a hold while that walk is on. ok is false when no walk is due, no
// stand point passes or Ultimate Defense holds the bot (immobile): the bot casts
// where it stands. Pacing: one walker segment a decision through the frame pacer
// (the walker states it).
func (p *Pvp) kiteWalk(id int32, now time.Time) (Action, bool) {
	skill, ok := p.kiting(id, now)
	o := p.w.Object(id)
	r, approach := p.combat.CastReach(skill)
	if !ok || o == nil || !approach || view.Immobile(p.w, now) {
		p.kite = Point{}
		return Action{}, false
	}
	s := &p.w.Self
	from, to := s.Position(now), o.Position(now)
	nav := p.walker != nil && p.walker.Nav() != nil
	if !nav && p.kite != (Point{}) && s.Moving(now) {
		return Action{}, true
	}
	if dist3(from, to) > r.Rng-kiteSlack {
		p.kite = Point{}
		return Action{}, false
	}
	rng := r.Rng - walk.Slop
	pt := p.kite
	if pt == (Point{}) || math.Abs(math.Sqrt(float64(dist2(pt, to)))-rng) > walk.SameDest {
		if pt, ok = p.kitePoint(from, to, rng, now); !ok {
			p.kite = Point{}
			return Action{}, false
		}
	}
	p.kite = pt
	if !nav {
		return moveAction(pt, from), true
	}
	a, st := p.walker.GoTo(pt, walk.Slop, walk.Ranged, now)
	if st == walk.Arrived || st == walk.Unreachable {
		p.kite = Point{}
		return Action{}, false
	}
	return a, true
}

// kitePoint is the kite's stand point rng from the opponent at to, the bot at
// from, at now: of kitePoints points around to, straight away from it first, then
// alternately to either side, the first that stays arenaEdge inside the bot's
// arena when it stands in one (the arena-edge guard holds damage nearer,
// docs/pvp/guards.md "Arena edge"), whose segment from the bot passes the duel
// ground and the monster clearance in a duel and the walker's straight-line
// check, and which sees to. ok is false when none does.
func (p *Pvp) kitePoint(from, to Point, rng float64, now time.Time) (Point, bool) {
	away := 0.0
	if from.X != to.X || from.Y != to.Y {
		away = math.Atan2(float64(from.Y-to.Y), float64(from.X-to.X))
	}
	own := p.arenaAt(from)
	for i := range kitePoints {
		off := float64((i+1)/2) * 2 * math.Pi / kitePoints
		if i%2 == 0 {
			off = -off
		}
		a := away + off
		pt := Point{X: to.X + int32(math.Round(rng*math.Cos(a))), Y: to.Y + int32(math.Round(rng*math.Sin(a))), Z: from.Z}
		if own.Arena != 0 {
			if at := p.arenaAt(pt); at.Arena != own.Arena || at.Edge <= arenaEdge {
				continue
			}
		}
		if p.duelGround(from, pt, now) && p.lineAndSight(from, pt, to) {
			return pt, true
		}
	}
	return Point{}, false
}

// lineAndSight reports whether the walker's straight-line check from from to pt
// passes and pt sees to; a bot with no walker passes.
func (p *Pvp) lineAndSight(from, pt, to Point) bool {
	if p.walker == nil {
		return true
	}
	w := p.walker.Size()
	return w.LineOpen(from, pt) && w.SightOpen(pt, to, targetHeight)
}
