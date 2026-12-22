package corpse

import (
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spoil"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Necromancer corpses (docs/servitors.md section 6): a monster's corpse takes a
// CORPSE_MOB skill only while it is younger than half its template's corpse
// time, checked when the cast commits (handler/target/target_predicates.go
// corpseTooOld; a spoiled or seeded corpse is exempt,
// target_handlers_corpse.go corpseMobCastRejection), and the skill consumes it
// on landing (cast/effects.go). The corpse rule casts the row's corpse summon,
// drain or Corpse Burst on a corpse that falls in reach; it never closes in to
// make one (owner answer 4, D51).

const (
	// margin is the corpse rule's safety margin on a corpse's window
	// (docs/servitors.md section 6, CorpseMargin): the cast must commit at
	// least this long before the window ends.
	margin = 500 * time.Millisecond
	// frameDelay is a cast request's way to the server: a wait in the frame
	// bucket plus the trip.
	frameDelay = 250 * time.Millisecond
	// burstRadius is Corpse Burst's skillRadius (skills/1100-1199.xml 1155)
	// when the travel map lacks it.
	burstRadius = 200
	// msgCorpseTooOld is the server's refusal of a CORPSE_MOB cast at a corpse
	// past half its corpse time (serverpackets/systemmessage.go
	// SystemMessageCorpseTooOldSkillNotUsed, network/magic_skill.go).
	msgCorpseTooOld = 1247
	// msgInvalidTarget is the refusal of a cast at a target that is no corpse
	// (any more).
	msgInvalidTarget = 109

	// castTimeout is how long combat holds a skill whose cast it sent (a
	// second copy of the unexported constant of combat, which holds it with
	// World.HoldSkill in CastSent): the 1247 handler lifts exactly that hold.
	castTimeout = 3 * time.Second
	// skillLifeDrain is Life Drain's id, which botclient does not export.
	skillLifeDrain int32 = 1090
)

// critSustain are the heals and drains the critical rule tries before its
// potions, a second copy of combat's list (rotation.go): the drain bound reads
// the steps of them.
var critSustain = []int32{
	botclient.SkillSelfHeal, botclient.SkillElementalHeal, botclient.SkillDivineHeal, botclient.SkillBattleRoar,
	botclient.SkillDrainHealth, botclient.SkillVampiricTouch, skillLifeDrain,
	botclient.SkillLifeLeech, botclient.SkillStealEssence, botclient.SkillVampiricClaw, botclient.SkillRevival,
}

// Point and Action are botclient's, as in the other packages.
type (
	Point  = botclient.Point
	Action = botclient.Action
)

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Travel is the travel map, nil for none: every corpse then lasts the
	// default corpse time and no summon is affordable.
	Travel *botclient.TravelMap
	// Build is the kernel's build fact.
	Build func() facts.Build
	// Combat is the combat the casts go through: nil while it is off, and the
	// rule then never matches.
	Combat *combat.Combat
	// Spoil is the spoil whose marks leave a corpse to the sweep: nil while it
	// is off, and no corpse is then spoiled.
	Spoil *spoil.Spoil
	// Pvp is the pvp world model Corpse Burst asks for bystanders and the
	// collision radii: nil while it is off, and the burst is then never cast
	// (it could hit a player the bot cannot see the guards of).
	Pvp *pvp.Pvp
	// Stand is the brain's one sit/stand toggle.
	Stand *kit.SitStand
}

// corpse is a monster's corpse in sight the corpse rule may cast on: where it
// lies and when its CORPSE_MOB window (half its template's corpse time from its
// death) closes.
type corpse struct {
	pos    Point
	cutoff time.Time
}

// Corpse is the corpses of one bot and the corpse rule.
type Corpse struct {
	w      *botclient.World
	travel *botclient.TravelMap
	build  func() facts.Build
	combat *combat.Combat
	spoil  *spoil.Spoil
	pvp    *pvp.Pvp
	stand  *kit.SitStand

	corpses map[int32]corpse
}

// New is the corpse feature of the bot in d.World.
func New(d Deps) *Corpse {
	return &Corpse{
		w: d.World, travel: d.Travel, build: d.Build, combat: d.Combat, spoil: d.Spoil, pvp: d.Pvp,
		stand: d.Stand, corpses: make(map[int32]corpse),
	}
}

