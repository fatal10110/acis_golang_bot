package walk

import (
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// farNav is flat ground 32000 units wide with a wall across the way east, so
// no straight segment reaches the far side.
var farNav = sync.OnceValues(func() (*botclient.Nav, error) {
	t := (&geotest.Terrain{}).Raise(700, 0, 701, 400, geotest.Wall)
	return buildTestNav(t, navWindow(0, 0, 7, 1))
})

// farAt is the point of farNav at cell cx, cy.
func farAt(cx, cy int) Point {
	return scenePoint(geotest.Point{CellX: cx, CellY: cy, Z: geotest.Ground}, 0, 0)
}

// farRig is a follower whose search for a leader 25000 units away ran out of
// budget at t0.
func farRig(t *testing.T) (*rig, Point, Point) {
	t.Helper()
	n, err := farNav()
	if err != nil {
		t.Fatal(err)
	}
	from, goal := farAt(200, 200), farAt(1763, 200)
	b, _, _ := newRig(t, n, from)
	b.walk.plan.Budget = 0
	if _, st := b.walk.GoTo(goal, 50, Follow, t0); st != Unreachable || b.walk.reason != reasonBudget || b.walk.searches != 1 {
		t.Fatalf("first walk: status %v (%s), %d searches, want one out of budget", st, b.walk.reason, b.walk.searches)
	}
	return b, from, goal
}

// TestWalkerFarFollowRepeat: a follow walk that would repeat a search that
// just ran out of budget toward a far goal ends unreachable without
// searching, and any change that could end it otherwise searches at once.
func TestWalkerFarFollowRepeat(t *testing.T) {
	// The failed way is 25008 units: an eighth is 3126.
	shifted := func(cells int) Point { return farAt(1763, 200+cells) }
	for _, tc := range []struct {
		name     string
		move     int // the bot's steps east since, in cells
		goal     Point
		purpose  Purpose
		after    time.Duration
		door     bool
		searched bool
	}{
		{name: "leader moved a Repath", goal: shifted(16), purpose: Follow, after: time.Second},
		{name: "leader stands, purpose changed", goal: shifted(16), purpose: FollowStill, after: time.Second},
		{name: "leader moved under an eighth of the way", goal: shifted(190), purpose: Follow, after: 30 * time.Second},
		{name: "leader moved over an eighth of the way", goal: shifted(200), purpose: Follow, after: time.Second, searched: true},
		{name: "leader came near", goal: farAt(400, 200), purpose: Follow, after: time.Second, searched: true},
		{name: "bot moved a segment", move: 30, goal: shifted(16), purpose: Follow, after: time.Second},
		{name: "bot moved farther", move: 40, goal: shifted(16), purpose: Follow, after: time.Second, searched: true},
		{name: "a door changed", goal: shifted(16), purpose: Follow, after: time.Second, door: true, searched: true},
		{name: "walkRetry passed", goal: shifted(16), purpose: Follow, after: walkRetry, searched: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, _ := farRig(t)
			if tc.door {
				// The kept failure's door count, against the table's.
				b.walk.far.doors++
			}
			if tc.move != 0 {
				b.stopAt(farAt(200+tc.move, 200), t0)
			}
			searches := b.walk.searches
			now := at(tc.after)
			a, st := b.walk.GoTo(tc.goal, 50, tc.purpose, now)
			got := b.walk.searches - searches
			if want := map[bool]int{true: 1}[tc.searched]; got != want {
				t.Fatalf("%d searches, want %d (status %v, %s)", got, want, st, b.walk.reason)
			}
			if st != Unreachable || a.Kind() != ActHold || b.walk.reason != reasonBudget {
				t.Errorf("status %v kind %v (%s), want unreachable for the budget and no packet", st, a.Kind(), b.walk.reason)
			}
		})
	}
}

// TestWalkerFarFollowOwed: a refused walk owes its search walkRetry after the
// failed one, to the same destination too; a searched one owes none.
func TestWalkerFarFollowOwed(t *testing.T) {
	b, _, goal := farRig(t)
	if b.walk.SearchOwed(at(walkRetry)) {
		t.Fatal("a searched walk owes a search")
	}
	goal.Y += 256
	b.walk.GoTo(goal, 50, Follow, at(30*time.Second))
	if b.walk.SearchOwed(at(walkRetry - time.Second)) {
		t.Fatal("owed before walkRetry")
	}
	if !b.walk.SearchOwed(at(walkRetry)) {
		t.Fatal("not owed walkRetry after the failed search")
	}
	// The budget is back: the same destination is searched and walked.
	b.walk.plan.Budget = walkBudget
	a, st := b.walk.GoTo(goal, 50, Follow, at(walkRetry))
	if st != Walking || a.Kind() != ActMove || b.walk.searches != 2 {
		t.Fatalf("status %v kind %v (%s), %d searches, want a move off a second search", st, a.Kind(), b.walk.reason, b.walk.searches)
	}
	if b.walk.SearchOwed(at(2 * walkRetry)) {
		t.Error("owed after the search ran")
	}
}

