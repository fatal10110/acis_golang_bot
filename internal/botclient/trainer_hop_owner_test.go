package botclient

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// TestOwnerTrainerHop plans, on the owner's geodata, nav cache and datapack,
// the trainer errand's gatekeeper hop (#1408) for the four Rune town pairs
// of TestOwnerTrainerRoutes, whose walks to the guild halls never route
// (#1051, #1397): a bot of a class those trainers teach, standing where the
// walk set out, its walks to the trainers shunned as the errand shuns them,
// with the adena of one trip (5000) and of a few (50000). Like it, the test
// skips unless BOT_NAV_GEODATA, BOT_NAV_GEOENGINE, BOT_NAV_GEODATA_CACHE,
// BOT_NAV_CACHE and BOT_NAV_DATAPACK are set, and never rebuilds a cache.
//
// The hop is the way a player takes: Arisha (31698) in the castle town sells
// "Rune Castle Town Guild", which lands at (38316,-48216,-1152) in the halls
// for 150 adena. The trainers stand on platforms no walk enters (#253); the
// planner routes to the ground within talkReach of them, where the server
// talks (3D distance, no line of sight), so the plan holds, and the errand's
// walk goes to that ground (hopWalkAt).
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
		for _, adena := range []int32{5000, 50000} {
			t.Run(fmt.Sprintf("%s with %d adena", p.name, adena), func(t *testing.T) {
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
				b.world.Inventory.Items = map[int32]Item{1: {ObjectID: 1, TemplateID: adenaID, Count: adena}}
				now := at(time.Minute)
				for _, id := range kit.Trainers {
					b.train.walkShunned.set(id, now.Add(visitShunFor))
				}
				// The plan goes on over decisions, hopSearches each.
				planned, decisions, slowest := false, 0, time.Duration(0)
				for !planned && decisions < 40 {
					start := time.Now()
					planned = b.hopWanted(now)
					slowest = max(slowest, time.Since(start))
					decisions++
					if !planned && !b.train.hop.pending {
						break
					}
				}
				if !planned {
					t.Fatalf("class %d from %v with %d adena: no hop planned in %d decisions (pending %v)", s.ClassID, p.from, adena, decisions, b.train.hop.pending)
				}
				t.Logf("class %d: planned in %d decisions, the slowest %v, %d searches kept", s.ClassID, decisions, slowest.Round(time.Millisecond), len(b.train.hop.walks))
				g := m.Gate(b.trip.gk)
				if g.npcID != 31698 || b.trip.price != 150 || b.trip.goal != landing {
					t.Fatalf("trip by gatekeeper %d to %v for %d, want Arisha (31698) to %v for 150", g.npcID, b.trip.goal, b.trip.price, landing)
				}
				// Landed: the errand's walk goes to ground the walker routes to,
				// within reach of a trainer.
				b.world.Self.move = StopAt(landing)
				b.hopArrived(now)
				b.train.walkShunned = nil
				if !b.startTrainerWalk(landing, now) {
					t.Fatal("no walk to a trainer from the landing")
				}
				w := b.train.walk
				if w.walkAt == (Point{}) || !within3(w.walkAt, w.at, talkReach) || !b.walker().routes(landing, w.walkAt) {
					t.Fatalf("walk to trainer %d at %v goes to %v, want ground within %d of it that the walker routes to", w.npcID, w.at, w.walkAt, talkReach)
				}
				// The trainer comes into sight on the way: the visit's stand point
				// is ground the walker routes to within the interaction distance
				// (hopStand), not a platform cell the graph puts in the SCC.
				b.world.Apply(NPCInfo{ObjectID: trainerObj, NPCID: w.npcID, Pos: w.at}, now)
				v := &b.train.v
				v.obj = trainerObj
				b.hopStand(v, now)
				if _, ok := b.closeIn(v, visitArrive, now); v.stand == (Point{}) && !ok {
					t.Fatalf("trainer %d in sight from the landing: no stand point given", w.npcID)
				}
				if v.stand != (Point{}) && (!within3(v.stand, w.at, visitTalkRange) || !b.walker().routes(landing, v.stand)) {
					t.Fatalf("trainer %d in sight: stand point %v, want ground within %d of it that the walker routes to", w.npcID, v.stand, visitTalkRange)
				}
			})
		}
	}
}
