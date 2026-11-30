package botclient

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestSwimAshorePastBreath: a bot in water with no landing within one
// breath's swim (swim speed times swimBreath) still claims a spot and swims
// to the nearest landing, logging the long swim once; from the landing the
// walk goes on to the spot over dry ground. The home run's hz509 and hz553
// stood 1640 and 1890 units out in the sea off Talking Island, past the
// 1200 of their breath: they claimed nothing and never moved (#809). Here
// the lake's shores are 500 units from its middle and the breath 240.
func TestSwimAshorePastBreath(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	shore, lake := Point{X: 3500, Y: 500}, Point{X: 5500, Y: 500}
	p := DefaultPersona()
	p.IdleChance = 0
	b, _, reg := newNavBrain(t, n, p, lake)
	var logged bytes.Buffer
	b.log = slog.New(slog.NewTextHandler(&logged, nil))
	b.world.Self.Level, b.world.Self.SwimSpeed = 5, 10
	b.cfg.Spots = NewSpotRegistry([]datapack.Spot{testSpot("shore", shore.X, shore.Y, 3, 6, 9)}, 1)
	if breath := b.walker().plan.Swim; breath >= 500 {
		t.Fatalf("breath %v, want below the 500 to either shore", breath)
	}

	_, _, swum := walkToSpot(t, b, n)
	if !swum {
		t.Error("the walk never swam")
	}
	if got := strings.Count(logged.String(), "swimming ashore past one breath"); got != 1 {
		t.Errorf("long swim logged %d times, want once:\n%s", got, logged.String())
	}
	if s := reg.Collect(at(time.Hour)); s.NavBlocked+s.NavDesync != 0 {
		t.Errorf("blocked %d desync %d, want none", s.NavBlocked, s.NavDesync)
	}
}

// TestSwimAshoreToSpotSide: the landing a bot in water swims out to is one
// from which a spot lies within its travel (spotsFrom), not merely the
// nearest: here the bot floats in a bay 300 units off its west shore and
// 700 off its east one, both on ground the hierarchy joins round the bay's
// north end, and its only spot lies 500 east of the east shore, out of
// travel from the west. It claims the spot, swims east and walks to it.
func TestSwimAshoreToSpotSide(t *testing.T) {
	bay := nav.WaterBox{X1: 5000, Y1: -100, X2: 6000, Y2: 2000, MinZ: -50, MaxZ: 50}
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{bay}))
	if err != nil {
		t.Fatal(err)
	}
	spot, lake := Point{X: 6500, Y: 500}, Point{X: 5300, Y: 500}
	p := DefaultPersona()
	p.IdleChance = 0
	p.Spots.MaxTravel, p.Spots.Wander = 800, 200
	b, _, reg := newNavBrain(t, n, p, lake)
	b.world.Self.Level, b.world.Self.SwimSpeed = 5, 50
	b.cfg.Spots = NewSpotRegistry([]datapack.Spot{testSpot("east", spot.X, spot.Y, 3, 6, 9)}, 1)
	land, ok := b.ashore(mustLocate(t, b, lake))
	if !ok || int(land.at.X) < bay.X2 {
		t.Fatalf("landing %+v (%v), want the east shore past X %d", land.at, ok, bay.X2)
	}
	end, first, swum := walkToSpot(t, b, n)
	if !swum {
		t.Error("the walk never swam")
	}
	if first.X <= lake.X {
		t.Errorf("first move to %+v heads west, want east", first)
	}
	if int(end.X) < bay.X2 {
		t.Errorf("arrived at %+v, want east of the lake", end)
	}
	if s := reg.Collect(at(time.Hour)); s.NavBlocked+s.NavDesync != 0 {
		t.Errorf("blocked %d desync %d, want none", s.NavBlocked, s.NavDesync)
	}
}

// mustLocate is p on b's hierarchy.
func mustLocate(t *testing.T, b *Brain, p Point) navPoint {
	t.Helper()
	b.walker()
	np, ok := b.locate(p)
	if !ok {
		t.Fatalf("%+v not on the hierarchy", p)
	}
	return np
}

// walkToSpot runs b's spot rule, answering each move as the server would,
// until the bot stands at its spot: it claims one on the first decision and
// every segment passes the walker's checks. It returns where the bot
// stands, the first move's target and whether any segment swam.
func walkToSpot(t *testing.T, b *Brain, n *Nav) (end, first Point, swum bool) {
	t.Helper()
	now := at(time.Second)
	for i := 0; ; i++ {
		if i > 80 {
			t.Fatalf("not at the spot after 80 decisions: at %+v, walk %q", end, b.walk.failed())
		}
		a, ok := b.ruleSpot(now)
		if i == 0 && !b.spot.held {
			t.Fatal("no spot claimed from the lake")
		}
		if b.spot.arrived {
			return end, first, swum
		}
		if !ok || a.kind != actMove {
			t.Fatalf("decision %d: rule took %v, kind %v (walk %q), want a move", i, ok, a.kind, b.walk.failed())
		}
		if ok, err := b.send(a, now); !ok || err != nil {
			t.Fatalf("send: sent %v, %v", ok, err)
		}
		origin, to := moveOrigin(a.payload), moveTarget(a.payload)
		if i == 0 {
			first = to
		}
		if !b.walk.segmentOK(origin, to) {
			t.Fatalf("segment %+v -> %+v fails the walker's checks", origin, to)
		}
		if _, _, ok := n.Water.Span(toLoc(origin), toLoc(to)); ok {
			swum = true
		}
		b.handle([]Event{segAnswer(origin, to)}, now)
		now, end = now.Add(b.world.Self.arrival().Sub(now)+positionTick+time.Millisecond), to
	}
}
