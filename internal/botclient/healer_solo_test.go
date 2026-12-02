package botclient

import (
	"fmt"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// soloHealer is a solo healer of class at level fighting npcID at 90 % MP,
// knowing skills; undead makes npcID's template undead.
func soloHealer(t *testing.T, class, level int32, undead bool, skills ...int32) *Brain {
	t.Helper()
	b := mysticBrain(t, class, level, RoleSupport, "", skills...)
	b.world.Self.MP, b.world.Self.MaxMP = 90, 100
	b.world.Self.HP, b.world.Self.MaxHP = 100, 100
	if undead {
		b.cfg.Travel.undead = map[int32]bool{20001: true}
	}
	return b
}

// TestSoloClericRecastsAtReuse checks a solo Cleric knowing only Wind
// Strike under attack: it recasts 6 s after each cast start (reuse from the
// cast's start, #975), not 10 s (hit time plus reuse), and melees between
// its casts whatever its MP (owner decision on #975).
func TestSoloClericRecastsAtReuse(t *testing.T) {
	b := soloHealer(t, classCleric, 20, false, skillWindStrike)
	for _, start := range []time.Duration{time.Second, 7 * time.Second, 13 * time.Second} {
		now := at(start)
		fightCast(t, b, now, skillWindStrike, npcID)
		mustHandle(t, b, now, MagicSkillUse{CasterID: selfID, TargetID: npcID, SkillID: skillWindStrike, Level: 1, HitTime: 4 * time.Second, Reuse: 6 * time.Second})
		if a := b.fight(npcID, now.Add(2*time.Second)); a.kind != 0 {
			t.Fatalf("+%v mid-cast: fight = kind %d, want a hold", start, a.kind)
		}
		fightCast(t, b, now.Add(4*time.Second), 0, 0)
		fightCast(t, b, now.Add(5900*time.Millisecond), 0, 0)
	}
}

// TestHealerMeleePolicy checks the healers' melee: alone a healer melees
// while its nuke cools, above its MP reserve or under it; in a party it
// stands by whatever its MP.
func TestHealerMeleePolicy(t *testing.T) {
	for _, tt := range []struct {
		name  string
		mp    int32
		party bool
		melee bool
	}{
		{"alone above the reserve", 90, false, true},
		{"alone under the reserve", 20, false, true},
		{"in a party above the reserve", 90, true, false},
		{"in a party under the reserve", 20, true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := soloHealer(t, classCleric, 20, false, skillWindStrike)
			b.world.Self.MP = tt.mp
			hold(b, at(0), skillWindStrike)
			if tt.party {
				inParty(b, 100, 100)
			}
			a := b.fight(npcID, at(time.Second))
			if got := a.kind == actAttack; got != tt.melee {
				t.Errorf("fight = kind %d, want melee %v", a.kind, tt.melee)
			}
		})
	}
}

