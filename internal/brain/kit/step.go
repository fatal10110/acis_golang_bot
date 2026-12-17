package kit

import (
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// StepState is what a step's gates read at one decision.
type StepState struct {
	// Weapon is the worn weapon's datapack kind, "" with none worn or none
	// known; Shield is whether a shield is worn.
	Weapon string
	Shield bool
	// HP, MaxHP, MP and MaxMP are the bot's; TargetHP and TargetMaxHP the
	// target's, both 1 while unseen.
	HP, MaxHP, MP, MaxMP  int32
	TargetHP, TargetMaxHP int32
	// Dist is the distance to the target.
	Dist int32
	// Attackers are the attackers the bot may fight; Charges its force
	// charges and MaxCharges the most its charging skill (the first
	// ChargeToMax step's) holds at the level the bot knows, 0 unknown.
	Attackers           int
	Charges, MaxCharges int
	InCombat            bool
	// Fresh is whether no attack of the bot has gone out on the target;
	// Spoilable whether a Spoil step may cast on it.
	Fresh, Spoilable bool
	// Undead is whether the target is an undead monster (Step.Undead).
	Undead bool
	// DebuffFloor is the persona's DebuffFloor (Step.Debuff).
	DebuffFloor int
	// Player is whether the target is a player, Vs its archetype (Melee when
	// unknown); Interrupt is set in the PvP order's interrupt pass,
	// Breaking while the bot breaks off, Peel on an enemy attacking the
	// bot's healer or leader.
	Player                    bool
	Vs                        charmodel.Archetype
	Interrupt, Breaking, Peel bool
	// Onced are the skills the server took a cast of on the target since
	// the bot took it as its target: a Once step's skill among them does not
	// go again.
	Onced []int32
	// MonsterOnly are the skills of the steps that do nothing to a player,
	// set only against one: their steps do not go.
	MonsterOnly []int32
}

// below reports whether cur is under pct percent of maxV; never for an
// unknown maximum.
func below(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 < int64(maxV)*int64(pct)
}

// above reports whether cur is over pct percent of maxV; never for an
// unknown maximum.
func above(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 > int64(maxV)*int64(pct)
}

// Passes reports whether every gate of s holds in st. Target is not a gate:
// the fight picks the target by it.
func Passes(s botclient.Step, st StepState) bool {
	if len(s.Weapons) > 0 && !slices.ContainsFunc(s.Weapons, func(k string) bool {
		return k == "SHIELD" && st.Shield || k != "SHIELD" && k == st.Weapon
	}) {
		return false
	}
	switch {
	case s.MinTargetHP > 0 && below(st.TargetHP, st.TargetMaxHP, s.MinTargetHP),
		s.SelfHPBelow > 0 && !below(st.HP, st.MaxHP, s.SelfHPBelow),
		s.SelfHPAbove > 0 && !above(st.HP, st.MaxHP, s.SelfHPAbove),
		s.MPAbove > 0 && !above(st.MP, st.MaxMP, s.MPAbove),
		s.MPBelow > 0 && !below(st.MP, st.MaxMP, s.MPBelow),
		s.Within > 0 && st.Dist > s.Within,
		s.Beyond > 0 && st.Dist <= s.Beyond,
		s.Attackers > 0 && st.Attackers < s.Attackers,
		s.Charges > 0 && st.Charges < s.Charges,
		s.ChargeToMax && st.Charges >= st.MaxCharges,
		s.Idle && st.InCombat,
		s.Opener && !st.Fresh,
		s.Once && slices.Contains(st.Onced, s.Skill),
		s.Spoil && !st.Spoilable,
		s.Undead && !st.Undead,
		s.Debuff && !st.Player && st.DebuffFloor > 0 && below(st.TargetHP, st.TargetMaxHP, st.DebuffFloor),
		slices.Contains(st.MonsterOnly, s.Skill),
		len(s.Vs) > 0 && (!st.Player || !slices.Contains(s.Vs, st.Vs)),
		s.PvP && !st.Player,
		s.Interrupt && !st.Interrupt,
		s.Hold && st.Player && !st.Interrupt && (st.Vs == charmodel.Caster || st.Vs == charmodel.Healer),
		s.Break && !st.Breaking,
		s.Peel && !st.Peel:
		return false
	}
	return true
}

// StepFeed is what a step's state reads of the features, which keep it: the
// values the owner computes for every decision, and the calls it makes only
// where the state needs them (against a player, with a gated step in the
// list), as the present brain does. A nil call reads as its zero.
type StepFeed struct {
	// Attackers is the number of attackers the bot may fight.
	Attackers int
	// DebuffFloor is the persona's DebuffFloor.
	DebuffFloor int
	// Opened and Engaged are the targets the bot has attacked and clicked:
	// the target is fresh while it is neither.
	Opened, Engaged int32
	// OnceTarget and OnceSkills are the skills the server took a cast of on
	// the target the bot took.
	OnceTarget int32
	OnceSkills []int32
	// Spoilable is whether a Spoil step may cast on the target; fresh is its
	// freshness. Called on every fill.
	Spoilable func(id int32, fresh bool) bool
	// MonsterOnly is whether skill's step does nothing to a player. Called
	// per step against a player.
	MonsterOnly func(skill int32) bool
	// Archetype is the PvP opponent id's archetype, false for an unknown
	// one. Called against a player.
	Archetype func(id int32) (charmodel.Archetype, bool)
	// Peels is whether id is an enemy attacking the bot's healer or leader.
	// Called against a player.
	Peels func(id int32, now time.Time) bool
	// Worn is the kind of the weapon the bot wields, FIST with none and ""
	// for one the travel map does not know, and whether it wears a shield.
	// Called only when a step has a weapon gate.
	Worn func() (kind string, shield bool)
}

// FillStepState is the state the gates of steps read at now, fighting id.
func FillStepState(w *botclient.World, travel *botclient.TravelMap, feed StepFeed, id int32, steps []botclient.Step, now time.Time) StepState {
	s := &w.Self
	from := s.Position(now)
	st := StepState{
		HP: s.HP, MaxHP: s.MaxHP, MP: s.MP, MaxMP: s.MaxMP, TargetHP: 1, TargetMaxHP: 1,
		Attackers: feed.Attackers, InCombat: s.InCombat, Fresh: feed.Opened != id && feed.Engaged != id,
		Charges: int(s.Charges), DebuffFloor: feed.DebuffFloor,
	}
	if feed.Spoilable != nil {
		st.Spoilable = feed.Spoilable(id, st.Fresh)
	}
	if feed.OnceTarget == id {
		st.Onced = feed.OnceSkills
	}
	if o := w.Object(id); o != nil && o.Kind == botclient.KindPlayer {
		// No Spoil on a player: the server spoils only a monster
		// (handler/skill/spoil.go), so it would waste the cast.
		st.Player, st.Spoilable = true, false
		if feed.MonsterOnly != nil {
			for _, x := range steps {
				if feed.MonsterOnly(x.Skill) {
					st.MonsterOnly = append(st.MonsterOnly, x.Skill)
				}
			}
		}
		if feed.Archetype != nil {
			if v, ok := feed.Archetype(id); ok {
				st.Vs = v
			}
		}
		if feed.Peels != nil {
			st.Peel = feed.Peels(id, now)
		}
	}
	if i := slices.IndexFunc(steps, func(x botclient.Step) bool { return x.ChargeToMax }); i >= 0 {
		sk := steps[i].Skill
		st.MaxCharges = travel.MaxChargesOf(sk, w.Skills[sk].Level)
	}
	if o := w.Objects[id]; o != nil {
		if o.MaxHP > 0 {
			st.TargetHP, st.TargetMaxHP = o.HP, o.MaxHP
		}
		st.Dist = int32(math.Sqrt(float64(dist2(from, o.Position(now)))))
		st.Undead = o.Kind != botclient.KindPlayer && travel.UndeadOf(o.NPCID)
	}
	if feed.Worn != nil && slices.ContainsFunc(steps, func(x botclient.Step) bool { return len(x.Weapons) > 0 }) {
		st.Weapon, st.Shield = feed.Worn()
	}
	return st
}

// dist2 is the squared horizontal distance between a and b.
func dist2(a, b botclient.Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}
