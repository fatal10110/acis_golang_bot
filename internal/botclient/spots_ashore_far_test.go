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

	now, prev, swum := at(time.Second), Point{}, false
	for i := 0; ; i++ {
		if i > 80 {
			t.Fatalf("not at the spot after 80 decisions: at %+v, walk %q", prev, b.walk.failed())
		}
		a, ok := b.ruleSpot(now)
		if i == 0 && !b.spot.held {
			t.Fatal("no spot claimed from the lake")
		}
		if b.spot.arrived {
			break
		}
		if !ok || a.kind != actMove {
			t.Fatalf("decision %d: rule took %v, kind %v (walk %q), want a move", i, ok, a.kind, b.walk.failed())
		}
		if ok, err := b.send(a, now); !ok || err != nil {
			t.Fatalf("send: sent %v, %v", ok, err)
		}
		origin, to := moveOrigin(a.payload), moveTarget(a.payload)
		if !b.walk.segmentOK(origin, to) {
			t.Fatalf("segment %+v -> %+v fails the walker's checks", origin, to)
		}
		if _, _, ok := n.Water.Span(toLoc(origin), toLoc(to)); ok {
			swum = true
		}
		b.handle([]Event{segAnswer(origin, to)}, now)
		now, prev = now.Add(b.world.Self.arrival().Sub(now)+positionTick+time.Millisecond), to
	}
	if !swum {
		t.Error("the walk never swam")
	}
	if got := strings.Count(logged.String(), "swimming ashore past one breath"); got != 1 {
		t.Errorf("long swim logged %d times, want once:\n%s", got, logged.String())
	}
	if s := reg.Collect(now); s.NavBlocked+s.NavDesync != 0 {
		t.Errorf("blocked %d desync %d, want none", s.NavBlocked, s.NavDesync)
	}
}
