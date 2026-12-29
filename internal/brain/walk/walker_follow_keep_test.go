package walk

import (
	"testing"
	"time"
)

// TestFollowKeepsItsRouteWhenThePurposeChanges: a follow walk whose leader stops
// or starts plans nothing again while its route serves both (#1613); a route
// with the planner's long segments is planned again once the leader moves
// (#344), and another destination or purpose plans as ever.
func TestFollowKeepsItsRouteWhenThePurposeChanges(t *testing.T) {
	n := testNav(t)
	from, dest := Point{X: 1000, Y: 2000}, Point{X: 4000, Y: 2000}
	for _, tc := range []struct {
		name  string
		first Purpose
		// then is what the walk is asked for, decision by decision, while
		// its first segment is in flight.
		then  []Purpose
		plans int
	}{
		{"the leader stops", Follow, []Purpose{FollowStill}, 0},
		{"the leader stops and starts", Follow, []Purpose{FollowStill, Follow, FollowStill, Follow}, 0},
		{"the leader starts, the route long", FollowStill, []Purpose{Follow}, 1},
		{"the walk turns to a fixed place", Follow, []Purpose{Place}, 1},
		{"the walk turns to a melee approach", Follow, []Purpose{Melee}, 1},
		{"a walk to a fixed place turns to a follow", Place, []Purpose{FollowStill}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _, reg := newRig(t, n, from)
			plans := func() (sum uint64) {
				for _, v := range reg.Collect(t0).NavPlans {
					sum += v
				}
				return sum
			}
			send := func(p Purpose, now time.Time) Action {
				a, _ := r.walk.GoTo(dest, 50, p, now)
				return a
			}
			a := send(tc.first, t0)
			if sent, err := r.send(a, t0); err != nil || !sent {
				t.Fatalf("no first segment: %v %v", a.Kind(), err)
			}
			to := moveTarget(a.Payload())
			r.handleOne(t, segAnswer(from, to), t0)
			for i, p := range tc.then {
				send(p, t0.Add(time.Duration(i+1)*100*time.Millisecond))
			}
			// The segment in flight runs out: the next goes out, on the
			// kept route or a planned one.
			end := r.world.Self.Arrival().Add(positionTick)
			next := send(tc.then[len(tc.then)-1], end)
			if next.Kind() != ActMove {
				t.Fatalf("after the segment: %v, want the next move", next.Kind())
			}
			if got, want := r.walk.Purpose(), tc.then[len(tc.then)-1]; got != want {
				t.Errorf("walks for purpose %v, want %v", got, want)
			}
			if got := plans() - 1; got != uint64(tc.plans) {
				t.Errorf("planned %d times again, want %d", got, tc.plans)
			}
		})
	}
}

// TestFollowRouteOfNoRestIsNotKept: a walk with no rest of a route
// keeps nothing for another purpose.
func TestFollowRouteOfNoRestIsNotKept(t *testing.T) {
	r, _, _ := newRig(t, testNav(t), Point{X: 1000, Y: 2000})
	r.walk.GoTo(Point{X: 1300, Y: 2000}, 50, Follow, t0)
	if !r.walk.keepsRoute(FollowStill) {
		t.Fatal("a route under way is not kept")
	}
	r.walk.route = nil
	if r.walk.keepsRoute(FollowStill) {
		t.Error("kept a walk with no route")
	}
}
