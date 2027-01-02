package nav

import (
	"math/rand/v2"
	"testing"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// TestReachMatchesReachable holds a gathered Reach to Reachable from every
// kind of ground to every kind, and its Near to the cells within a radius: it
// answers false only where Has takes none of them. One Reach is handed from
// asker to asker, as its owner hands it.
func TestReachMatchesReachable(t *testing.T) {
	for _, tc := range []struct {
		name string
		th   func(testing.TB) (*testHier, *engine.Engine)
	}{
		{"scenes/256", func(tb testing.TB) (*testHier, *engine.Engine) { return hierScenes256(tb), testEngine(tb) }},
		{"random/32", func(tb testing.TB) (*testHier, *engine.Engine) {
			e := randomTerrainEngine(tb)
			return buildHier(tb, e, 32, nil, window(32, 0, 0, 5, 5)), e
		}},
		{"oneway/64", func(tb testing.TB) (*testHier, *engine.Engine) {
			e := onewayEngine(tb)
			return buildHier(tb, e, 64, nil, onewayClusters()), e
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			th, e := tc.th(t)
			// byKind are the cells' members, so that each kind is asked from
			// and about however few its cells are.
			byKind := map[Kind][]Member{}
			for _, c := range bruteForce(e, th.g.Key().ClusterCells, th.cfg.Clusters).cells {
				m, err := th.h.Locate(c, nil)
				if err != nil {
					t.Fatalf("Locate %v: %v", c, err)
				}
				byKind[m.Kind()] = append(byKind[m.Kind()], m)
			}
			rng := rand.New(rand.NewPCG(5, 6))
			pick := func() Member {
				for {
					if ms := byKind[Kind(rng.IntN(3))]; len(ms) > 0 {
						return ms[rng.IntN(len(ms))]
					}
				}
			}
			var r *Reach
			var yes, no, far, nearBy int
			for range 120 {
				a := pick()
				r = th.h.ReachFrom(a, r)
				for range 60 {
					b := pick()
					got, want := r.Has(b), th.h.Reachable(a, b)
					if got != want {
						t.Fatalf("from %v (%v) to %v (%v): Has %v, Reachable %v", a.Cell(), a.Kind(), b.Cell(), b.Kind(), got, want)
					}
					if got {
						yes++
					} else {
						no++
					}
				}
				if !r.Has(a) {
					t.Fatalf("from %v (%v): the asker's own cell is not reached", a.Cell(), a.Kind())
				}
				// Points: the asker's own ground and other cells', within
				// one cell and further.
				for i, b := range []Member{a, pick(), pick(), pick()} {
					at := b.Cell().World()
					radius := []float64{4, 40, 200}[rng.IntN(3)]
					if i < 2 {
						radius = 4
					}
					near := r.Near(at, radius)
					if !near {
						far++
					} else {
						nearBy++
					}
					if c, ok := th.anyWithin(t, r, at, radius); ok && !near {
						t.Fatalf("from %v (%v): no cell near %+v within %v, but %v is reached", a.Cell(), a.Kind(), at, radius, c)
					}
				}
			}
			if yes == 0 || no == 0 || far == 0 || nearBy == 0 {
				t.Errorf("reached %d, not %d; points near %d, far %d: want all", yes, no, nearBy, far)
			}
		})
	}
}

// anyWithin is a cell, on any layer, within radius of at that r has.
func (th *testHier) anyWithin(t *testing.T, r *Reach, at location.Location, radius float64) (Cell, bool) {
	t.Helper()
	var got Cell
	found := false
	var buf [block.MaxLayers]block.Cell
	th.h.static.cellsWithin(at, radius, func(c Cell, _ float64) {
		for _, l := range th.h.static.Engine.AppendLayers(buf[:0], c.X, c.Y) {
			c.Z = l.Height
			if m, err := th.h.Locate(c, nil); err == nil && !found && r.Has(m) {
				got, found = c, true
			}
		}
	})
	return got, found
}

// TestReachGathersOncePerPatch counts the walks of the condensation: one a
// gather, none for asking again from the same patch or about any cell, and
// none from a closed pocket, which reaches no SCC.
func TestReachGathersOncePerPatch(t *testing.T) {
	th := hierScenes256(t)
	locate := func(c Cell) Member {
		t.Helper()
		m, err := th.h.Locate(c, nil)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	// Two cells of the bridge deck, one-way-out ground, the ground below and
	// the pit.
	deck := pointCell(geotest.BridgeWestDeck)
	plateau, other := locate(deck), locate(Cell{X: deck.X + 1, Y: deck.Y, Z: deck.Z})
	ground, pit := locate(pointCell(geotest.PitOutside)), locate(pointCell(geotest.PitInside))
	if plateau.Kind() != OneWayOut || keyOf(other) != keyOf(plateau) || pit.Kind() != Isolated {
		t.Fatalf("deck %v and %v, pit %v", plateau.Kind(), other.Kind(), pit.Kind())
	}
	searches := func() uint64 { return th.h.Stats().Searches }
	before := searches()
	r := th.h.ReachFrom(plateau, nil)
	for range 3 {
		r = th.h.ReachFrom(other, r)
		if !r.Has(ground) || !r.Has(plateau) {
			t.Fatal("the plateau does not reach the ground and itself")
		}
	}
	if got := searches() - before; got != 1 {
		t.Errorf("%d walks for one patch, want 1", got)
	}
	popped := th.h.Stats().Popped
	if popped == 0 {
		t.Error("the walk popped no SCC")
	}
	r = th.h.ReachFrom(pit, r)
	if r.Has(ground) || !r.Has(pit) || searches()-before != 1 || th.h.Stats().Popped != popped {
		t.Errorf("from the pit: ground reached %v, %d walks", r.Has(ground), searches()-before)
	}
	// Back on the deck the reach is gathered again, into the same memory.
	if r = th.h.ReachFrom(plateau, r); !r.Has(ground) || searches()-before != 2 {
		t.Errorf("back on the deck: %d walks, want 2", searches()-before)
	}
}
