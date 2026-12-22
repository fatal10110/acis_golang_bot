package combat

import (
	"math"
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
	// Every walked route fails: each pass skips the point it chose, the next
	// one is farther than duelSkipNear from those, the third sets the hold, and no
	// search runs before duelStandRetry.
	e := newDuelRig(t)
	e.allow = func(Point) bool { return e.c.EngageStand() == (Point{}) }
	for i := range duelStandSkips {
		held := e.c.engage.held
		e.c.EngageWalk(mobID, Reach{}, now.Add(time.Duration(i)*time.Millisecond))
		if got := len(e.c.engage.skipped); got != i+1 {
			t.Fatalf("pass %d: %d points skipped, want %d", i+1, got, i+1)
		}
		if !held.IsZero() || (i < duelStandSkips-1) != e.c.engage.held.IsZero() {
			t.Fatalf("pass %d: held at %v, want the hold only from pass %d", i+1, e.c.engage.held, duelStandSkips)
		}
	}
	sk := e.c.engage.skipped
	for i := range sk {
		for j := range i {
			if dx, dy := float64(sk[i].X-sk[j].X), float64(sk[i].Y-sk[j].Y); math.Hypot(dx, dy) <= duelSkipNear {
				t.Errorf("skipped points %+v and %+v are %.0f apart, want more than %d", sk[j], sk[i], math.Hypot(dx, dy), duelSkipNear)
			}
		}
	}
	heldAt := now.Add(time.Duration(duelStandSkips-1) * time.Millisecond)
	if !e.c.engage.held.Equal(heldAt) {
		t.Fatalf("held at %v, want the third skip's time %v", e.c.engage.held, heldAt)
	}
	before := e.calls
	a, held = e.c.EngageWalk(mobID, Reach{}, heldAt.Add(duelStandRetry-time.Millisecond))
	if !held || a.Kind() == botclient.ActMove || e.calls != before {
		t.Errorf("inside duelStandRetry: held %v kind %v, %d new moveOK calls, want a hold with no search", held, a.Kind(), e.calls-before)
	}
	e.c.EngageWalk(mobID, Reach{}, heldAt.Add(duelStandRetry))
	if e.calls == before {
		t.Error("no search ran once duelStandRetry passed")
	}
	if len(e.c.engage.skipped) != 1 {
		t.Errorf("the search after the hold kept %d skipped points, want it to start afresh with 1", len(e.c.engage.skipped))
	}
}