// TestWalkerFarFollowKept: what keeps a failure and what leaves it: another
// walk in between does not drop it, and neither a near goal, another purpose,
// a walk kept off an area, nor one from one-way-out ground is kept.
func TestWalkerFarFollowKept(t *testing.T) {
	t.Run("another walk in between", func(t *testing.T) {
		b, _, goal := farRig(t)
		b.walk.plan.Budget = walkBudget
		b.walk.GoTo(farAt(220, 220), 0, Place, at(time.Second))
		searches := b.walk.searches
		goal.Y += 256
		if _, st := b.walk.GoTo(goal, 50, Follow, at(2*time.Second)); st != Unreachable || b.walk.searches != searches {
			t.Errorf("status %v, %d more searches, want unreachable without one", st, b.walk.searches-searches)
		}
	})
	t.Run("another purpose searches", func(t *testing.T) {
		b, _, goal := farRig(t)
		goal.Y += 256
		b.walk.GoTo(goal, 50, Place, at(time.Second))
		if b.walk.searches != 2 {
			t.Errorf("%d searches, want the walk to the place searched", b.walk.searches)
		}
	})
	n, err := farNav()
	if err != nil {
		t.Fatal(err)
	}
	twice := func(t *testing.T, goal Point, first, second Purpose, hooks Hooks) int {
		t.Helper()
		b, _, _ := newRig(t, n, farAt(200, 200))
		b.walk.plan.Budget = 0
		b.walk.hooks = hooks
		for i, purpose := range []Purpose{first, second} {
			g := goal
			g.Y += int32(i * 256)
			b.walk.GoTo(g, 50, purpose, at(time.Duration(i)*time.Second))
		}
		return b.walk.searches
	}
	karma := Hooks{KarmaArea: func(botclient.Point, botclient.Point) func(x, y int) bool {
		return func(int, int) bool { return false }
	}}
	for _, tc := range []struct {
		name          string
		goal          Point
		first, second Purpose
		hooks         Hooks
	}{
		{"a near goal", farAt(1400, 200), Follow, Follow, Hooks{}},
		{"walks to a place", farAt(1763, 200), Place, Place, Hooks{}},
		{"a walk to a place, then a follow", farAt(1763, 200), Place, Follow, Hooks{}},
		{"walks kept off an area", farAt(1763, 200), Follow, Follow, karma},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := twice(t, tc.goal, tc.first, tc.second, tc.hooks); got != 2 {
				t.Errorf("%d searches, want both", got)
			}
		})
	}
	t.Run("an area since", func(t *testing.T) {
		b, _, goal := farRig(t)
		b.walk.hooks = karma
		goal.Y += 256
		b.walk.GoTo(goal, 50, Follow, at(time.Second))
		if b.walk.searches != 2 {
			t.Errorf("%d searches, want the walk off the area searched", b.walk.searches)
		}
	})
	t.Run("a walk with refused columns", func(t *testing.T) {
		b, from, goal := farRig(t)
		// The same walk planning again after a blocked stop: its columns stand.
		b.walk.far = farFailure{}
		b.walk.status, b.walk.endedAt = Walking, time.Time{}
		b.walk.plan.Avoid.AddLine(toLoc(from), toLoc(farAt(210, 210)))
		b.walk.GoTo(goal, 50, Follow, at(time.Second))
		goal.Y += 256
		searches := b.walk.searches
		b.walk.GoTo(goal, 50, Follow, at(2*time.Second))
		if b.walk.searches != searches+1 {
			t.Errorf("%d more searches, want one", b.walk.searches-searches)
		}
	})
	t.Run("a drop from one-way ground", func(t *testing.T) {
		from := scenePoint(geotest.BridgeWestDeck, 0, 0)
		b, _, _ := newRig(t, testNav(t), from)
		goal := from
		goal.Y += followFar + 2000
		b.walk.plan.Budget = 0
		if _, st := b.walk.GoTo(goal, 50, Follow, t0); st != Unreachable || b.walk.reason != reasonBudget {
			t.Fatalf("status %v (%s), want the drop out of budget", st, b.walk.reason)
		}
		b.walk.plan.Budget = walkBudget
		goal.Y += 256
		if a, st := b.walk.GoTo(goal, 50, Follow, at(time.Second)); st != Walking || a.Kind() != ActMove {
			t.Errorf("status %v kind %v (%s), want the drop", st, a.Kind(), b.walk.reason)
		}
	})
}
