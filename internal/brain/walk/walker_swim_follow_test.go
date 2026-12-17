package walk

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// The river: flat ground, water over columns 200-237 (608 units wide) from
// the region's north edge down to row 440, so the only dry way across is
// south of it, the far bridge. Clusters 0-1 by 0-1 hold it.
var (
	riverOnce sync.Once
	riverNav  *botclient.Nav
	riverErr  error
)

func riverPoint(cx, cy int) Point {
	return Point{X: int32(geotest.CellWorldX(cx)), Y: int32(geotest.CellWorldY(cy))}
}

func testRiverNav(t *testing.T) *botclient.Nav {
	t.Helper()
	riverOnce.Do(func() {
		river := nav.WaterBox{
			X1: geotest.CellWorldX(200) - 8, Y1: geotest.CellWorldY(0) - 8,
			X2: geotest.CellWorldX(237) + 8, Y2: geotest.CellWorldY(440) + 8,
			MinZ: -50, MaxZ: 50,
		}
		riverNav, riverErr = buildTestNavWater(&geotest.Terrain{}, navWindow(0, 0, 1, 1), nav.NewWater([]nav.WaterBox{river}))
	})
	if riverErr != nil {
		t.Fatal(riverErr)
	}
	return riverNav
}

// TestFollowerSwimsAcrossRiver checks the follower's weigh of a swim
// against the dry way round (#942): a follower swims across the river when
// one breath covers the swim and the far bridge makes the dry route both
// 1.5 times and 3000 units longer; it walks dry when the bridge is near,
// when the swim takes more than a breath, and on any walk but a follow.
// Each follow plan logs its kind and its ratio to the straight line.
func TestFollowerSwimsAcrossRiver(t *testing.T) {
	n := testRiverNav(t)
	for _, tc := range []struct {
		name        string
		start, dest Point
		purpose     Purpose
		swim        int32
		want        string // the follow plan's kind, "" for no log line
		swims       bool
	}{
		{"far bridge", riverPoint(150, 100), riverPoint(290, 100), Follow, 50, "swim", true},
		{"far bridge, leader standing", riverPoint(150, 100), riverPoint(290, 100), FollowStill, 50, "swim", true},
		// About 1.2 times the straight line.
		{"near bridge", riverPoint(150, 400), riverPoint(290, 400), Follow, 50, "dry", false},
		// About 2.7 times the straight line, but under 3000 units longer.
		{"short detour", riverPoint(190, 380), riverPoint(250, 380), Follow, 50, "dry", false},
		// 480 units of breath for 608 of river.
		{"past one breath", riverPoint(150, 100), riverPoint(290, 100), Follow, 20, "dry", false},
		{"not a follower", riverPoint(150, 100), riverPoint(290, 100), Place, 50, "", false},
		{"leader in the river, no swim", riverPoint(150, 100), riverPoint(218, 100), Follow, 0, "unreachable", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, _ := newRig(t, n, tc.start)
			var logs bytes.Buffer
			b.walk.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			b.world.Self.SwimSpeed = tc.swim
			// HP unknown: a follower's swim is one 24 s breath (swimBudget);
			// walker_swim_budget_test.go budgets on HP.
			b.world.Self.HP, b.world.Self.MaxHP = 0, 0
			a, st := b.walk.GoTo(tc.dest, 0, tc.purpose, t0)
			t.Log(strings.TrimSpace(logs.String()))
			if tc.want == "unreachable" {
				if st != Unreachable || a.Kind() == ActMove {
					t.Fatalf("status %v kind %v, want unreachable and no move", st, a.Kind())
				}
			} else {
				if st != Walking || a.Kind() != ActMove {
					t.Fatalf("status %v kind %v (%s), want a move", st, a.Kind(), b.walk.reason)
				}
				if !b.walk.SegmentOK(moveOrigin(a.Payload()), moveTarget(a.Payload())) {
					t.Fatal("the first segment fails the walker's checks")
				}
				route := make([]location.Location, len(b.walk.planned))
				for i, p := range b.walk.planned {
					route[i] = toLoc(p)
				}
				if got := b.walk.plan.LongestSwim(route) > 0; got != tc.swims {
					t.Errorf("route swims %v, want %v", got, tc.swims)
				}
			}
			line := ""
			for l := range strings.Lines(logs.String()) {
				if strings.Contains(l, `msg="follow plan"`) {
					line = l
				}
			}
			switch {
			case tc.want == "" && line != "":
				t.Errorf("logged %q, want no follow plan line", line)
			case tc.want != "" && !strings.Contains(line, "kind="+tc.want):
				t.Errorf("follow plan line %q, want kind=%s", line, tc.want)
			case tc.want == "dry" || tc.want == "swim":
				if !strings.Contains(line, "ratio=") || !strings.Contains(line, "length=") {
					t.Errorf("follow plan line %q, want its length and ratio", line)
				}
			}
		})
	}
}

// TestSwimPays pins the threshold a follower swims at: the dry route at
// least 1.5 times the swim and at least 3000 units longer, both at once.
func TestSwimPays(t *testing.T) {
	for _, tc := range []struct {
		dry, swim float64
		want      bool
	}{
		{37819, 11670, true},  // the Gludio river of #942, 3.2 times
		{9000, 6000, true},    // both exactly met
		{8999, 6000, false},   // 1.5 times missed
		{14000, 10000, false}, // 4000 longer, but 1.4 times
		{5000, 2000, true},
		{4999, 2000, false}, // 2.5 times, 2999 longer
		{1000, 0, false},
	} {
		if got := swimPays(tc.dry, tc.swim); got != tc.want {
			t.Errorf("swimPays(%v, %v) = %v, want %v", tc.dry, tc.swim, got, tc.want)
		}
	}
}

// TestFollowerSwimReweighs checks that a follower whose swim search kept the
// dry route does not search again until its leader, or the bot, moves
// swimReweigh away: a moving leader starts a new walk every move, and a
// swim past one breath costs two full cell searches.
func TestFollowerSwimReweighs(t *testing.T) {
	n := testRiverNav(t)
	b, _, _ := newRig(t, n, riverPoint(150, 100))
	b.world.Self.SwimSpeed = 20                // 480 units of breath for 608 of river
	b.world.Self.HP, b.world.Self.MaxHP = 0, 0 // unknown HP: one 24 s breath
	swims := func(dest Point) bool {
		t.Helper()
		a, st := b.walk.GoTo(dest, 0, Follow, t0)
		if st != Walking || a.Kind() != ActMove {
			t.Fatalf("to %+v: status %v kind %v (%s), want a move", dest, st, a.Kind(), b.walk.reason)
		}
		route := make([]location.Location, len(b.walk.planned))
		for i, p := range b.walk.planned {
			route[i] = toLoc(p)
		}
		return b.walk.plan.LongestSwim(route) > 0
	}
	if swims(riverPoint(290, 100)) || !b.walk.keptDry.ok {
		t.Fatalf("past one breath: want the dry route kept, keptDry %+v", b.walk.keptDry)
	}
	kept := b.walk.keptDry
	// The leader moved 480 units: no search, its verdict stands.
	if swims(riverPoint(290, 130)) || b.walk.keptDry != kept {
		t.Errorf("leader 480 units on: want the dry route kept without a search, keptDry %+v, was %+v", b.walk.keptDry, kept)
	}
	// One breath now covers the river.
	b.world.Self.SwimSpeed = 50
	if !swims(riverPoint(290, 200)) {
		t.Error("leader 1600 units on: kept dry, want a new search to swim")
	}
	if b.walk.keptDry.ok {
		t.Error("keptDry still set after a swim")
	}
}
