package spots

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// square is a territory of the square x0..x1, y0..y1.
func square(x0, x1, y0, y1 int32) *datapack.Territory {
	return &datapack.Territory{Nodes: []datapack.Point{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}}
}

func TestLegNear(t *testing.T) {
	ter := square(1000, 2000, 1000, 2000)
	for _, tt := range []struct {
		name string
		a, b Point
		rng  float64
		want bool
	}{
		{"an end inside", Point{X: 1500, Y: 1500}, Point{X: 5000, Y: 5000}, 0, true},
		{"across it", Point{X: 0, Y: 1500}, Point{X: 3000, Y: 1500}, 0, true},
		{"beside it within the range", Point{X: 0, Y: 3000}, Point{X: 3000, Y: 3000}, 1000, true},
		{"beside it past the range", Point{X: 0, Y: 3500}, Point{X: 3000, Y: 3500}, 1000, false},
		{"far off the box", Point{X: -9000, Y: -9000}, Point{X: -8000, Y: -8000}, 1000, false},
		{"a leg's end within the range of a corner", Point{X: 2500, Y: 2500}, Point{X: 4000, Y: 4000}, 800, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := legNear(ter, tt.a, tt.b, tt.rng); got != tt.want {
				t.Errorf("legNear = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSegDist(t *testing.T) {
	for _, tt := range []struct {
		name       string
		a, b, c, d Point
		want       float64
	}{
		{"crossing", Point{X: 0, Y: 0}, Point{X: 10, Y: 10}, Point{X: 0, Y: 10}, Point{X: 10, Y: 0}, 0},
		{"parallel", Point{X: 0, Y: 0}, Point{X: 10, Y: 0}, Point{X: 0, Y: 5}, Point{X: 10, Y: 5}, 5},
		{"end to end", Point{X: 0, Y: 0}, Point{X: 3, Y: 0}, Point{X: 6, Y: 4}, Point{X: 9, Y: 4}, 5},
		{"a point segment", Point{X: 0, Y: 0}, Point{X: 0, Y: 0}, Point{X: 3, Y: 4}, Point{X: 3, Y: 4}, 5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := segDist(tt.a, tt.b, tt.c, tt.d); got != tt.want {
				t.Errorf("segDist = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestRouteSafe holds the far walk's route check: a route that comes within the
// aggro range of an aggressive spot above the walker's level is unsafe.
func TestRouteSafe(t *testing.T) {
	hostile := farmSpot("hostile", 3000, 18, 22)
	hostile.AggroLevel, hostile.AggroRange = 30, 500
	hostile.Territory = square(2500, 3500, 1500, 2500)
	tame := farmSpot("tame", 6000, 18, 22)
	tame.AggroLevel = 10
	tame.Territory = square(5500, 6500, 1500, 2500)
	s := claimer(t, splitNav(t), botclient.NewSpotRegistry([]datapack.Spot{hostile, tame}, 1), 20)
	for _, tt := range []struct {
		name string
		path []Point
		want bool
	}{
		{"through the hostile spot", []Point{{X: 1000, Y: 2000}, {X: 4000, Y: 2000}}, false},
		{"past it within its aggro range", []Point{{X: 1000, Y: 2800}, {X: 4000, Y: 2800}}, false},
		{"around it", []Point{{X: 1000, Y: 5000}, {X: 4000, Y: 5000}}, true},
		{"through the tame spot", []Point{{X: 5000, Y: 2000}, {X: 7000, Y: 2000}}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := s.routeSafe(tt.path, 20, t0); got != tt.want {
				t.Errorf("routeSafe = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestFarWalkClaimsTheNearestSafe holds claimFar: spots past Wander and within
// FarWalk, the nearest whose route is safe, its verdict kept.
func TestFarWalkClaimsTheNearestSafe(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("far", 7000, 18, 22)}, 1)
	s := claimer(t, splitNav(t), reg, 20)
	s.p.Spots.Wander, s.p.Spots.MaxTravel, s.p.Spots.FarWalk = 3000, 3000, 20000
	here, ok := s.walker.Locate(Point{X: 1000, Y: 2000})
	if !ok {
		t.Fatal("off the navigation")
	}
	s.visit.tiered = true // a lower trip's mark, to be cleared by a spot of the bot's level
	if !s.claimFar(here, at(0)) {
		t.Fatal("no far walk claimed")
	}
	if s.visit.tiered {
		t.Error("tiered still set after a far walk to a spot of the bot's level")
	}
	if f := s.Farm(); !f.Held || f.Spot != 0 {
		t.Errorf("farm %+v, want the far spot", f)
	}
	if c, known := s.farKnown(0, here.At, 20); !known || !s.farClear(c, t0) {
		t.Errorf("verdict %+v known %v, want a safe one kept", c, known)
	}
	if _, known := s.farKnown(0, Point{X: 1000 + farReuse + 1, Y: 2000}, 20); known {
		t.Error("a verdict holds from past farReuse")
	}
	if _, known := s.farKnown(0, here.At, 10); known {
		t.Error("a verdict holds for another level")
	}
}
