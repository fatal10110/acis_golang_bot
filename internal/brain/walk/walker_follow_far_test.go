package walk

import (
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// farNav is flat ground 32000 units wide with a wall across the way east, so
// no straight segment reaches the far side, and water beside the way: a search
// along it that fails tries the swim search too.
var farNav = sync.OnceValues(func() (*botclient.Nav, error) {
	t := (&geotest.Terrain{}).Raise(700, 0, 701, 400, geotest.Wall)
	water := nav.WaterBox{
		X1: geotest.CellWorldX(1750) - 8, Y1: geotest.CellWorldY(150) - 8,
		X2: geotest.CellWorldX(1776) + 8, Y2: geotest.CellWorldY(160) + 8,
		MinZ: -50, MaxZ: 50,
	}
	return buildTestNavWater(t, navWindow(0, 0, 7, 1), nav.NewWater([]nav.WaterBox{water}))
})

// farAt is the point of farNav at cell cx, cy.
func farAt(cx, cy int) Point {
	return scenePoint(geotest.Point{CellX: cx, CellY: cy, Z: geotest.Ground}, 0, 0)
}

// farBot is a bot that swims, standing at cell 200, cy of farNav, whose
// searches run out of budget.
func farBot(t *testing.T, cy int) *rig {
	t.Helper()
	n, err := farNav()
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := newRig(t, n, farAt(200, cy))
	b.world.Self.SwimSpeed = 50
	b.walk.plan.Budget = 0
	return b
}

// farRig is a follower whose search for a leader 25000 units away ran out of
// budget at t0, the hierarchy route and then the swim route.
func farRig(t *testing.T) (*rig, Point) {
	t.Helper()
	b, goal := farBot(t, 200), farAt(1763, 200)
	if _, st := b.walk.GoTo(goal, 50, Follow, t0); st != Unreachable || b.walk.reason != reasonBudget ||
		b.walk.searches != 1 || b.walk.swimSearches != 1 {
		t.Fatalf("first walk: status %v (%s), %d and %d searches, want one of each out of budget",
			st, b.walk.reason, b.walk.searches, b.walk.swimSearches)
	}
	return b, goal
}

// TestWalkerFarFollowRepeat: a follow plan that would repeat one that just ran
// out of budget toward a far goal runs the hierarchy search alone, and any
// change that could end the swim search otherwise runs it too.
func TestWalkerFarFollowRepeat(t *testing.T) {
	// The failed way is 25008 units: an eighth is 3126.
	shifted := func(cells int) Point { return farAt(1763, 200+cells) }
	for _, tc := range []struct {
		name    string
		move    int // the bot's steps east since, in cells
		goal    Point
		purpose Purpose
		after   time.Duration
		door    bool
		speed   int32 // the bot's swim speed now
		swam    bool
	}{
		{name: "leader moved a Repath", goal: shifted(16), purpose: Follow, after: time.Second},
		{name: "leader stands, purpose changed", goal: shifted(16), purpose: FollowStill, after: time.Second},
		{name: "leader moved under an eighth of the way", goal: shifted(190), purpose: Follow, after: 30 * time.Second},
		{name: "leader moved over an eighth of the way", goal: shifted(200), purpose: Follow, after: time.Second, swam: true},
		{name: "bot moved a segment", move: 30, goal: shifted(16), purpose: Follow, after: time.Second},
		{name: "bot moved farther", move: 40, goal: shifted(16), purpose: Follow, after: time.Second, swam: true},
		{name: "a door changed", goal: shifted(16), purpose: Follow, after: time.Second, door: true, swam: true},
		{name: "swim limit grew a little", goal: shifted(16), purpose: Follow, after: time.Second, speed: 60},
		{name: "swim limit grew", goal: shifted(16), purpose: Follow, after: time.Second, speed: 70, swam: true},
		{name: "walkRetry passed", goal: shifted(16), purpose: Follow, after: walkRetry, swam: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := farRig(t)
			if tc.door {
				// The kept failure's door count, against the table's.
				b.walk.far.doors++
			}
			if tc.speed != 0 {
				b.world.Self.SwimSpeed = tc.speed
			}
			if tc.move != 0 {
				b.stopAt(farAt(200+tc.move, 200), t0)
			}
			a, st := b.walk.GoTo(tc.goal, 50, tc.purpose, at(tc.after))
			if b.walk.searches != 2 {
				t.Errorf("%d hierarchy searches, want every plan's", b.walk.searches)
			}
			if got, want := b.walk.swimSearches-1, map[bool]int{true: 1}[tc.swam]; got != want {
				t.Errorf("%d swim searches, want %d", got, want)
			}
			if st != Unreachable || a.Kind() != ActHold || b.walk.reason != reasonBudget || !b.walk.swimRefused {
				t.Errorf("status %v kind %v (%s, swim refused %v), want unreachable for the budget, the swim refused",
					st, a.Kind(), b.walk.reason, b.walk.swimRefused)
			}
		})
	}
}

