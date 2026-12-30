package walk

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestSpecLeaveBlocked: a refused segment in a passage one cell wide cuts the
// way off for that walk only. After walkRetry the walk off sends its move
// again, and one that finds no way any more searches once, not each decision
// (#1684).
func TestSpecLeaveBlocked(t *testing.T) {
	end := block.RegionBlocksY*block.CellsY - 1
	// The gap in the wall is one cell, under the water zone.
	terrain := (&geotest.Terrain{}).Raise(512, 0, 515, 219, geotest.Wall).Raise(512, 221, 515, end, geotest.Wall)
	gap, err := buildTestNavWater(terrain, navWindow(0, 0, 3, 1),
		nav.NewWater([]nav.WaterBox{{X1: 7700, Y1: 2000, X2: 8256, Y2: 5000, MinZ: -50, MaxZ: 50}}))
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := newRig(t, gap, Point{X: 8328, Y: 3528})
	west := func(p NavPoint) bool { return p.At.X < 7700 }
	b.walk.hooks.WayFrom, b.walk.hooks.GateFrom = west, west
	b.world.Self.SwimSpeed = 50
	leaveStep(t, b, t0)
	b.handle([]Event{recallCast(unstuckSkill, 5*time.Minute)}, t0)
	now := t0.Add(6 * time.Minute)
	first, _ := leaveStep(t, b, now)
	if first.Kind() != ActMove {
		t.Fatalf("after the cast: %v, want the walk off", first.Kind())
	}
	from, to := moveOrigin(first.Payload()), moveTarget(first.Payload())
	// The server stops the bot where it stands: a blocked segment.
	b.handle([]Event{MoveToLocation{ObjectID: selfID, Origin: from, Dest: from}}, now)
	for i := 0; b.walk.Leaving(); i++ {
		if i > 10 {
			t.Fatal("the walk off never ended")
		}
		now = now.Add(time.Second)
		leaveStep(t, b, now)
	}
	now = now.Add(walkRetry)
	again, ok := leaveStep(t, b, now)
	if !ok || again.Kind() != ActMove || moveTarget(again.Payload()) != to {
		t.Fatalf("after walkRetry: %v %v, want the move to %v again", again.Kind(), ok, to)
	}

	// Refused again, and no ground has a way any more.
	b.handle([]Event{MoveToLocation{ObjectID: selfID, Origin: from, Dest: from}}, now)
	for i := 0; b.walk.Leaving(); i++ {
		if i > 10 {
			t.Fatal("the second walk off never ended")
		}
		now = now.Add(time.Second)
		leaveStep(t, b, now)
	}
	asked := 0
	b.walk.hooks.GateFrom = func(NavPoint) bool { asked++; return false }
	now = now.Add(walkRetry)
	for i := range 4 {
		b.walk.gates, asked = nil, 0 // every landing a search looks at is asked
		if a, ok := leaveStep(t, b, now); ok || a.Kind() != ActHold {
			t.Fatalf("with no way, decision %d: %v %v, want nothing", i, a.Kind(), ok)
		}
		if searched := asked > 0; searched != (i == 0) {
			t.Errorf("decision %d searched: %v", i, searched)
		}
		now = now.Add(time.Second)
	}
}
