package spots

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// passed is an aggressive spot of level on the walk east from (1000, 2000), of half.
func passed(name string, level int, half datapack.Half) datapack.Spot {
	sp := farmSpot(name, 3000, level-2, level+2)
	sp.AggroLevel, sp.AggroRange, sp.Half = level, 500, half
	sp.Territory = square(2500, 3500, 1500, 2500)
	return sp
}

// TestRouteReadsTheHalfThatStands holds which day and night spots a walk reads (#1642): a
// spot counts until its half has been off for switchLag (six game minutes), and again when
// its half comes on within walkHorizon (180 game minutes). A game day is 1440 minutes, night
// the first 360.
func TestRouteReadsTheHalfThatStands(t *testing.T) {
	for _, tt := range []struct {
		name   string
		self   botclient.Self
		half   datapack.Half
		absent bool
	}{
		{"all day", gameTime(720), datapack.AllDay, false},
		{"night spot at noon", gameTime(720), datapack.NightOnly, true},
		{"night spot by night", gameTime(100), datapack.NightOnly, false},
		{"night spot, the day just begun", gameTime(365), datapack.NightOnly, false},
		{"night spot, the old half deleted", gameTime(366), datapack.NightOnly, true},
		{"night spot, night past the horizon", gameTime(1259), datapack.NightOnly, true},
		{"night spot, night within the horizon", gameTime(1260), datapack.NightOnly, false},
		{"day spot by night", gameTime(100), datapack.DayOnly, true},
		{"day spot by day", gameTime(720), datapack.DayOnly, false},
		{"day spot, the night just begun", gameTime(5), datapack.DayOnly, false},
		{"day spot, day past the horizon", gameTime(179), datapack.DayOnly, true},
		{"day spot, day within the horizon", gameTime(180), datapack.DayOnly, false},
		{"day spot, its night within the horizon", gameTime(1380), datapack.DayOnly, false},
		{"night spot, no game time", botclient.Self{ObjectID: selfID}, datapack.NightOnly, false},
		{"day spot, no game time", botclient.Self{ObjectID: selfID}, datapack.DayOnly, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := clocked(t, botclient.NewSpotRegistry([]datapack.Spot{passed("p", 40, tt.half)}, 1), tt.self)
			if got := s.absent(s.spotAt(0), t0); got != tt.absent {
				t.Errorf("absent = %v, want %v", got, tt.absent)
			}
		})
	}
}

// TestFarRouteReadsTheHalfWithoutPlanningAgain holds that a far walk's kept verdict is
// read by the half at each use: a night spot above the bot on the way bars the walk by
// night and not by day, and the change of the day plans no route again.
func TestFarRouteReadsTheHalfWithoutPlanningAgain(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{passed("night", 40, datapack.NightOnly), farmSpot("far", 7000, 18, 22)}, 1)
	s := clocked(t, reg, gameTime(100))
	s.p.Spots.Wander, s.p.Spots.MaxTravel, s.p.Spots.FarWalk = 3000, 3000, 20000
	here, ok := s.walker.Locate(Point{X: 1000, Y: 2000})
	if !ok {
		t.Fatal("off the navigation")
	}
	if s.claimFar(here, t0) || !s.visit.farUnsafe {
		t.Fatalf("by night: farmed %q, farUnsafe %v, want the walk barred", farmed(s), s.visit.farUnsafe)
	}
	searches := s.walker.Searches()
	// Game minute 460: day, an hour of real time on. The pick's run sets the line's time.
	s.visit.route.now = at(time.Hour)
	if !s.claimFar(here, at(time.Hour)) || farmed(s) != "far" {
		t.Fatalf("by day: farmed %q, want the far spot", farmed(s))
	}
	if got := s.walker.Searches(); got != searches {
		t.Errorf("searches %d, want %d: the kept walk is read, not planned again", got, searches)
	}
}

// TestRouteReadingLeavesOutTheHalfThatIsOff holds that the packs of a walk, its risk and
// its line count a day and night pair once and read nothing of a spot that is off.
func TestRouteReadingLeavesOutTheHalfThatIsOff(t *testing.T) {
	spots := []datapack.Spot{
		passed("day", 20, datapack.DayOnly), passed("night", 20, datapack.NightOnly),
		passed("always", 20, datapack.AllDay),
		farmSpot("far", 7000, 18, 22),
	}
	for i := range spots[:3] {
		spots[i].Aggressive, spots[i].Area = 2, 1e6
	}
	s := clocked(t, botclient.NewSpotRegistry(spots, 1), gameTime(720))
	var buf bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&buf, nil))
	c := farRoute{routed: true, passed: []routeHit{{i: 0}, {i: 1}, {i: 2}}, level: 20}
	want, _ := s.routeRead(&farRoute{passed: []routeHit{{i: 0}, {i: 2}}}, 20, t0)
	if pack, near := s.routeRead(&c, 20, t0); near != 2 || pack != want {
		t.Errorf("read pack %v of %d spots, want %v of 2", pack, near, want)
	}
	// What a death on the way taught about the night spot waits for the night.
	s.visit.hazard.Extend(1, at(24*time.Hour))
	if risk, _ := s.routeRisk(&c, 20, t0); risk != -1 {
		t.Errorf("risk %d by day, want none", risk)
	}
	// Game minute 100 of the next day.
	night := at((1440 - 720 + 100) * 10 * time.Second)
	if risk, _ := s.routeRisk(&c, 20, night); risk != 1 {
		t.Errorf("risk %d by night, want the night spot", risk)
	}
	s.logRoute(3, "claim", "kept", c, 20, -1, false, false, t0)
	if line := buf.String(); !strings.Contains(line, " passes=2 near=2 ") {
		t.Errorf("line %q, want passes=2 near=2", line)
	}
}

// TestHuntAsksTheWalkAtTheClocksTime holds that a demand hunt's claim, which no pick runs,
// reads the day of now: by day a night spot above the bot on the way is not there.
func TestHuntAsksTheWalkAtTheClocksTime(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{passed("night", 40, datapack.NightOnly), farmSpot("hunt", 7000, 18, 22)}, 1)
	s := clocked(t, reg, gameTime(720))
	s.clock = fakeClock{}
	if _, ok := reg.ClaimN([]int{1}, 1); !ok {
		t.Fatal("no room at the hunt spot")
	}
	if !s.TakeHunt(1, Point{X: 7000, Y: 2000}, 1) || farmed(s) != "hunt" {
		t.Errorf("farmed %q, want the hunt spot", farmed(s))
	}
}