// TestHealerUndeadSteps checks the undead gate (Step.Undead, #978): the
// Cleric opens on an undead monster with Disrupt Undead and keeps it at its
// reuse, Wind Strike between; the Bishop and the Elven Elder cast Might of
// Heaven first, then Disrupt Undead; none of them sends an undead skill on
// a monster that is not undead.
func TestHealerUndeadSteps(t *testing.T) {
	now := at(time.Second)
	for _, tt := range []struct {
		name    string
		class   int32
		level   int32
		undead  bool
		reusing []int32
		skills  []int32
		want    int32
	}{
		{"CL undead: Disrupt Undead", classCleric, 20, true, nil, []int32{skillWindStrike, skillDisruptUndead}, skillDisruptUndead},
		{"CL undead, Disrupt Undead cools: Wind Strike", classCleric, 20, true, []int32{skillDisruptUndead}, []int32{skillWindStrike, skillDisruptUndead}, skillWindStrike},
		{"CL not undead: Wind Strike", classCleric, 20, false, nil, []int32{skillWindStrike, skillDisruptUndead}, skillWindStrike},
		{"EO undead: Disrupt Undead", classElvenOracle, 20, true, nil, []int32{skillWindStrike, skillDisruptUndead}, skillDisruptUndead},
		{"SO undead: Disrupt Undead", classShillienOracle, 20, true, []int32{skillWindShackle}, []int32{skillWindShackle, skillWindStrike, skillDisruptUndead}, skillDisruptUndead},
		{"BI undead: Might of Heaven", classBishop, 40, true, nil, []int32{skillWindStrike, skillDisruptUndead, skillMightOfHeaven}, skillMightOfHeaven},
		{"BI undead, Might of Heaven cools: Disrupt Undead", classBishop, 40, true, []int32{skillMightOfHeaven}, []int32{skillWindStrike, skillDisruptUndead, skillMightOfHeaven}, skillDisruptUndead},
		{"BI not undead: Wind Strike", classBishop, 40, false, nil, []int32{skillWindStrike, skillDisruptUndead, skillMightOfHeaven}, skillWindStrike},
		{"EE undead: Might of Heaven", classElvenElder, 40, true, nil, []int32{skillWindStrike, skillDisruptUndead, skillMightOfHeaven}, skillMightOfHeaven},
		{"PP undead: Disrupt Undead", classProphet, 40, true, nil, []int32{skillWindStrike, skillDisruptUndead}, skillDisruptUndead},
		{"SE undead: Disrupt Undead", classShillienElder, 40, true, []int32{skillWindShackle}, []int32{skillWindShackle, skillWindStrike, skillDisruptUndead}, skillDisruptUndead},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := soloHealer(t, tt.class, tt.level, tt.undead, tt.skills...)
			hold(b, now, tt.reusing...)
			fightCast(t, b, now, tt.want, npcID)
		})
	}
}

// TestPaladinHolyStrike checks the Paladin's Holy Strike from 46: on an
// undead monster ahead of Power Strike, never on another (#978).
func TestPaladinHolyStrike(t *testing.T) {
	now := at(time.Second)
	for _, tt := range []struct {
		name   string
		level  int32
		undead bool
		want   int32
	}{
		{"undead: Holy Strike", 46, true, skillHolyStrike},
		{"not undead: Power Strike", 46, false, skillPowerStrike},
		{"undead at 45: Power Strike", 45, true, skillPowerStrike},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := rowBrain(t, classPaladin, tt.level, "SWORD", skillHolyStrike, skillPowerStrike)
			b.world.Self.MP, b.world.Self.MaxMP = 90, 100
			if tt.undead {
				b.cfg.Travel.undead = map[int32]bool{20001: true}
			}
			fightCast(t, b, now, tt.want, npcID)
		})
	}
}

// TestOutnumberedRootsBeforeFlee checks an outnumbered healer under its
// OutmatchedHP: it selects the second attacker and roots it with Dryad
// Root before it flees, holds while the root is cast, and flees once it
// went out, whatever its MP (the MP reserve does not gate the root); one
// that does not know Dryad Root flees at once (owner decision on #975).
func TestOutnumberedRootsBeforeFlee(t *testing.T) {
	now := at(time.Second)
	for _, mp := range []int32{90, 20} {
		t.Run(fmt.Sprintf("mp %v%%", mp), func(t *testing.T) {
			b := soloHealer(t, classCleric, 25, false, skillWindStrike, skillDryadRoot)
			hitByTwo(b)
			b.world.Self.HP = 40
			b.world.Self.MP, b.world.Self.MaxMP = mp, 100
			a, ok := b.ruleOutnumbered(now)
			if !ok || a.kind != actSelect || a.object != rowNPC2 {
				t.Fatalf("ruleOutnumbered = kind %d object %#x (%v), want a select of the second attacker", a.kind, a.object, ok)
			}
			b.world.Target = rowNPC2
			a, _ = b.ruleOutnumbered(now)
			wantCast(t, a, skillDryadRoot, rowNPC2)
			mustHandle(t, b, now, MagicSkillUse{CasterID: selfID, TargetID: rowNPC2, SkillID: skillDryadRoot, Level: 1, HitTime: 2500 * time.Millisecond, Reuse: 8 * time.Second})
			if a, ok := b.ruleOutnumbered(now.Add(time.Second)); !ok || a.kind != 0 {
				t.Fatalf("mid-root: ruleOutnumbered = kind %d (%v), want a hold", a.kind, ok)
			}
			if a, ok := b.ruleOutnumbered(now.Add(3 * time.Second)); !ok || a.kind == actCast || a.kind == actSelect || b.fleeing.from == 0 {
				t.Fatalf("rooted: ruleOutnumbered = kind %d (%v) fleeing from %#x, want the flee", a.kind, ok, b.fleeing.from)
			}
		})
	}

	b := soloHealer(t, classCleric, 25, false, skillWindStrike)
	hitByTwo(b)
	b.world.Self.HP = 40
	if a, ok := b.ruleOutnumbered(now); !ok || a.kind == actCast || a.kind == actSelect || b.fleeing.from == 0 {
		t.Fatalf("no root: ruleOutnumbered = kind %d (%v) fleeing from %#x, want the flee", a.kind, ok, b.fleeing.from)
	}
}

