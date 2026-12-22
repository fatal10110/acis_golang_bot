package combat

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestEngageWalkDuelRoute: the walker segment about to go out and the rest of its
// route pass moveOK in a duel: a stand point whose route fails is skipped, the
// points near it with it, and after duelStandSkips of them the bot holds for
// duelStandRetry.
func TestEngageWalkDuelRoute(t *testing.T) {
	now := at(time.Second)

	// The first pass passes everything and records what the route's check asked.
	var route []Point
	probe := newDuelRig(t)
	probe.allow = func(to Point) bool {
		if probe.c.EngageStand() != (Point{}) {
			route = append(route, to)
		}
		return true
	}
	if a, walks := probe.c.EngageWalk(mobID, Reach{}, now); !walks || a.Kind() != botclient.ActMove {
		t.Fatalf("the probe: walks %v kind %v, want a walk", walks, a.Kind())
	}
	if len(route) == 0 {
		t.Fatal("the walked route was not checked against moveOK")
	}
	if len(probe.c.engage.skipped) != 0 {
		t.Errorf("a clear route skipped %v", probe.c.engage.skipped)
	}

	// The same walk with its first segment refused: the stand point is skipped.
	bad := route[0]
	d := newDuelRig(t)
	d.allow = func(to Point) bool { return d.c.EngageStand() == (Point{}) || to != bad }
	a, held := d.c.EngageWalk(mobID, Reach{}, now)
	if !held || a.Kind() != botclient.ActHold || d.c.EngageStand() != (Point{}) || len(d.c.engage.skipped) != 1 {
		t.Fatalf("a failed route: held %v kind %v stand %+v skipped %v, want a hold with the point skipped", held, a.Kind(), d.c.EngageStand(), d.c.engage.skipped)
	}
	// Every point of the search fails: the skips pile up to duelStandSkips and the
	// bot holds for the retry.
	for i := 1; i < duelStandSkips && d.c.engage.held.IsZero(); i++ {
		d.c.EngageWalk(mobID, Reach{}, now.Add(time.Duration(i)*time.Millisecond))
	}
	if len(d.c.engage.skipped) > duelStandSkips {
		t.Errorf("%d points skipped, want at most %d before the hold", len(d.c.engage.skipped), duelStandSkips)
	}
}
