package nav

import (
	"math/rand/v2"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/geo/location"
)

// fenceLen is how far the fenced hall's fences run north and south of it,
// in cells.
const fenceLen = 150

// fencedHall is the covered hall with a fence running fenceLen cells north
// and south from its west wall, so the way round from the outdoor point west
// of it to the one east of it, about 340 cells, is 3.4 times their line of
// 100 cells, 59 of them under the roof: the Orc village's west building,
// whose only way round circles the village at 3.8 times the line (#640).
func fencedHall() *geotest.Terrain {
	return coveredHall().
		Raise(hallX0, hallY0-fenceLen, hallX0, hallY0, geotest.Wall).
		Raise(hallX0, hallY1, hallX0, hallY1+fenceLen, geotest.Wall)
}

// TestRouteCoveredFenced routes past the fenced hall (#640, owner decision of
// 2026-11-30: a route between two outdoor points goes round a building
// whenever a way round exists). At the default covered cost the cell search
// and the hierarchy go round, more than three times the line; at the cost of
// format 7 (10) the cell search still cuts through; a route with an end
// inside still enters.
func TestRouteCoveredFenced(t *testing.T) {
	e, err := buildEngine(fencedHall())
	if err != nil {
		t.Fatal(err)
	}
	image, _, err := Build(t.Context(), BuildConfig{Engine: e, Clusters: window(32, 11, 7, 15, 18), ClusterCells: 32, Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	g, err := parseGraph(image)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHierarchy(g, e, nil, DefaultMemberCacheBytes)
	h.sameCap = testSameCap(t)
	p := &Planner{Engine: e, Lmax: testLmax, CollisionHeight: 23, Budget: 400000}
	old := p.withCovered(10)
	west, east, inside := loc(hallWest), loc(hallEast), loc(hallInside)
	line := segLen(west, east)
	rng := rand.New(rand.NewPCG(7, 9))
	for _, tc := range []struct {
		name     string
		p        *Planner
		h        *Hierarchy // nil: the cell search
		from, to location.Location
		indoor   bool
	}{
		{"cell search round", p, nil, west, east, false},
		{"cell search back", p, nil, east, west, false},
		{"hierarchy round", p, h, west, east, false},
		{"hierarchy back", p, h, east, west, false},
		{"cell search at 10", &old, nil, west, east, true},
		{"cell search inside", p, nil, west, inside, true},
		{"hierarchy inside", p, h, west, inside, true},
		{"hierarchy out", p, h, inside, east, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var route []location.Location
			var err error
			if tc.h != nil {
				route, err = tc.h.Route(tc.p, tc.from, tc.to, nil)
			} else {
				route, err = tc.p.Route(tc.from, tc.to)
			}
			if err != nil {
				t.Fatal(err)
			}
			checkRoute(t, tc.p, rng, route, tc.from, tc.to)
			if in := hallCells(route); (in > 0) != tc.indoor {
				t.Errorf("route %v passes %d points under the roof, want indoor %v", route, in, tc.indoor)
			}
			if l := routeLength(route); !tc.indoor && (l < 3*line || l > 4*line) {
				t.Errorf("route %v is %.0f long, want round the fence, 3 to 4 times the line %.0f", route, l, line)
			}
		})
	}
}