// Died is the handler "corpse" of a Die: a monster's death opens its corpse's
// window, unless the corpse is spoiled (Die.Sweepable: the spoiler's or its
// party's sweep comes first) or the bot or another player spoiled it (the
// spoil feature's marks, which its own Die handler forgets after this one). A
// row with no corpse casts tracks nothing. Off: nothing.
func (c *Corpse) Died(e botclient.Die, now time.Time) {
	if c == nil {
		return
	}
	if !c.build().Kit.Corpse.Any() || e.Sweepable || c.spoil.Spoiled(e.ObjectID) {
		return
	}
	o := c.w.Object(e.ObjectID)
	if o == nil || o.Kind != botclient.KindNPC || !o.Attackable || o.Summon {
		return
	}
	// A template with no corpse time leaves its corpse (hostile_rewards.go
	// scheduleDecay): too rare to plan on, so it is not tracked.
	ct := c.travel.CorpseTime(o.NPCID)
	if ct <= 0 {
		return
	}
	c.prune(now)
	c.corpses[e.ObjectID] = corpse{pos: o.Position(now), cutoff: now.Add(ct / 2)}
}

// Message is the handler "corpse" of a SystemMessage: the server's refusal of a
// corpse cast in flight, for the corpse's age (1247) or as no corpse (109),
// drops the corpse. It runs before castOutcome, which ends the cast in flight
// on 109. On 1247 combat does not end the cast (nothing is in flight and the
// skill started no reuse, so the next corpse may be tried at once): it ends
// here, and the send's own hold of the skill is lifted. Off: nothing.
func (c *Corpse) Message(e botclient.SystemMessage, now time.Time) {
	if c == nil || e.ID != msgCorpseTooOld && e.ID != msgInvalidTarget || !c.combat.CastPending(now) {
		return
	}
	skill, object, at := c.combat.LastCast()
	if !c.build().Kit.Corpse.Has(skill) {
		return
	}
	delete(c.corpses, object)
	if e.ID != msgCorpseTooOld {
		return
	}
	// The hold is read before CastAnswered zeroes the time it is computed from.
	held := c.w.SkillReadyAt()
	if held[skill].Equal(at.Add(castTimeout)) {
		delete(held, skill)
	}
	c.combat.CastAnswered()
}

// OwnCast is the handler "corpse" of the bot's own cast answered: the skill
// consumes the corpse on landing, so a corpse skill of the row drops its
// target. Off: nothing.
func (c *Corpse) OwnCast(e facts.OwnCastAnswered) {
	if c != nil && c.build().Kit.Corpse.Has(e.Use.SkillID) {
		delete(c.corpses, e.Use.TargetID)
	}
}

// Forget is the handler "corpse" of a DeleteObject: the corpse is gone. Off:
// nothing.
func (c *Corpse) Forget(id int32) {
	if c != nil {
		delete(c.corpses, id)
	}
}

// prune forgets the corpses whose window ended at now or that left sight.
func (c *Corpse) prune(now time.Time) {
	for id, k := range c.corpses {
		if o := c.w.Object(id); o == nil || !o.Dead || !now.Before(k.cutoff) {
			delete(c.corpses, id)
		}
	}
}

// Rule is rule "corpse", right after "sweep" (docs/servitors.md section 6): the
// row's corpse summon on the nearest fresh corpse in reach while it wants a
// servitor (none stands: a dead one stays until its PetDelete, and the server
// refuses a second with 580) and carries the crystals; else its corpse drain
// under its sustain bound; else Corpse Burst on a corpse with two or more of
// its attackers around it. Its casts take 1.5 s, so it casts in a fight too. It
// stands up, waits out a cast in flight and selects the corpse; the server
// walks the bot into cast range (magic_skill.go walkToCastTarget), which the
// reach test (reaches) times inside the window.
//
// It sends Action and RequestMagicSkillUse through the frame bucket, one cast
// at a time: each waits for its MagicSkillUse or castTimeout, then the skill's
// 20 s reuse; a corpse refused for its age or as gone (1247, 109) is dropped,
// so no corpse is asked twice for those. Off, or with combat off: no match.
func (c *Corpse) Rule(now time.Time) (Action, bool) {
	if c == nil || c.combat == nil || len(c.corpses) == 0 {
		return Action{}, false
	}
	c.prune(now)
	skill, id := c.pick(now)
	if id == 0 {
		return Action{}, false
	}
	s := &c.w.Self
	switch {
	case s.Sitting:
		return c.stand.Action(now), true
	case s.Casting(now) || c.combat.CastPending(now):
		return Action{}, true
	case c.w.Target != id:
		return selectAction(id, s.Position(now)), true
	}
	return castAction(skill, id), true
}

// pick is the corpse cast the rule makes at now and its corpse, 0 and 0 for
// none: the summon, else the drain, else the burst.
func (c *Corpse) pick(now time.Time) (skill, id int32) {
	kit := c.build().Kit.Corpse
	if len(kit.Summons) > 0 && c.w.Servitor == nil {
		if ref := view.SummonFrom(c.w, c.travel, kit.Summons); ref.ID != 0 && c.ready(ref.ID, now) {
			if id := c.inReach(ref.ID, nil, now); id != 0 {
				return ref.ID, id
			}
		}
	}
	s := &c.w.Self
	if kit.Drain != 0 && below(s.HP, s.MaxHP, c.drainBound()) && c.ready(kit.Drain, now) {
		if id := c.inReach(kit.Drain, nil, now); id != 0 {
			return kit.Drain, id
		}
	}
	if kit.Burst != 0 && c.pvp != nil && c.ready(kit.Burst, now) {
		if id := c.inReach(kit.Burst, c.burstFits(kit.Burst), now); id != 0 {
			return kit.Burst, id
		}
	}
	return 0, 0
}