// TestWalkerFarFollowRoutes: a route a repeat's hierarchy search finds is
// walked at once, and a leader that went into water is swum after.
func TestWalkerFarFollowRoutes(t *testing.T) {
	t.Run("the hierarchy finds a way", func(t *testing.T) {
		b, goal := farRig(t)
		b.walk.plan.Budget = walkBudget
		goal.Y += 256
		if a, st := b.walk.GoTo(goal, 50, Follow, at(time.Second)); st != Walking || a.Kind() != ActMove {
			t.Errorf("status %v kind %v (%s), want a move", st, a.Kind(), b.walk.reason)
		}
	})
	t.Run("the leader went into water", func(t *testing.T) {
		b, _ := farRig(t)
		b.walk.plan.Budget = walkBudget
		b.walk.GoTo(farAt(1763, 155), 50, Follow, at(time.Second))
		if b.walk.swimSearches != 2 {
			t.Errorf("%d swim searches, want the water searched", b.walk.swimSearches)
		}
	})
}

// TestWalkerFarFollowLeaderWalksOn: a follower whose far leader walks on, past
// the budget until the twentieth slot, starts at the same slot as one that
// keeps no failure, after as many hierarchy searches and fewer swim searches.
func TestWalkerFarFollowLeaderWalksOn(t *testing.T) {
	const slots, routable = 30, 20
	follow := func(keep bool) (started, hier, swam int) {
		b := farBot(t, 200)
		for i := range slots {
			if i == routable {
				b.walk.plan.Budget = walkBudget
			}
			if !keep {
				b.walk.far = farFailure{}
			}
			if _, st := b.walk.GoTo(farAt(1763, 200+16*i), 50, Follow, at(time.Duration(i)*8*time.Second)); st == Walking {
				return i, b.walk.searches, b.walk.swimSearches
			}
		}
		t.Fatalf("keep %v: the follower never started", keep)
		return 0, 0, 0
	}
	start, hier, swam := follow(false)
	keptStart, keptHier, keptSwam := follow(true)
	t.Logf("no failure kept: started at slot %d, %d hierarchy and %d swim searches; kept: slot %d, %d and %d",
		start, hier, swam, keptStart, keptHier, keptSwam)
	if start != routable || keptStart != start || keptHier != hier {
		t.Errorf("started at slot %d after %d searches, want %d and %d as with no failure kept", keptStart, keptHier, start, hier)
	}
	// Twenty failed slots, 8 s apart: the swim search runs once a minute. The
	// route around the wall weighs one more swim.
	if swam != routable+1 || keptSwam != 3+1 {
		t.Errorf("%d and %d swim searches, want %d and 4", swam, keptSwam, routable+1)
	}
}

