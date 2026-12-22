package nav

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// TestRouteReseatSearchesTheBox pins #1051: once the goal seats, the start
// that was not seated is checked again on the node the abstract search now
// takes, and a checked end's first and last legs search the cluster's box,
// not the world. The goal cluster (columns 96-127) is cut by a wall passed
// only north of row 40, and its goal stands in a roofed room open to the
// west; the start cluster (columns 128-159) is cut by a wall at row 72.
// Before the fix the route spent 11,193 cells of the budget (the case alone
// 3,356); with both ends seated it spends 2,839.
func TestRouteReseatSearchesTheBox(t *testing.T) {
	tr := (&geotest.Terrain{}).
		Raise(112, 40, 113, 200, geotest.Wall).
		Raise(99, 74, 111, 75, geotest.Wall).Raise(99, 86, 111, 87, geotest.Wall).
		Raise(126, 72, 165, 73, geotest.Wall).
		AddDeck(99, 76, 111, 85, 300)
	e, err := buildEngine(tr)
	if err != nil {
		t.Fatal(err)
	}
	h := buildHier(t, e, 32, nil, window(32, 1, 1, 5, 4)).h
	start := geotest.Point{CellX: 150, CellY: 85, Z: geotest.Ground}
	goal := geotest.Point{CellX: 109, CellY: 80, Z: geotest.Ground}
	p := &Planner{Engine: e, Lmax: testLmax, CollisionHeight: 23, Budget: 1 << 20}
	cp := p.withCovered(h.graph.covered)
	p = &cp
	s := getScratch()
	defer putScratch(s)
	c1, _ := p.Locate(loc(start))
	c2, _ := p.Locate(loc(goal))
	ma, err := h.Locate(c1, nil)
	if err != nil {
		t.Fatal(err)
	}
	mb, err := h.Locate(c2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !h.SameSCC(ma, mb) {
		t.Fatal("the scene's ends are not in one component")
	}
	from, to := loc(start), loc(goal)
	from.Z, to.Z = int(c1.Z), int(c2.Z)
	q := routeQuery{a: ma, b: mb, start: c1, goal: c2, from: from, to: to, span: sameSpan(ma)}
	const budget = 1 << 20
	b := routeBudget{cells: budget, nodes: abstractBudget}
	route, err := h.search(s, p, &q, nil, &b)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(route) == 0 {
		t.Fatal("no route")
	}
	if q.seat.starts == nil || q.seat.goals == nil {
		t.Errorf("seated starts %v goals %v, want both ends seated", q.seat.starts, q.seat.goals)
	}
	// main spends 11,193 cells here; the cluster boxes bound it at 2,839.
	if used, limit := budget-b.cells, 5000; used > limit {
		t.Errorf("route spent %d cells, want at most %d", used, limit)
	}
	s.path = s.path[:0]
}