// TestSoloClericSelfBuffs checks the Cleric's self buffs: Holy Weapon from
// 25 and Berserker Spirit from 35 on itself (owner decision on #975).
func TestSoloClericSelfBuffs(t *testing.T) {
	now := at(time.Second)
	for _, tt := range []struct {
		name  string
		level int32
		skill int32
		none  bool
	}{
		{"holy weapon at 25", 25, skillHolyWeapon, false},
		{"no holy weapon at 24", 24, skillHolyWeapon, true},
		{"berserker spirit at 35", 35, skillBerserkerSpirit, false},
		{"no berserker spirit at 34", 34, skillBerserkerSpirit, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := soloHealer(t, classCleric, tt.level, false, tt.skill)
			b.world.Self.InCombat = false
			b.world.Target = selfID
			a, ok := b.ruleRebuff(now)
			if tt.none {
				if ok {
					t.Fatalf("ruleRebuff = kind %d skill %d, want none", a.kind, a.skill)
				}
				return
			}
			if !ok {
				t.Fatal("ruleRebuff: no buff")
			}
			wantCast(t, a, tt.skill, selfID)
		})
	}
}

// TestUndeadSpotFirst checks the claim order of a solo Cleric: an undead
// spot of its level in reach before a nearer one that is not, and the walk
// alone in a party or for a row that does not hunt undead (owner decision
// on #975 and #978).
func TestUndeadSpotFirst(t *testing.T) {
	spot := func(name string, npc int32) datapack.Spot {
		return datapack.Spot{Maker: name, Monsters: []datapack.Mob{{NPCID: npc, Level: 20, Count: 4}}}
	}
	for _, tt := range []struct {
		name  string
		class int32
		party bool
		want  []int
	}{
		{"solo cleric", classCleric, false, []int{1, 0}},
		{"cleric in a party", classCleric, true, []int{0, 1}},
		{"solo wizard", classHumanWizard, false, []int{0, 1}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := soloHealer(t, tt.class, 20, false)
			b.cfg.Travel.undead = map[int32]bool{20002: true}
			b.cfg.Spots = NewSpotRegistry([]datapack.Spot{spot("near", 20001), spot("undead", 20002)}, 1)
			if tt.party {
				inParty(b, 100, 100)
			}
			order, _ := b.claimOrder([]spotCand{{i: 0, d: 100}, {i: 1, d: 500}}, at(0))
			if len(order) != 2 || order[0] != tt.want[0] || order[1] != tt.want[1] {
				t.Errorf("claimOrder = %v, want %v", order, tt.want)
			}
		})
	}
}

// TestUndeadSpot checks the undead spot rule: at least half of a spot's
// monsters by spawn count undead.
func TestUndeadSpot(t *testing.T) {
	m := &TravelMap{undead: map[int32]bool{1: true}}
	for _, tt := range []struct {
		name string
		mobs []datapack.Mob
		want bool
	}{
		{"none", nil, false},
		{"all undead", []datapack.Mob{{NPCID: 1, Count: 3}}, true},
		{"half", []datapack.Mob{{NPCID: 1, Count: 2}, {NPCID: 2, Count: 2}}, true},
		{"under half", []datapack.Mob{{NPCID: 1, Count: 1}, {NPCID: 2, Count: 2}}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := m.undeadSpot(&datapack.Spot{Monsters: tt.mobs}); got != tt.want {
				t.Errorf("undeadSpot = %v, want %v", got, tt.want)
			}
		})
	}
}