// TestWalkerFarFollowKept: which failures are kept: neither a near goal's, a
// walk to a place's, one of a walk kept off an area or refused columns, one
// from one-way-out ground, nor one that ran no swim search.
func TestWalkerFarFollowKept(t *testing.T) {
	karma := Hooks{KarmaArea: func(botclient.Point, botclient.Point) func(x, y int) bool {
		return func(int, int) bool { return false }
	}}
	for _, tc := range []struct {
		name          string
		from          int // the bot's cell along the way
		first, second Purpose
		hooks         Hooks
	}{
		{"a near goal", 600, Follow, Follow, Hooks{}},
		{"walks to a place", 200, Place, Place, Hooks{}},
		{"a walk to a place, then a follow", 200, Place, Follow, Hooks{}},
		{"a follow, then a walk to a place", 200, Follow, Place, Hooks{}},
		{"walks kept off an area", 200, Follow, Follow, karma},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := farBot(t, 200)
			b.stopAt(farAt(tc.from, 200), t0)
			b.walk.hooks = tc.hooks
			for i, purpose := range []Purpose{tc.first, tc.second} {
				g := farAt(1763, 200)
				g.Y += int32(i * 256)
				b.walk.GoTo(g, 50, purpose, at(time.Duration(i)*time.Second))
			}
			if b.walk.swimSearches != 2 {
				t.Errorf("%d swim searches, want both", b.walk.swimSearches)
			}
		})
	}
	t.Run("an area since", func(t *testing.T) {
		b, goal := farRig(t)
		b.walk.hooks = karma
		goal.Y += 256
		b.walk.GoTo(goal, 50, Follow, at(time.Second))
		if b.walk.swimSearches != 2 {
			t.Errorf("%d swim searches, want the walk off the area searched", b.walk.swimSearches)
		}
	})
	t.Run("a walk with refused columns", func(t *testing.T) {
		b, goal := farRig(t)
		// The same walk planning again after a blocked stop: its columns stand.
		b.walk.far = farFailure{}
		b.walk.status, b.walk.endedAt = Walking, time.Time{}
		b.walk.plan.Avoid.AddLine(toLoc(farAt(200, 200)), toLoc(farAt(210, 210)))
		b.walk.GoTo(goal, 50, Follow, at(time.Second))
		goal.Y += 256
		swam := b.walk.swimSearches
		b.walk.GoTo(goal, 50, Follow, at(2*time.Second))
		if b.walk.swimSearches != swam+1 {
			t.Errorf("%d more swim searches, want one", b.walk.swimSearches-swam)
		}
	})
	t.Run("no water near the way", func(t *testing.T) {
		b := farBot(t, 280)
		b.walk.GoTo(farAt(1763, 280), 50, Follow, t0)
		if b.walk.swimSearches != 0 {
			t.Fatalf("%d swim searches, want none without water", b.walk.swimSearches)
		}
		// The leader came toward the water.
		b.walk.GoTo(farAt(1763, 200), 50, Follow, at(time.Second))
		if b.walk.swimSearches != 1 {
			t.Errorf("%d swim searches, want the water searched", b.walk.swimSearches)
		}
	})
	t.Run("a drop from one-way ground", func(t *testing.T) {
		from := scenePoint(geotest.BridgeWestDeck, 0, 0)
		goal := from
		goal.Y += followFar + 2000
		beside := from
		beside.Y += 500
		keys := append(navWindow(0, 0, 1, 0), navWindow(1, 1, 6, 1)...)
		n, err := buildTestNavWater(geotest.Scenes(), keys, nav.NewWater([]nav.WaterBox{waterAt(beside)}))
		if err != nil {
			t.Fatal(err)
		}
		b, _, _ := newRig(t, n, from)
		b.world.Self.SwimSpeed = 50
		b.walk.plan.Budget = 0
		for i := range 2 {
			if _, st := b.walk.GoTo(goal, 50, Follow, at(time.Duration(i)*time.Second)); st != Unreachable || b.walk.reason != reasonBudget {
				t.Fatalf("status %v (%s), want the drop out of budget", st, b.walk.reason)
			}
			goal.Y += 256
		}
		if b.walk.swimSearches != 2 {
			t.Errorf("%d swim searches, want both", b.walk.swimSearches)
		}
	})
}