// ready reports whether the bot may cast corpse skill at now: it knows it, the
// skill is enabled and ready with its reagent, and the bot has the MP of it.
func (c *Corpse) ready(skill int32, now time.Time) bool {
	k, known := c.w.Skills[skill]
	if !known || k.Disabled || !c.combat.CastReady(skill, now) {
		return false
	}
	sk, ok := view.SkillData(c.w, c.travel, skill)
	return ok && int(c.w.Self.MP) >= sk.MPInitialConsume+sk.MPConsume
}

// drainBound is the row's sustain bound, the HP percent under which it drains a
// corpse: the highest SelfHPBelow of its heal and drain steps (critSustain), 0
// for none.
func (c *Corpse) drainBound() int {
	var pct int
	for _, st := range c.build().Kit.Rotation {
		if slices.Contains(critSustain, st.Skill) {
			pct = max(pct, st.SelfHPBelow)
		}
	}
	return pct
}

// inReach is the nearest corpse (ties to the lower object id) a cast of skill
// reaches in time at now (reaches) that fits passes (nil for any), 0 for none.
func (c *Corpse) inReach(skill int32, fits func(id int32, k corpse, now time.Time) bool, now time.Time) int32 {
	from := c.w.Self.Position(now)
	var best int32
	var bestD float64
	for id, k := range c.corpses {
		if !c.reaches(id, k, skill, now) || fits != nil && !fits(id, k, now) {
			continue
		}
		d := dist3(from, k.pos)
		if best == 0 || d < bestD || d == bestD && id < best {
			best, bestD = id, d
		}
	}
	return best
}

// reaches reports whether the bot's cast of skill on corpse k (object id)
// commits inside its window at now (docs/servitors.md section 6, "Reach"): the
// walk into cast range, distance - cast range - both collision radii, fits in
// what is left of the window less margin and frameDelay at the bot's speed.
func (c *Corpse) reaches(id int32, k corpse, skill int32, now time.Time) bool {
	left := k.cutoff.Sub(now) - margin - frameDelay
	if left <= 0 {
		return false
	}
	r, approach := c.combat.CastReach(skill)
	if !approach {
		return true
	}
	s := &c.w.Self
	gap := dist3(s.Position(now), k.pos) - r.Rng - s.CollisionRadius - c.pvp.RadiusOf(id)
	if gap <= 0 {
		return true
	}
	return gap <= float64(c.w.SpeedOf(s.ObjectID))*left.Seconds()
}

// burstFits is the Corpse Burst test of a corpse: two or more of the bot's
// attackers stand within skill's radius of it, and nobody else it could harm
// does (a monster not attacking the bot, a player bystander), so the burst
// pulls nothing new.
func (c *Corpse) burstFits(skill int32) func(id int32, k corpse, now time.Time) bool {
	radius := float64(burstRadius)
	if sk, ok := view.SkillData(c.w, c.travel, skill); ok && sk.Radius > 0 {
		radius = float64(sk.Radius)
	}
	return func(id int32, k corpse, now time.Time) bool {
		attackers := c.combat.Attackers(now)
		n := 0
		for oid, o := range c.w.Objects {
			if oid == id || o.Dead || dist3(k.pos, o.Position(now)) > radius+c.pvp.RadiusOf(oid) {
				continue
			}
			switch {
			case slices.Contains(attackers, oid):
				n++
			case o.Kind == botclient.KindNPC && o.Attackable:
				return false
			}
		}
		return n >= 2 && !c.pvp.Bystander(id, k.pos, radius, nil, now)
	}
}

// below reports whether cur is under pct percent of maxV; never for an unknown
// maximum.
func below(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 < int64(maxV)*int64(pct)
}

// dist3 is the 3D distance between a and b.
func dist3(a, b Point) float64 {
	dx, dy, dz := float64(a.X)-float64(b.X), float64(a.Y)-float64(b.Y), float64(a.Z)-float64(b.Z)
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// selectAction clicks id to select it.
func selectAction(id int32, from Point) Action {
	var a Action
	a.SetKind(botclient.ActSelect)
	a.SetPayload(botwire.EncodeAction(id, from))
	a.SetObject(id)
	return a
}

// castAction is the cast of skill on id.
func castAction(skill, id int32) Action {
	var a Action
	a.SetKind(botclient.ActCast)
	a.SetPayload(botwire.EncodeRequestMagicSkillUse(skill, false))
	a.SetObject(id)
	a.SetSkill(skill)
	return a
}
