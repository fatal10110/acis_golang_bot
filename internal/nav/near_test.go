package nav

import (
	"sync"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// TestSCCNear asks which abstract SCCs lie near a point: every layer of a
// column counts, the radius bounds the cells, and what is gathered for a
// point is kept, so asking of another SCC there locates nothing.
func TestSCCNear(t *testing.T) {
	// A wall splits the region along columns 512-515, and a deck nothing
	// climbs to spans a cluster border west of it.
	terrain := (&geotest.Terrain{}).Raise(512, 0, 515, regionCells-1, geotest.Wall).AddDeck(200, 100, 320, 160, geotest.Deck)
	e, err := buildEngine(terrain)
	if err != nil {
		t.Fatal(err)
	}
	th := buildHier(t, e, DefaultClusterCells, nil, window(DefaultClusterCells, 0, 0, 3, 1))
	sccOf := func(x, y int, z int16) int32 {
		t.Helper()
		m, err := th.h.Locate(geoCell(x, y, z), nil)
		if err != nil || m.Kind() != InSCC {
			t.Fatalf("cell %d,%d floor %d: %v, kind %v, want in an SCC", x, y, z, err, m.Kind())
		}
		return m.SCC()
	}
	west, east, deck := sccOf(100, 300, geotest.Ground), sccOf(600, 300, geotest.Ground), sccOf(260, 130, geotest.Deck)
	if west == east || west == deck {
		t.Fatalf("SCCs west %d, east %d, deck %d: want three", west, east, deck)
	}
	at := func(x, y int) location.Location {
		w := geoCell(x, y, 0).World()
		return location.Location{X: w.X, Y: w.Y, Z: geotest.Ground}
	}
	for _, tt := range []struct {
		name string
		at   location.Location
		r    float64
		scc  int32
		want bool
	}{
		{"its own ground", at(100, 300), 400, west, true},
		{"beyond the wall, out of reach", at(480, 300), 400, east, false},
		{"beyond the wall, in a longer reach", at(480, 300), 800, east, true},
		{"the deck over the point", at(260, 130), 400, deck, true},
		{"the ground under the deck", at(260, 130), 400, west, true},
		{"no deck within reach", at(100, 300), 400, deck, false},
		{"at the edge of the navigation", at(100, 510), 400, west, true},
		{"off the world", location.Location{X: 1 << 30, Y: 1 << 30}, 400, west, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var wg sync.WaitGroup
			for range 4 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if got := th.h.SCCNear(tt.at, tt.r, tt.scc); got != tt.want {
						t.Errorf("SCCNear = %v, want %v", got, tt.want)
					}
				}()
			}
			wg.Wait()
		})
	}
	before := th.h.Stats()
	if th.h.SCCNear(at(100, 300), 400, east) {
		t.Error("the east ground is near a point far west of the wall")
	}
	if after := th.h.Stats(); after != before {
		t.Errorf("another SCC at a point already asked located cells: %+v, before %+v", after, before)
	}
	// With an LRU that keeps nothing, the walk of the cells still computes
	// their cluster once a column at worst, not once a cell.
	bare := NewHierarchy(th.g, e, nil, 0)
	if !bare.SCCNear(at(100, 300), 400, west) {
		t.Error("no ground near, by a hierarchy with no LRU")
	}
	if n := bare.Stats().Computed; n > 60 {
		t.Errorf("computed %d clusters for one point", n)
	}
}
