package spots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

type fakeClock struct{}

func (fakeClock) Now() time.Time { return t0 }

func (fakeClock) NewTimer(time.Duration) botclient.Timer { panic("spots: no timer") }

// pointRig is a bot of spots on the split navigation n, with its walker.
func pointRig(t *testing.T, n *botclient.Nav, reg *botclient.SpotRegistry) *Spots {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
	w.SetGround(n.Engine)
	p := botclient.DefaultPersona()
	cfg := &botclient.BrainConfig{Persona: p, Spots: reg}
	wk := walk.New(w, fakeClock{}, nil, botmetrics.NewRegistry().NewBot(), n, walk.Hooks{})
	return New(Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Walker: wk})
}

// TestSpotPointComputedOnce checks that a spot's point, asked by two bots
// sharing the spot registry from the same SCC, computes clusters the first time
// only, though the hierarchy's LRU keeps nothing (#496): the second answer is
// the first's, from the registry, its centre from the place table.
func TestSpotPointComputedOnce(t *testing.T) {
	for _, tt := range []struct {
		name string
		x    int32 // the spot's centre
	}{
		{name: "centre on open ground", x: 7000},
		{name: "centre on the wall, snapped west", x: 8224},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n := *splitNav(t)
			n.Hier = nav.NewHierarchy(n.Hier.Graph(), n.Engine, n.Water, 0)
			reg := botclient.NewSpotRegistry([]datapack.Spot{{Maker: "spot", Center: datapack.Point{X: tt.x, Y: 2000}, MinLevel: 3, MaxLevel: 6, MaximumNPCs: 9}}, 1)
			s, other := pointRig(t, &n, reg), pointRig(t, &n, reg)
			here, ok := s.walker.Locate(Point{X: 7900, Y: 2000})
			if !ok {
				t.Fatal("bot off the navigation")
			}
			there, ok := other.walker.Locate(Point{X: 7800, Y: 2100})
			if !ok {
				t.Fatal("other bot off the navigation")
			}
			first, ok := s.SpotPoint(0, here)
			if !ok {
				t.Fatal("no spot point")
			}
			before := n.Hier.Stats()
			for i, ask := range []func() (walk.NavPoint, bool){
				func() (walk.NavPoint, bool) { return s.SpotPoint(0, here) },
				func() (walk.NavPoint, bool) { return other.SpotPoint(0, there) },
			} {
				got, ok := ask()
				if !ok || got.At != first.At || !n.Hier.SameSCC(got.M, here.M) {
					t.Fatalf("ask %d: %+v %v, want %+v", i, got.At, ok, first.At)
				}
			}
			if st := n.Hier.Stats(); st.Computed != before.Computed {
				t.Errorf("asking again computed %d clusters, want none", st.Computed-before.Computed)
			}
		})
	}
}

// TestSpotPointSeparateSides holds a spot on the far side of the wall to the
// bot's own SCC: the centre is no walk for it, and no cell within the snap is.
func TestSpotPointSeparateSides(t *testing.T) {
	n := splitNav(t)
	reg := botclient.NewSpotRegistry([]datapack.Spot{{Maker: "east", Center: datapack.Point{X: 9500, Y: 2000}, MinLevel: 3, MaxLevel: 6, MaximumNPCs: 9}}, 1)
	s := pointRig(t, n, reg)
	here, ok := s.walker.Locate(Point{X: 7900, Y: 2000})
	if !ok {
		t.Fatal("bot off the navigation")
	}
	if got, ok := s.SpotPoint(0, here); ok {
		t.Fatalf("a spot behind the wall has the point %+v for the bot", got.At)
	}
	if _, ok := s.SpotPoint(5, here); ok {
		t.Error("a point for a spot not in the registry")
	}
}
