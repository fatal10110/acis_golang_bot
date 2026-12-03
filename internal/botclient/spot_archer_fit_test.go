package botclient

import (
	"maps"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// shippedSpots are the spots of the shipped datapack that BOT_DATAPACK_XML
// names, loaded once.
var shippedSpots = sync.OnceValues(func() ([]datapack.Spot, error) {
	dp, err := datapack.Load(os.Getenv("BOT_DATAPACK_XML"))
	if err != nil {
		return nil, err
	}
	return dp.Spots(), nil
})

// TestArcherSpotFits re-runs the archer rows' spot fits once each shot
// waits its bow's scaled reuse (#1018): an HK, SR and PR at 40 in the
// Damage role, wearing Mithril Light (their rows' first set, #1036) and a
// Crystallized Ice Bow or an Akat Long Bow, its stats the model's, judged
// against the shipped spots its level window takes. The reuse slows every
// kill, by the bow's reuse over its attack time at most, and only a slower
// kill can change a fit, so no spot the bot fits with the reuse is one it
// did not fit without it.
//
// The numbers against the 391 spots of the level 40 window (fitting spots
// without the reuse -> with it; mean kill time), in Mithril Light: with a
// Crystallized Ice Bow HK 237 -> 236, SR 237 -> 235, PR 236 -> 198, kills
// about 8-8.6 s -> 13.3-14.2 s; with an Akat Long Bow HK 237 -> 237, SR
// 237 -> 236, PR 236 -> 230, kills about 8-8.7 s -> 11.8-12.7 s. In Plated
// Leather (before #1036) they were HK 236, SR 236, PR 207 with the Ice Bow
// and HK 237, SR 237, PR 230 with the Akat. docs/strategy.md records them
// in the archer bullet.
func TestArcherSpotFits(t *testing.T) {
	for _, class := range []int32{9, 24, 37} {
		for _, bow := range []int32{crystallizedIceBow, akatLongBow} {
			b := shippedBrain(t, class, 40, RoleDamage, false, 0, Item{ObjectID: 399, TemplateID: bow, Count: 1, Equipped: true, BodySlot: partLRHand})
			spots, err := shippedSpots()
			if err != nil {
				t.Fatal(err)
			}
			b.cfg.Spots = NewSpotRegistry(spots, 1)
			m := b.cfg.Travel
			worn := []datapack.Item{m.gear[bow].tmpl}
			for _, slot := range setSlots {
				if id := m.sets[setMithrilLight].pieces[slot]; id != 0 {
					worn = append(worn, m.gear[id].tmpl)
				}
			}
			p := charmodel.Model(charmodel.Build{Class: m.classes[class], Level: 40, Worn: worn, Funcs: b.passiveFuncs()})
			s := &b.world.Self
			s.MaxHP, s.HP, s.MaxMP, s.MP = int32(p.MaxHP), int32(p.MaxHP), int32(p.MaxMP), int32(p.MaxMP)
			s.PAtk, s.MAtk, s.PAtkSpd, s.CastSpd = int32(p.PAtk), int32(p.MAtk), int32(p.PAtkSpd), int32(p.MAtkSpd)
			s.PDef, s.MDef, s.Accuracy, s.Evasion, s.Critical = int32(p.PDef), int32(p.MDef), int32(p.Accuracy), int32(p.Evasion), int32(p.Critical)
			s.RunSpeed = int32(p.RunSpeed)
			if got := b.reported().BowReuse; got != m.gear[bow].tmpl.Reuse || got <= 0 {
				t.Fatalf("class %d bow %d: reported reuse %v, want the bow's %v", class, bow, got, m.gear[bow].tmpl.Reuse)
			}

			// Without the reuse: the same bot with the bow's reuse cleared.
			plain := *m
			plain.gear = maps.Clone(m.gear)
			g := plain.gear[bow]
			g.tmpl.Reuse = 0
			plain.gear[bow] = g

			fit := func(travel *TravelMap) (fits map[int]bool, kill float64, n int) {
				b.cfg.Travel = travel
				defer func() { b.cfg.Travel = m }()
				fits = make(map[int]bool)
				for i := range b.cfg.Spots.spots {
					sp := &b.cfg.Spots.spots[i]
					if !b.persona.Spots.fitsBand(sp, 40, 40) {
						continue
					}
					if b.spotFitsBand(sp, 40, 40, t0) {
						fits[i] = true
					}
					if _, k, _, ok := b.packOdds(sp, t0); ok {
						kill, n = kill+k, n+1
					}
				}
				return fits, kill / float64(max(n, 1)), n
			}
			before, killBefore, n := fit(&plain)
			after, killAfter, _ := fit(m)
			for i := range after {
				if !before[i] {
					t.Errorf("class %d bow %d: spot %s fits with the reuse, not without", class, bow, b.cfg.Spots.spots[i].Maker)
				}
			}
			if killAfter <= killBefore {
				t.Errorf("class %d bow %d: mean kill %.2fs with the reuse, %.2fs without; want slower", class, bow, killAfter, killBefore)
			}
			var lost []string
			for i := range before {
				if !after[i] {
					lost = append(lost, b.cfg.Spots.spots[i].Maker)
				}
			}
			slices.Sort(lost)
			t.Logf("class %d bow %d: %d spots in the window, %d fit without the reuse, %d with (lost %v); mean kill %.2fs -> %.2fs",
				class, bow, n, len(before), len(after), lost, killBefore, killAfter)
		}
	}
}
