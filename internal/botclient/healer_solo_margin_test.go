package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSoloHealerMargin checks the margin a healer fits a spot by
// (fitMargin, #996), one row family a block: a human mystic of 15 (glass
// cannon 3.0), a Cleric of 25 (3.0) and an Orc Shaman of 25 (normal 2.0).
// Playing the support preset in no party and knowing its heal, it fits a
// spot that is not undead by 4.0; in a party, on an undead spot, in another
// preset or before its heal its row's margin holds, and a persona's
// SpotPolicy.Margin replaces the widening.
func TestSoloHealerMargin(t *testing.T) {
	plain := datapack.Spot{Monsters: []datapack.Mob{{NPCID: 20002, Count: 4}}}
	undead := datapack.Spot{Monsters: []datapack.Mob{{NPCID: 20001, Count: 4}}}
	for _, row := range []struct {
		name         string
		class, level int32
		heal         int32
		margin       float64
	}{
		{"human mystic 15", classHumanMystic, 15, skillHeal, marginGlassCannon},
		{"Cleric 25", classCleric, 25, skillHeal, marginGlassCannon},
		{"Orc Shaman 25", classOrcShaman, 25, skillChantLife, marginNormal},
	} {
		for _, tt := range []struct {
			name string
			set  func(b *Brain)
			spot datapack.Spot
			want float64
		}{
			{"solo on a plain spot", nil, plain, marginSoloHealer},
			{"solo on an undead spot", nil, undead, row.margin},
			{"in a party", func(b *Brain) { inParty(b, 100, 100) }, plain, row.margin},
			{"the farmer preset", func(b *Brain) { b.cfg.preset = "farmer" }, plain, row.margin},
			{"no preset", func(b *Brain) { b.cfg.preset = "" }, plain, row.margin},
			{"its heal not known", func(b *Brain) { b.world.Apply(SkillList{}, t0) }, plain, row.margin},
			{"SpotPolicy.Margin", func(b *Brain) { b.persona.Spots.Margin = 1.25; b.builtOK = false }, plain, 1.25},
			{"SpotPolicy.Margin below 0", func(b *Brain) { b.persona.Spots.Margin = -1; b.builtOK = false }, plain, -1},
		} {
			t.Run(row.name+"/"+tt.name, func(t *testing.T) {
				b := mysticBrain(t, row.class, row.level, RoleSupport, "", row.heal)
				b.cfg.preset = presetSupport
				b.cfg.Travel.undead = map[int32]bool{20001: true}
				if tt.set != nil {
					tt.set(b)
				}
				bd := b.build()
				if got := b.fitMargin(&bd, &tt.spot); got != tt.want {
					t.Fatalf("fitMargin = %v, want %v", got, tt.want)
				}
			})
		}
	}
}

// soloHealerSquire is a level 14 human mystic playing preset with the
// squire's stats in better armour, P.Def 160, and no potion, knowing Heal,
// on fallbackSpots: it lasts the orcs of its level 3.1 times a kill
// (TestPackFit's 36.5 s kill, 113.3 s), the werewolves 2.3, the toads of 9
// 14.1.
func soloHealerSquire(t *testing.T, preset string) *Brain {
	t.Helper()
	b := newSpotBrain(t, 14, fallbackSpots()...)
	b.persona.Potions = []int32{lesserHealingPotion}
	sq := squire14
	sq.pDef = 160
	setSquire(b, sq, 0)
	b.world.Self.ClassID, b.builtOK, b.cfg.preset = classHumanMystic, false, preset
	b.world.Apply(SkillList{Skills: []KnownSkill{{ID: skillHeal, Level: 1}}}, t0)
	return b
}

// TestSoloHealerFallback checks the lower-level fallback of a support
// healer in no party (owner decision on #996): the orcs of its level fit
// its row's 3.0 but not its solo 4.0, so it claims the highest spot under
// its level window that clears 4.0, the toads of 9, where a healer of
// another preset claims the orcs.
func TestSoloHealerFallback(t *testing.T) {
	const orcs, toads9 = 1, 3
	for _, tt := range []struct {
		preset string
		want   int
		lower  bool
	}{
		{presetSupport, toads9, true},
		{"farmer", orcs, false},
	} {
		t.Run(tt.preset, func(t *testing.T) {
			b := soloHealerSquire(t, tt.preset)
			b.decide(at(time.Second))
			if got := heldSpot(b); got != tt.want || b.spot.lower != tt.lower {
				t.Fatalf("spot %d (lower %v), want %d (lower %v)", got, b.spot.lower, tt.want, tt.lower)
			}
		})
	}
}

// TestSoloHealerFallbackKept checks that a healer holding the orcs, which
// fit its row's 3.0, gives them up for the toads of 9 once it plays the
// support preset in no party, and keeps the toads a retry and two later:
// the orcs fail its solo margin, so it does not hop back to them.
func TestSoloHealerFallbackKept(t *testing.T) {
	const orcs, toads9 = 1, 3
	b := soloHealerSquire(t, "")
	b.decide(at(time.Second))
	if got := heldSpot(b); got != orcs {
		t.Fatalf("no preset: spot %d, want the orcs %d", got, orcs)
	}
	b.cfg.preset = presetSupport
	for _, after := range []time.Duration{2 * time.Second, 2*time.Second + spotRetry, 2*time.Second + 2*spotRetry} {
		b.decide(at(after))
		if got := heldSpot(b); got != toads9 || !b.spot.lower {
			t.Fatalf("+%v: spot %d (lower %v), want the toads %d (lower)", after, got, b.spot.lower, toads9)
		}
		if n := b.cfg.Spots.Held(orcs); n != 0 {
			t.Fatalf("+%v: orcs held by %d, want 0", after, n)
		}
	}
}
