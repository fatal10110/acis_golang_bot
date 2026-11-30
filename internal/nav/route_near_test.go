package nav

import (
	"context"
	"math/rand/v2"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/geo/engine"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/geo/location"
)

// The small hall, for near routes (#640): a hall walled on four sides and
// roofed, astride the boundary x = 448 of two 32-cell cluster columns, with
// a doorway in its west and east walls on the rows of the two outdoor points
// either side of it. The points are a cluster side apart, in neighbouring
// clusters, and the way round the hall's north or south wall is a few cells
// longer than their line through both doorways.
const (
	smallX0, smallY0 = 440, 424 // the walls' outer corner, region-local cells
	smallX1, smallY1 = 456, 436
	smallDoor0       = 429 // the doorways' rows, in both end walls
	smallDoor1       = 431
)

var (
	smallWest = geotest.Point{CellX: 432, CellY: 430, Z: geotest.Ground}
	smallEast = geotest.Point{CellX: 464, CellY: 430, Z: geotest.Ground}
)

// smallHall returns the small hall's terrain.
func smallHall() *geotest.Terrain {
	t := &geotest.Terrain{}
	t.Raise(smallX0, smallY0, smallX1, smallY0, geotest.Wall).Raise(smallX0, smallY1, smallX1, smallY1, geotest.Wall)
	for _, x := range []int{smallX0, smallX1} {
		t.Raise(x, smallY0, x, smallDoor0-1, geotest.Wall).Raise(x, smallDoor1+1, x, smallY1, geotest.Wall)
	}
	return t.AddDeck(smallX0+1, smallY0+1, smallX1-1, smallY1-1, coveredRoof)
}

// smallCells counts the points, every 8 units along route, under the small
// hall's roof.
func smallCells(route []location.Location) int {
	ox, oy := regionOrigin()
	n := 0
	for i := 1; i < len(route); i++ {
		a, b := route[i-1], route[i]
		steps := max(1, int(segLen(a, b)/8))
		for k := 0; k <= steps; k++ {
			f := float64(k) / float64(steps)
			x := engine.GeoX(a.X+int(f*float64(b.X-a.X))) - ox
			y := engine.GeoY(a.Y+int(f*float64(b.Y-a.Y))) - oy
			if x > smallX0 && x < smallX1 && y > smallY0 && y < smallY1 {
				n++
			}
		}
	}
	return n
}

// smallHier builds the hierarchy over the small hall at 32-cell clusters,
// at the default covered cost, with the given cap on a near route's free
// search (0: ClusterCells squared).
func smallHier(t *testing.T, sameCap int) (*Planner, *Hierarchy) {
	t.Helper()
	e, err := buildEngine(smallHall())
	if err != nil {
		t.Fatal(err)
	}
	image, _, err := Build(context.Background(), BuildConfig{Engine: e, Clusters: window(32, 11, 11, 15, 15), ClusterCells: 32, Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	g, err := parseGraph(image)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHierarchy(g, e, nil, DefaultMemberCacheBytes)
	h.sameCap = sameCap
	return &Planner{Engine: e, Lmax: testLmax, CollisionHeight: 23, Budget: 400000}, h
}

// TestRouteNearGoesRound routes between two outdoor ends of neighbouring
// clusters a cluster side apart either side of the small hall (#640). The
// abstract search joins each end to its cluster's entrance nodes by straight
// lines, blind to the roof, and takes the crossing inside the hall; the near
// route's free cell search goes round it, in both directions.
func TestRouteNearGoesRound(t *testing.T) {
	p, h := smallHier(t, testSameCap(t))
	rng := rand.New(rand.NewPCG(5, 11))
	for _, tc := range []struct {
		name     string
		from, to geotest.Point
	}{
		{"west to east", smallWest, smallEast},
		{"east to west", smallEast, smallWest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			from, to := loc(tc.from), loc(tc.to)
			route, err := h.Route(p, from, to, nil)
			if err != nil {
				t.Fatal(err)
			}
			checkRoute(t, p, rng, route, from, to)
			if in := smallCells(route); in > 0 {
				t.Errorf("route %v passes %d points under the roof, want none", route, in)
			}
		})
	}
}

// TestRouteNearFallsBack caps the near route's free search under the cells
// the way round takes (#640): nearRoute reports false having charged the
// cap to the budget, and Route still answers, through the hierarchy. Ends
// more than a cluster side apart skip the near route, charging nothing.
func TestRouteNearFallsBack(t *testing.T) {
	const capCells = 8
	p, h := smallHier(t, capCells)
	s := getScratch()
	defer putScratch(s)
	far := geotest.Point{CellX: smallEast.CellX + 8, CellY: smallEast.CellY, Z: geotest.Ground}
	for _, tc := range []struct {
		name     string
		from, to geotest.Point
		charged  int
	}{
		{"capped", smallWest, smallEast, capCells},
		{"far", smallWest, far, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := endsQuery(t, p, h, tc.from, tc.to)
			b := routeBudget{cells: p.Budget, nodes: abstractBudget}
			dry := p.withCovered(h.graph.covered) // as Route weighs its legs
			dry.Swim = 0
			if route, ok := h.nearRoute(s, &dry, &q, &b); ok {
				t.Fatalf("nearRoute answered %v, want no route", route)
			}
			if got := p.Budget - b.cells; got != tc.charged {
				t.Errorf("nearRoute charged %d cells, want %d", got, tc.charged)
			}
			from, to := loc(tc.from), loc(tc.to)
			route, err := h.Route(p, from, to, nil)
			if err != nil {
				t.Fatal(err)
			}
			checkRoute(t, p, rand.New(rand.NewPCG(3, 4)), route, from, to)
		})
	}
}
