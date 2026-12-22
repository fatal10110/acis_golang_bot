package botclient

import (
	"slices"
	"testing"
	"time"
)

// TestOwnerTrainerHop plans, on the owner's geodata, nav cache and datapack,
// the trainer errand's gatekeeper hop (#1408) for the four Rune town pairs
// of TestOwnerTrainerRoutes, whose walks to the guild halls never route
// (#1051, #1397): a bot of a class those trainers teach, standing where the
// walk set out, its walks to the trainers shunned as the errand shuns them,
// with the adena of a few trips. Like it, the test skips unless
// BOT_NAV_GEODATA, BOT_NAV_GEOENGINE, BOT_NAV_GEODATA_CACHE, BOT_NAV_CACHE and
// BOT_NAV_DATAPACK are set, and never rebuilds a cache.
//
// The hop is the way a player takes: Arisha (31698) in the castle town sells
// "Rune Castle Town Guild", which lands at (38316,-48216,-1152) in the halls.
// The plan holds only where the walker routes from that landing to a
// trainer, and so it does not on the cache of home run a0f1252: the
// abstract graph joins the landing to the trainers (2500 to 4200 units),
// but the walker finds no route (the trainers stand on a platform 32 above
// the hall floor: the way down from it routes, the way up does not, #1411). The
// test records that, and asserts the plan the moment the walker routes it.
func TestOwnerTrainerHop(t *testing.T) {
	n, d := ownerSigns(t)
	m := NewTravelMap(d, DefaultSupplyConfig())
	pt := func(x, y, z int32) Point { return Point{X: x, Y: y, Z: z} }
	landing := pt(38316, -48216, -1152)
	pairs := []struct {
		name string
		from Point
		npc  int32
	}{
		{"31329 from the town", pt(44184, -47048, -762), 31329},
		{"31330 from the town", pt(44184, -47048, -760), 31330},
		{"31333 from the town", pt(44120, -47560, -768), 31333},
		{"31332 from the town", pt(44024, -47752, -770), 31332},
	}
	for _, p := range pairs {
		t.Run(p.name, func(t *testing.T) {
			b, _, _ := newNavBrain(t, n, DefaultPersona(), p.from)
			b.cfg.Travel = m
			s := &b.world.Self
			s.Level, s.SP = 20, 5000
			for class := range m.trainers {
				s.ClassID = class
				if len(b.build().Kit.Skills) > 0 && slices.Contains(m.trainers[class], p.npc) {
					break
				}
			}
			kit := b.build().Kit
			if !slices.Contains(kit.Trainers, p.npc) || len(kit.Skills) == 0 {
				t.Skipf("no class with skills to learn that trainer %d teaches", p.npc)
			}
			b.world.Inventory.Items = map[int32]Item{1: {ObjectID: 1, TemplateID: adenaID, Count: 5000}}
			now := at(time.Minute)
			for _, id := range kit.Trainers {
				b.train.walkShunned.set(id, now.Add(visitShunFor))
			}
			from, ok := b.locate(p.from)
			if !ok {
				t.Fatalf("%v is not walkable", p.from)
			}
			// What the walker says of the landing, for each trainer spawn of
			// the class within reach of it.
			routed := false
			for _, id := range kit.Trainers {
				for _, at := range m.spawns[id] {
					if Dist2D(landing, at) > float64(b.persona.TrainerReach) {
						continue
					}
					ok := b.walker().routes(landing, at)
					t.Logf("trainer %d at %v: the walker routes it from the landing: %v", id, at, ok)
					routed = routed || ok
				}
			}
			planned := b.hopWanted(now)
			t.Logf("class %d, from %v: planned %v, walker routes a trainer from the landing %v", s.ClassID, from.at, planned, routed)
			if planned != routed {
				t.Fatalf("hop planned %v, but the walker routes a trainer from the landing %v", planned, routed)
			}
			if !planned {
				t.Logf("no plan: the nav joins the landing to the trainers in the graph and not in the cells (#1411); this goes when it routes")
				return
			}
			g := m.Gate(b.trip.gk)
			if g.npcID != 31698 || b.trip.price != 150 || b.trip.goal != landing {
				t.Errorf("trip by gatekeeper %d to %v for %d, want Arisha (31698) to %v for 150", g.npcID, b.trip.goal, b.trip.price, landing)
			}
		})
	}
}
