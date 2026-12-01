package nav

import (
	"context"
	"math/rand/v2"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/geo/engine"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/geo/location"
)

// The flank hall, after the Orc village's west hall (#893): a roofed hall
// walled on four sides, with a doorway in its west and east walls on the
// rows of the outdoor points either side of it, and a fence running north
// and south from its west wall out of the hall's 64-cell cluster (cells 384
// to 447 on each axis). The only way round leaves the cluster, about twice
// the line; through the hall a route pays the covered weight of its 29
// cells under the roof.
const (
	flankX0, flankY0 = 400, 404 // the walls' outer corner, region-local cells
	flankX1, flankY1 = 430, 426
	flankDoor0       = 413 // the doorways' rows, in both end walls
	flankDoor1       = 417
	flankFence0      = 370 // the fence's ends, outside the cluster
	flankFence1      = 460
)

var (
	flankWest = geotest.Point{CellX: 390, CellY: 415, Z: geotest.Ground}
	flankEast = geotest.Point{CellX: 440, CellY: 415, Z: geotest.Ground} // the west point's cluster
	flankNear = geotest.Point{CellX: 452, CellY: 415, Z: geotest.Ground} // the neighbouring cluster
)

// flankHall returns the flank hall's terrain.
func flankHall() *geotest.Terrain {
	t := &geotest.Terrain{}
	t.Raise(flankX0, flankY0, flankX1, flankY0, geotest.Wall).Raise(flankX0, flankY1, flankX1, flankY1, geotest.Wall)
	for _, x := range []int{flankX0, flankX1} {
		t.Raise(x, flankY0, x, flankDoor0-1, geotest.Wall).Raise(x, flankDoor1+1, x, flankY1, geotest.Wall)
	}
	t.Raise(flankX0, flankFence0, flankX0, flankY0, geotest.Wall).Raise(flankX0, flankY1, flankX0, flankFence1, geotest.Wall)
	return t.AddDeck(flankX0+1, flankY0+1, flankX1-1, flankY1-1, coveredRoof)
}

// flankCells counts the points, every 8 units along route, under the flank
// hall's roof.
func flankCells(route []location.Location) int {
	ox, oy := regionOrigin()
	n := 0
	for i := 1; i < len(route); i++ {
		a, b := route[i-1], route[i]
		steps := max(1, int(segLen(a, b)/8))
		for k := 0; k <= steps; k++ {
			f := float64(k) / float64(steps)
			x := engine.GeoX(a.X+int(f*float64(b.X-a.X))) - ox
			y := engine.GeoY(a.Y+int(f*float64(b.Y-a.Y))) - oy
			if x > flankX0 && x < flankX1 && y > flankY0 && y < flankY1 {
				n++
			}
		}
	}
	return n
}

// TestRouteFlankHall routes past the flank hall between two outdoor ends of
// one cluster, and of neighbouring clusters, whose way round leaves their
// clusters (#893). At the default covered cost the free search's cap and the
// cluster's box search reach only the hall, so the outdoor pass finds the way
// round; at a covered cost of 10 the hall is cheaper than the way round and
// the route keeps it, as the weighted search would; a route to a point
// inside still enters.
func TestRouteFlankHall(t *testing.T) {
	e, err := buildEngine(flankHall())
	if err != nil {
		t.Fatal(err)
	}
	hier := func(covered int) *Hierarchy {
		image, _, err := Build(context.Background(), BuildConfig{Engine: e, Clusters: window(64, 5, 5, 7, 7), ClusterCells: 64, Workers: 2, CoveredCost: covered})
		if err != nil {
			t.Fatal(err)
		}
		g, err := parseGraph(image)
		if err != nil {
			t.Fatal(err)
		}
		h := NewHierarchy(g, e, nil, DefaultMemberCacheBytes)
		h.sameCap = testSameCap(t)
		return h
	}
	h, h10 := hier(DefaultCoveredCost), hier(10)
	p := &Planner{Engine: e, Lmax: testLmax, CollisionHeight: 23, Budget: 400000}
	west, east, near := loc(flankWest), loc(flankEast), loc(flankNear)
	inside := loc(geotest.Point{CellX: 415, CellY: 415, Z: geotest.Ground})
	rng := rand.New(rand.NewPCG(8, 93))
	for _, tc := range []struct {
		name     string
		h        *Hierarchy
		from, to location.Location
		indoor   bool
	}{
		{"one cluster round", h, west, east, false},
		{"one cluster back", h, east, west, false},
		{"near clusters round", h, west, near, false},
		{"near clusters back", h, near, west, false},
		{"covered cost 10 through", h10, west, east, true},
		{"inside", h, west, inside, true},
		{"out", h, inside, east, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			route, err := tc.h.Route(p, tc.from, tc.to, nil)
			if err != nil {
				t.Fatal(err)
			}
			lp := tc.h.Planner(*p)
			checkRoute(t, &lp, rng, route, tc.from, tc.to)
			in := flankCells(route)
			if (in > 0) != tc.indoor {
				t.Errorf("route %v passes %d points under the roof, want indoor %v", route, in, tc.indoor)
			}
			if line := segLen(tc.from, tc.to); !tc.indoor && routeLength(route) > 4*line {
				t.Errorf("route %v is %.0f long, over 4 times the line %.0f", route, routeLength(route), line)
			}
		})
	}
}
