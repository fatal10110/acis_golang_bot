package nav

import (
	"slices"
	"sync"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/model/location"
)

// SCCNear reports whether a cell whose centre lies within r of at
// horizontally, on any layer of its column, is in the abstract SCC scc
// (Member.SCC). False is certain: a search of the cells within r of at
// (NearestWalkableFunc) finds none in that SCC, whatever the planner's
// collision height and whichever doors are closed, since it takes one layer
// of each of these columns, and Locate answers only a cell on a layer of the
// static geodata.
//
// The SCCs near a point are gathered once and kept for the life of the
// process, as LocatePlace's answers are: pass static places only (a spot's
// centre), never where a bot happens to stand. Every hierarchy keeps its own.
func (h *Hierarchy) SCCNear(at location.Location, r float64, scc int32) bool {
	k := nearKey{x: at.X, y: at.Y, r: r}
	sccs, ok := h.near.get(k)
	if !ok {
		sccs = h.sccsNear(at, r)
		h.near.put(k, sccs)
	}
	return slices.Contains(sccs, scc)
}

// sccsNear gathers SCCNear's answer. It pins the last cluster it located in:
// the cells of a column run mostly in one, which the LRU need not hold.
func (h *Hierarchy) sccsNear(at location.Location, r float64) []int32 {
	var sccs []int32
	var buf [block.MaxLayers]block.Cell
	var pins Pins
	h.static.cellsWithin(at, r, func(c Cell, _ float64) {
		for _, l := range h.static.Engine.AppendLayers(buf[:0], c.X, c.Y) {
			c.Z = l.Height
			m, err := h.Locate(c, &pins)
			if err != nil {
				continue
			}
			pins.Current = m
			if m.Kind() == InSCC && !slices.Contains(sccs, m.SCC()) {
				sccs = append(sccs, m.SCC())
			}
		}
	})
	return sccs
}

// nearKey is a point and radius SCCNear was asked for; its height does not
// matter, every layer of a column counting.
type nearKey struct {
	x, y int
	r    float64
}

// nearTable is the hierarchy's SCCNear answers. mu owns sccs; a kept slice is
// never written again. It is a leaf lock: nothing is computed under it.
type nearTable struct {
	mu   sync.Mutex
	sccs map[nearKey][]int32
}

func (t *nearTable) get(k nearKey) ([]int32, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	sccs, ok := t.sccs[k]
	return sccs, ok
}

func (t *nearTable) put(k nearKey, sccs []int32) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.sccs == nil {
		t.sccs = make(map[nearKey][]int32)
	}
	t.sccs[k] = sccs
}
