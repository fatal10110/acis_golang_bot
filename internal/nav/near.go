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
	return slices.Contains(h.nearOf(at, r).sccs, scc)
}

// nearOf is the near table's answer for at and r, gathered on the first ask.
func (h *Hierarchy) nearOf(at location.Location, r float64) nearSCCs {
	k := nearKey{x: at.X, y: at.Y, r: r}
	n, ok := h.near.get(k)
	if !ok {
		n = h.sccsNear(at, r)
		h.near.put(k, n)
	}
	return n
}

// sccsNear gathers nearOf's answer. It pins the last cluster it located in:
// the cells of a column run mostly in one, which the LRU need not hold.
func (h *Hierarchy) sccsNear(at location.Location, r float64) nearSCCs {
	var n nearSCCs
	var buf [block.MaxLayers]block.Cell
	// lists are the in lists taken, by cluster and place in the cluster's
	// SCC lists (cells of one pocket, and pockets of one set, share one);
	// taken the SCCs of n.ins.
	lists := make(map[[2]int32]bool)
	taken := make(map[int32]bool)
	var pins Pins
	h.static.cellsWithin(at, r, func(c Cell, _ float64) {
		for _, l := range h.static.Engine.AppendLayers(buf[:0], c.X, c.Y) {
			c.Z = l.Height
			m, err := h.Locate(c, &pins)
			if err != nil {
				continue
			}
			pins.Current = m
			e := m.res.entries[m.entry]
			if e.kind == InSCC {
				if !slices.Contains(n.sccs, e.scc) {
					n.sccs = append(n.sccs, e.scc)
				}
				continue
			}
			if l := [2]int32{m.res.cluster, e.inOff}; e.inN > 0 && !lists[l] {
				lists[l] = true
				for _, x := range m.res.ins(e) {
					if !taken[x] {
						taken[x] = true
						n.ins = append(n.ins, x)
					}
				}
			}
		}
	})
	return n
}

// nearSCCs are what lies near a point: sccs the abstract SCCs a cell there is
// in, ins those that reach a cell there in no abstract SCC.
type nearSCCs struct {
	sccs, ins []int32
}

// nearKey is a point and radius SCCNear was asked for; its height does not
// matter, every layer of a column counting.
type nearKey struct {
	x, y int
	r    float64
}

// nearTable is the hierarchy's near answers. mu owns near; a kept slice is
// never written again. It is a leaf lock: nothing is computed under it.
type nearTable struct {
	mu   sync.Mutex
	near map[nearKey]nearSCCs
}

func (t *nearTable) get(k nearKey) (nearSCCs, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n, ok := t.near[k]
	return n, ok
}

func (t *nearTable) put(k nearKey, n nearSCCs) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.near == nil {
		t.near = make(map[nearKey]nearSCCs)
	}
	t.near[k] = n
}
