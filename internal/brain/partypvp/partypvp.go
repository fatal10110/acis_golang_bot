package partypvp

import (
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// Point and Action are botclient's, named here for the signatures.
type (
	Point  = botclient.Point
	Action = botclient.Action
)

// Party PvP figures (docs/pvp/party.md), copies of botclient's (pvp_party.go).
const (
	// enemyHealerFor is how long a player seen healing an enemy stays the enemy
	// healer.
	enemyHealerFor = 60 * time.Second
	// pullHP is the HP percent under which a member pulls the party onto its
	// attacker.
	pullHP = 30
	// healerReach is how far from the bot an enemy healer is still targeted: as far
	// as the party's buffs reach, the party's fight.
	healerReach = partybuffer.BuffReachRange
	// behindDist is how far behind the leader, away from the enemies, the bot's
	// healer stands; behindSlack how far from that point it lets itself be before it
	// walks there again.
	behindDist  = 200
	behindSlack = 100
	// buffRetry is how long a buff waits before the same one goes out again on the
	// same target (the present support.go's buffRetry).
	buffRetry = time.Minute
)

// enemyHeals are the skill types of a cast that marks the enemy healer.
var enemyHeals = map[string]bool{"HEAL": true, "HOT": true, "HEAL_PERCENT": true, "BALANCE_LIFE": true}

// hit is a creature's last hit or hostile cast on the party: on whom (a member, or
// the bot itself) and when.
type hit struct {
	victim int32
	at     time.Time
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the travel map the skills are read from, and
	// the navigation whose absence has a healer walk in a straight line.
	Cfg *botclient.BrainConfig
	// Build is the kernel's build fact; nil is the empty build.
	Build func() facts.Build
	// Combat casts, fights and answers the facts of the fight, Pvp holds the
	// opponents and the cast order's gates, Orders says whom the bot assists, Buffer
	// the creature the leader last attacked and Buffs when a buff last went out; each
	// nil is that feature off.
	Combat *combat.Combat
	Pvp    *pvp.Pvp
	Orders *orders.Orders
	Buffer *partybuffer.PartyBuffer
	Buffs  *buffs.Buffs
	// Walker walks the healer to its place; nil is no walk.
	Walker *walk.Walker
	// Stand is the brain's one sit/stand toggle, nil for none.
	Stand *kit.SitStand
}

// PartyPvP is the party's PvP of one bot, owned by the brain's goroutine.
type PartyPvP struct {
	d Deps
	// hits are the party's hits by attacker, a player or summon outside the party,
	// and struck when the bot or a member last hit a creature (the sleep rule's "no
	// member hits").
	hits   map[int32]hit
	struck map[int32]time.Time
}

// New is the party PvP of the bot d describes.
func New(d Deps) *PartyPvP { return &PartyPvP{d: d} }

// on reports whether the value holds what a rule reads: a world.
func (p *PartyPvP) on() bool { return p != nil && p.d.World != nil }

// build is the build fact, the zero build without one.
func (p *PartyPvP) build() facts.Build {
	if p.d.Build == nil {
		return facts.Build{}
	}
	return p.d.Build()
}

// travel is the travel map, nil for none.
func (p *PartyPvP) travel() *botclient.TravelMap {
	if p.d.Cfg == nil {
		return nil
	}
	return p.d.Cfg.Travel
}

// inParty reports whether id is the bot or one of its party members.
func (p *PartyPvP) inParty(id int32) bool {
	return id == p.d.World.Self.ObjectID || view.PartyMate(p.d.World, id)
}

// assisted is whom the bot assists: the commander it was told to assist, else its
// party's leader when that is another.
// The panel's order first (Orders.Assisting), so a set without the orders feature
// still follows its party's leader.
func (p *PartyPvP) assisted() int32 {
	if id := p.d.Orders.Assisting(); id != 0 {
		return id
	}
	if pt := &p.d.World.Party; pt.In() && pt.LeaderID != p.d.World.Self.ObjectID {
		return pt.LeaderID
	}
	return 0
}

// PartyFight reports whether the bot fights as a party at now: in a party and out
// of a duel (a duel fights only its other side, docs/pvp/guards.md; a party duel's
// members each fight it by the duel row). It is pvp's Hooks.PartyFight. Off: no.
func (p *PartyPvP) PartyFight(now time.Time) bool {
	return p.on() && p.d.World.Party.In() && !p.d.Pvp.InDuel(now)
}

// Strike records attacker's hit or offensive cast on target at now: by the bot or
// a member, target was struck by the party (the sleep rule's "no member hits"); by a
// player or summon outside the party on the bot or a member, it is a party hit. It
// reports whether it was a party hit on a member other than the bot. It is pvp's
// Hooks.PartyStrike. Off: no.
func (p *PartyPvP) Strike(attacker, target int32, now time.Time) bool {
	if !p.on() {
		return false
	}
	if p.inParty(attacker) {
		if p.struck == nil {
			p.struck = make(map[int32]time.Time)
		}
		maps.DeleteFunc(p.struck, func(_ int32, at time.Time) bool { return now.Sub(at) > botclient.AttackerWindow })
		p.struck[target] = now
		return false
	}
	o := p.d.World.Object(attacker)
	if o == nil || !p.inParty(target) || o.Kind != botclient.KindPlayer && !o.Summon {
		return false
	}
	if p.hits == nil {
		p.hits = make(map[int32]hit)
	}
	maps.DeleteFunc(p.hits, func(_ int32, h hit) bool { return now.Sub(h.at) > botclient.AttackerWindow })
	p.hits[attacker] = hit{victim: target, at: now}
	return target != p.d.World.Self.ObjectID
}

// Forget drops what the party's PvP holds of object id, which left sight (pvp's
// Hooks.Forget). Off: nothing.
func (p *PartyPvP) Forget(id int32) {
	if p == nil {
		return
	}
	delete(p.hits, id)
	delete(p.struck, id)
}

// ForgetPet is pvp's Hooks.ForgetPet, an object announced as a non-summon: the party's
// PvP holds nothing to drop. The present brain's NPCInfo branch drops only what pvp
// itself keeps of a summon (its owner and heals), and keeps the hits and strikes, which
// expire with the attacker window; the hook is set so that every hook the feature owns is,
// and does nothing. Off: nothing.
func (p *PartyPvP) ForgetPet(int32) {}

// ForgetAll drops everything, the bot's own warp behind a loading screen
// (Hooks.ForgetAll). Off: nothing.
func (p *PartyPvP) ForgetAll() {
	if p == nil {
		return
	}
	clear(p.hits)
	clear(p.struck)
}

// struckBy reports whether the bot or a member hit id within the attacker window of
// now.
func (p *PartyPvP) struckBy(id int32, now time.Time) bool {
	at, ok := p.struck[id]
	return ok && now.Sub(at) <= botclient.AttackerWindow
}

// HealSeen marks caster, a player outside the party, as the enemy healer at now
// when its cast of skill at level is a heal (enemyHeals) landing on one of targets,
// another player of the party's enemy set, and reports whether it did. A target ONE
// heal names its target in MagicSkillUse; a target PARTY heal (1027 Group Heal, 1335
// Balance Life) names the caster there and its party only in MagicSkillLaunched's
// target list. It is pvp's Hooks.HealSeen. Off: no.
func (p *PartyPvP) HealSeen(caster, skill, level int32, targets []int32, now time.Time) bool {
	if !p.on() {
		return false
	}
	r := p.d.Pvp.Opponent(caster)
	if r == nil || p.inParty(caster) {
		return false
	}
	s, ok := view.SkillAt(p.travel(), skill, level)
	if !ok || !enemyHeals[s.Type] {
		return false
	}
	enemies := p.enemies(now)
	for _, id := range targets {
		if id != caster && slices.Contains(enemies, id) {
			r.HealedAt = now
			return true
		}
	}
	return false
}

// hitters are the party's hits within the attacker window of now by attacker, a
// summon's credited to its owner when in sight and fightable (SummonOwner), the
// latest per attacker.
func (p *PartyPvP) hitters(now time.Time) map[int32]hit {
	out := make(map[int32]hit)
	for id, h := range p.hits {
		if now.Sub(h.at) > botclient.AttackerWindow {
			continue
		}
		if o := p.d.World.Object(id); o != nil && o.Summon {
			if id = p.d.Pvp.SummonOwner(id, now); id == 0 {
				continue
			}
		}
		if old, ok := out[id]; !ok || h.at.After(old.at) {
			out[id] = h
		}
	}
	return out
}

// enemies are the party's enemy set at now by object id (docs/pvp/party.md
// "Enemies"): the players the bot may fight that hit it or a member within the
// attacker window (a summon's owner in sight for the summon), that healed one of
// those within enemyHealerFor, and the leader's target. None outside a party fight.
func (p *PartyPvP) enemies(now time.Time) []int32 {
	if !p.PartyFight(now) {
		return nil
	}
	var ids []int32
	add := func(id int32) {
		if o := p.d.World.Object(id); o != nil && o.Kind == botclient.KindPlayer && !slices.Contains(ids, id) && p.d.Combat.MayFight(id, now) {
			ids = append(ids, id)
		}
	}
	for id := range p.hitters(now) {
		add(id)
	}
	for id, r := range p.d.Pvp.Opponents() {
		if !r.HealedAt.IsZero() && now.Sub(r.HealedAt) <= enemyHealerFor {
			add(id)
		}
	}
	if t := p.d.Buffer.AssistTarget(now); t != 0 {
		add(t)
	}
	slices.Sort(ids)
	return ids
}

// enemyHealer is the enemy healer among enemies at now: the one seen healing an
// enemy last within enemyHealerFor, else the first of the Healer archetype (the
// prior), else 0.
func (p *PartyPvP) enemyHealer(enemies []int32, now time.Time) int32 {
	var id, prior int32
	var last time.Time
	for _, e := range enemies {
		r := p.d.Pvp.Opponent(e)
		switch {
		case r == nil:
		case !r.HealedAt.IsZero() && now.Sub(r.HealedAt) <= enemyHealerFor && r.HealedAt.After(last):
			id, last = e, r.HealedAt
		case prior == 0 && r.Archetype == charmodel.Healer:
			prior = e
		}
	}
	if id != 0 {
		return id
	}
	return prior
}

// partyHealer reports whether member id plays a Healer row (CL, EO, SO, BI, PP, EE,
// SE) by its party window class.
func (p *PartyPvP) partyHealer(id int32) bool {
	m := p.d.World.Party.Members[id]
	if m == nil {
		return false
	}
	row, ok := charmodel.ClassRow(m.ClassID, false)
	return ok && row.Archetype() == charmodel.Healer
}

// SelfHealer reports whether the bot is its party's healer: it plays a Healer row
// and its kit heals. It is combat's Hooks.SelfHealer. Off: no.
func (p *PartyPvP) SelfHealer() bool {
	if !p.on() {
		return false
	}
	row, ok := charmodel.ClassRow(p.d.World.Self.ClassID, false)
	return ok && row.Archetype() == charmodel.Healer && len(p.build().Kit.Heals) > 0
}

// Peels reports whether a Peel step goes on player id at now (docs/pvp/party.md
// "Peel"): in a party fight, id's last hit within the attacker window was on the
// party's leader (or the one the bot assists) or on a member playing a Healer row.
// It is combat's Hooks.Peels. Off: no.
func (p *PartyPvP) Peels(id int32, now time.Time) bool {
	if !p.PartyFight(now) {
		return false
	}
	h, ok := p.hitters(now)[id]
	if !ok || h.victim == p.d.World.Self.ObjectID {
		return false
	}
	return h.victim == p.d.World.Party.LeaderID || h.victim == p.assisted() || p.partyHealer(h.victim)
}

// peelReady reports whether a Peel step of the bot's PvP steps is ready at now.
func (p *PartyPvP) peelReady(now time.Time) bool {
	k := p.build().Kit
	return slices.ContainsFunc(pvp.Steps(k.PvP, k.Rotation), func(s botclient.Step) bool {
		return s.Peel && p.d.Combat.CastReady(s.Skill, now)
	})
}

// PartyFoe is the enemy the bot fights in a party fight at now, 0 for none
// (docs/pvp/party.md "The healer first"): with a Peel step ready the enemy hitting
// its healer or leader; else the enemy healer within healerReach; else the latest
// attacker of a member (or the bot) under pullHP; else the leader's target; else the
// latest attacker of the party. It is combat's D71 interface Hooks.PartyFoes. Off:
// none.
func (p *PartyPvP) PartyFoe(now time.Time) int32 {
	if !p.on() {
		return 0
	}
	enemies := p.enemies(now)
	if len(enemies) == 0 {
		return 0
	}
	if p.peelReady(now) {
		if i := slices.IndexFunc(enemies, func(id int32) bool { return p.Peels(id, now) }); i >= 0 {
			return enemies[i]
		}
	}
	if h := p.enemyHealer(enemies, now); h != 0 && p.d.Pvp.InReach(h, healerReach, now) {
		return h
	}
	hits := p.hitters(now)
	var pull, last int32
	var pullAt, lastAt time.Time
	for _, id := range enemies {
		h, ok := hits[id]
		if !ok {
			continue
		}
		if hp, maxHP := view.Vitals(p.d.World, h.victim); hp > 0 && below(hp, maxHP, pullHP) && h.at.After(pullAt) {
			pull, pullAt = id, h.at
		}
		if h.at.After(lastAt) {
			last, lastAt = id, h.at
		}
	}
	if pull != 0 {
		return pull
	}
	if t := p.d.Buffer.AssistTarget(now); t != 0 && slices.Contains(enemies, t) {
		return t
	}
	return last
}

// FightRule is rule "party fight": it fights the party's enemy (PartyFoe) in a
// party fight, standing up first and waiting out a cast in flight before it turns to
// another target. The bot's healer does not: it stands behind the leader
// (healerStand). Off: no match.
func (p *PartyPvP) FightRule(now time.Time) (Action, bool) {
	if !p.on() {
		return Action{}, false
	}
	if p.SelfHealer() {
		return p.healerStand(now)
	}
	id := p.PartyFoe(now)
	if id == 0 {
		return Action{}, false
	}
	s := &p.d.World.Self
	switch {
	case s.Sitting:
		return p.toggle(now), true
	case (s.Casting(now) || p.d.Combat.CastPending(now)) && p.d.World.Target != id:
		return Action{}, true
	}
	return p.d.Combat.Fight(id, now), true
}

// toggle is the sit/stand toggle of the kernel, nothing without one.
func (p *PartyPvP) toggle(now time.Time) Action {
	if p.d.Stand == nil {
		return Action{}
	}
	return p.d.Stand.Action(now)
}

// healerStand is the bot's healer's place in a party fight at now (docs/pvp/party.md
// "The bot's healer"): behindDist behind the leader, away from the middle of the
// enemies in sight, walked to while farther than behindSlack from it, and held there
// instead of fighting. ok is false with no enemy, no leader in sight, or an attacker
// on the bot itself, which it fights back (rule "attacked"). Pacing: one walker
// segment a decision through the frame pacer.
func (p *PartyPvP) healerStand(now time.Time) (Action, bool) {
	w := p.d.World
	enemies := p.enemies(now)
	lead := w.Object(p.assisted())
	if len(enemies) == 0 || lead == nil || len(p.d.Combat.Attackers(now)) > 0 {
		return Action{}, false
	}
	var cx, cy float64
	n := 0
	for _, id := range enemies {
		if o := w.Object(id); o != nil {
			pos := o.Position(now)
			cx, cy, n = cx+float64(pos.X), cy+float64(pos.Y), n+1
		}
	}
	l := lead.Position(now)
	dx, dy := float64(l.X)-cx/float64(n), float64(l.Y)-cy/float64(n)
	d := math.Hypot(dx, dy)
	s := &w.Self
	switch {
	case s.Sitting:
		return p.toggle(now), true
	case s.Casting(now) || p.d.Combat.CastPending(now) || d < 1:
		return Action{}, true
	}
	to := Point{X: l.X + int32(math.Round(dx/d*behindDist)), Y: l.Y + int32(math.Round(dy/d*behindDist)), Z: l.Z}
	from := s.Position(now)
	if horizontal2(from, to) <= behindSlack*behindSlack {
		return Action{}, true
	}
	if p.d.Cfg == nil || p.d.Cfg.Nav == nil {
		if s.Moving(now) {
			return Action{}, true
		}
		return botclient.MoveAction(to, from), true
	}
	if p.d.Walker == nil {
		return Action{}, false
	}
	a, st := p.d.Walker.GoTo(to, walk.Slop, walk.Follow, now)
	if st == walk.Unreachable {
		return Action{}, false
	}
	return a, true
}

// BuffRule is rule "party buff": it puts up the PvP row's self buffs gated by
// archetype (a TargetSelf step with Vs, no HP gate) against the party's enemy set at
// now (docs/pvp/party.md "The bot's healer"): due while an enemy of one of those
// archetypes is in the set and the step's gates pass against it. The bot's healer
// casts 1035 Mental Shield on every patient (the support gate's), another bot on
// itself (a tank's 112 Deflect Arrow against archers). Each goes under the stack
// rule (BuffDue) and buffRetry. Off: no match.
func (p *PartyPvP) BuffRule(now time.Time) (Action, bool) {
	if !p.on() {
		return Action{}, false
	}
	enemies := p.enemies(now)
	if len(enemies) == 0 {
		return Action{}, false
	}
	k := p.build().Kit
	self := p.d.World.Self.ObjectID
	for _, step := range k.PvP {
		if step.Target != botclient.TargetSelf || len(step.Vs) == 0 || step.SelfHPBelow > 0 || step.SelfHPAbove > 0 ||
			step.Idle || step.Peel || step.Break || step.Interrupt || !p.d.Combat.CastReady(step.Skill, now) {
			continue
		}
		i := slices.IndexFunc(enemies, func(id int32) bool {
			r := p.d.Pvp.Opponent(id)
			return r != nil && slices.Contains(step.Vs, r.Archetype)
		})
		if i < 0 || !kit.Passes(step, p.d.Combat.StepState(enemies[i], k.PvP, now)) {
			continue
		}
		on := []int32{self}
		if step.Skill == botclient.SkillMentalShield && p.SelfHealer() {
			on = p.d.Combat.Patients(now)
		}
		// A buff of target ONE lands on the selected creature: the bot selects the
		// patient, itself included, first.
		sk, _ := view.SkillData(p.d.World, p.travel(), step.Skill)
		for _, id := range on {
			if !p.d.Combat.BuffDue(id, step.Skill, now) || now.Sub(p.d.Buffs.BuffedAt(id, step.Skill)) < buffRetry {
				continue
			}
			return p.d.Combat.CastOn(id, step.Skill, sk.Target != "SELF", now), true
		}
	}
	return Action{}, false
}

// PartySleep is the side sleep of a party fight (docs/pvp/layer.md "Sleep and
// damage", docs/pvp/party.md), pvp's Hooks.PartySleep: fighting id at now, a ready
// sleep control step of rot goes on another enemy of the set that neither the bot
// nor a member struck within the attacker window (never the healer being hit), under
// the control rules against it (ControlDue: no DOT on it, not resisted twice,
// MinLand) and the step's gates. It selects that enemy first and casts once it is
// selected (Combat.SideCastOn). Off: none.
func (p *PartyPvP) PartySleep(id int32, rot []botclient.Step, underReserve bool, now time.Time) (Action, bool) {
	if !p.on() || underReserve || !p.PartyFight(now) {
		return Action{}, false
	}
	enemies := p.enemies(now)
	for _, step := range rot {
		s, ok := view.SkillData(p.d.World, p.travel(), step.Skill)
		if !ok || step.Target != botclient.TargetEnemy || step.Rank() != combat.RankAttack || step.Idle || step.Interrupt || step.Break || step.Peel ||
			!pvp.Lands(s, "SLEEP", "Sleep") || !p.d.Combat.CastReady(step.Skill, now) {
			continue
		}
		for _, e := range enemies {
			if e == id || p.struckBy(e, now) || p.d.Pvp.StepHeld(e, step.Skill, now) || !kit.Passes(step, p.d.Combat.StepState(e, rot, now)) {
				continue
			}
			if bot, opp, fighters := p.d.Pvp.Fighters(e); !p.d.Pvp.ControlDue(e, step.Skill, bot, opp, fighters, now) {
				continue
			}
			return p.d.Combat.SideCastOn(e, step.Skill, now)
		}
	}
	return Action{}, false
}

// Sleeps reports whether skill puts its target to sleep: pvp's Hooks.Sleeps. Off:
// no.
func (p *PartyPvP) Sleeps(skill int32) bool {
	if !p.on() {
		return false
	}
	s, ok := view.SkillData(p.d.World, p.travel(), skill)
	return ok && pvp.Lands(s, "SLEEP", "Sleep")
}

// below reports whether cur is under pct percent of maxV.
func below(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 < int64(maxV)*int64(pct)
}

// horizontal2 is the squared horizontal distance between a and b.
func horizontal2(a, b Point) int64 {
	dx, dy := int64(a.X)-int64(b.X), int64(a.Y)-int64(b.Y)
	return dx*dx + dy*dy
}
