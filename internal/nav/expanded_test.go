package nav

import (
	"errors"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// TestExpandedCounts: every search of a planner and of its copies adds the cells it expanded.
func TestExpandedCounts(t *testing.T) {
	e, doors := doorOnlyScene(t)
	closeDoor(t, e, doors[0])
	n := 0
	p := &Planner{Engine: e, Lmax: testLmax, CollisionHeight: 23, Budget: 2000, Expanded: &n}
	from := geotest.Point{CellX: 1815, CellY: 1823, Z: geotest.Ground}
	past := geotest.Point{CellX: 1830, CellY: 1823, Z: geotest.Ground}
	wall, _ := regionOrigin()
	wall += 1824

	if _, err := p.Route(loc(from), loc(past)); !errors.Is(err, ErrBudget) || n != p.Budget {
		t.Errorf("Route: %v after %d cells, want the budget %d spent", err, n, p.Budget)
	}
	n = 0
	dup := *p
	if _, err := dup.RouteToNearest(loc(from), func(c Cell) bool { return c.X > wall }); !errors.Is(err, ErrBudget) || n != p.Budget {
		t.Errorf("RouteToNearest of a copy: %v after %d cells, want the budget %d spent", err, n, p.Budget)
	}
	n = 0
	start, ok := p.Locate(loc(from))
	if !ok {
		t.Fatal("no start cell")
	}
	s := getScratch()
	defer putScratch(s)
	if got := p.reachers(s, start, cellBox{start.X - 3, start.Y - 3, start.X + 4, start.Y + 4}); got == 0 || n != got {
		t.Errorf("reachers walked %d cells and counted %d", got, n)
	}
}
