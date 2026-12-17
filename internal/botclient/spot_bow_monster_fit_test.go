package botclient

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestBowMonsterSpotFits counts the shipped spot monsters that shoot a
// bow, and re-runs a few rows' spot fits once each of their shots waits
// the bow's scaled reuse (#1035, npc/hostile_attack.go WeaponReuseDelay,
// attack/controller.go scaledBowReuse). The reuse only slows a monster's
// swing, so a bot dies slower and no spot it fitted without the reuse is
// one it does not fit with it.
//
// The numbers (fitting spots in the level window without the reuse -> with
// it) are logged and recorded in docs/strategy.md.
func TestBowMonsterSpotFits(t *testing.T) {
	const (
		swordOfRevolution int32 = 129
		samuraiLongsword  int32 = 135
		greatSword        int32 = 78
		blueWolf          int32 = 358
	)
	for _, tt := range []struct {
		class, level  int32
		weapon, chest int32
		hand          int32
	}{
		{1, 20, swordOfRevolution, setBrigandine, partRHand},
		{2, 40, samuraiLongsword, setFullPlate, partRHand},
		{9, 40, crystallizedIceBow, setPlatedLeather, partLRHand},
		{2, 60, greatSword, blueWolf, partLRHand},
	} {
		b := shippedBrain(t, tt.class, tt.level, RoleDamage, false, 0, Item{ObjectID: 399, TemplateID: tt.weapon, Count: 1, Equipped: true, BodySlot: tt.hand})
		m := b.cfg.Travel
		if p, ok := m.MonsterOf(20006); !ok || p.BowReuse != 1500*time.Millisecond {
			t.Fatalf("Orc Archer 20006: BowReuse %v (known %v), want its bow's 1.5s", p.BowReuse, ok)
		}
		set, ok := m.sets[tt.chest]
		if !ok {
			t.Fatalf("no set of chest %d", tt.chest)
		}
		worn := []datapack.Item{m.gear[tt.weapon].tmpl}
		for _, slot := range setSlots {
			if id := set.pieces[slot]; id != 0 {
				worn = append(worn, m.gear[id].tmpl)
			}
		}
		p := charmodel.Model(charmodel.Build{Class: m.classes[tt.class], Level: int(tt.level), Worn: worn, Expertise: int(expertiseGrade(int(tt.level))), Funcs: b.passiveFuncs()})
		s := &b.world.Self
		s.MaxHP, s.HP, s.MaxMP, s.MP = int32(p.MaxHP), int32(p.MaxHP), int32(p.MaxMP), int32(p.MaxMP)
		s.PAtk, s.MAtk, s.PAtkSpd, s.CastSpd = int32(p.PAtk), int32(p.MAtk), int32(p.PAtkSpd), int32(p.MAtkSpd)
		s.PDef, s.MDef, s.Accuracy, s.Evasion, s.Critical = int32(p.PDef), int32(p.MDef), int32(p.Accuracy), int32(p.Evasion), int32(p.Critical)
		s.RunSpeed = int32(p.RunSpeed)

		spots, err := shippedSpots()
		if err != nil {
			t.Fatal(err)
		}
		bows, bowSpots := make(map[int32]bool), 0
		plain := make([]datapack.Spot, len(spots))
		for i, sp := range spots {
			armed := false
			for _, mob := range sp.Monsters {
				if mob.Combat.BowReuse > 0 {
					bows[mob.NPCID], armed = true, true
				}
			}
			if armed {
				bowSpots++
			}
			sp.Mobs, sp.Monsters = unarmed(sp.Mobs), unarmed(sp.Monsters)
			plain[i] = sp
		}
		if len(bows) == 0 {
			t.Fatal("no shipped spot monster shoots a bow")
		}

		lvl := int(tt.level)
		fit := func(spots []datapack.Spot) (fits map[int]bool, die float64, n int) {
			b.cfg.Spots = NewSpotRegistry(spots, 1)
			fits = make(map[int]bool)
			for i := range b.cfg.Spots.spots {
				sp := &b.cfg.Spots.spots[i]
				if !b.persona.Spots.FitsBand(sp, lvl, lvl) {
					continue
				}
				if b.spotFitsBand(sp, lvl, lvl, t0) {
					fits[i] = true
				}
				if _, _, d, ok := b.packOdds(sp, t0); ok {
					die, n = die+d, n+1
				}
			}
			return fits, die / float64(max(n, 1)), n
		}
		before, dieBefore, n := fit(plain)
		after, dieAfter, _ := fit(spots)
		var gained []string
		for i := range before {
			if !after[i] {
				t.Errorf("class %d level %d: spot %s fits without the monsters' bow reuse, not with it", tt.class, tt.level, spots[i].Maker)
			}
		}
		for i := range after {
			if !before[i] {
				gained = append(gained, spots[i].Maker)
			}
		}
		if dieAfter < dieBefore {
			t.Errorf("class %d level %d: mean time to die %.2fs with the reuse, %.2fs without; want no faster", tt.class, tt.level, dieAfter, dieBefore)
		}
		slices.Sort(gained)
		t.Logf("%d bow monsters on %d of %d spots; class %d level %d: %d spots in the window, %d fit without the reuse, %d with (gained %v); mean time to die %.2fs -> %.2fs",
			len(bows), bowSpots, len(spots), tt.class, tt.level, n, len(before), len(after), gained, dieBefore, dieAfter)
	}
}

// unarmed is mobs with their bow reuse cleared.
func unarmed(mobs []datapack.Mob) []datapack.Mob {
	out := slices.Clone(mobs)
	for i := range out {
		out[i].Combat.BowReuse = 0
	}
	return out
}
