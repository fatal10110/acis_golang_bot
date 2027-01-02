package nav

import (
	"math"
	"slices"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang/shared/model/location"
)

// Reach is the abstract SCCs one asker's ground reaches, gathered once by one
// walk of the condensation (Hierarchy.ReachFrom), so asking about many cells
// costs no walk of its own: a "no" of Reachable walks the whole closure, and
// a search of the cells near a spot asks it of each of them (#1717). It holds
// for the asker's patch (its SCC, or for ground in none its cluster and local
// SCC), whatever the doors, and one bit per abstract SCC. It is not safe for
// concurrent use: its caller owns it.
type Reach struct {
	h *Hierarchy
	// kind and scc are the asker's; cluster and entry its patch, and x0, y0
	// and size its cluster's rectangle in cells, for ground in no abstract SCC.
	kind         Kind
	scc          int32
	cluster      int32
	entry        int32
	x0, y0, size int
	seen         []uint64
}

// ReachFrom returns what a's ground reaches: r itself when it was gathered on
// h from a's patch, else a new gather, which reuses r's memory (r may be
// nil).
func (h *Hierarchy) ReachFrom(a Member, r *Reach) *Reach {
	e := a.res.entries[a.entry]
	if r != nil && r.h == h && r.holds(a, e) {
		return r
	}
	if r == nil {
		r = new(Reach)
	}
	r.h, r.kind, r.scc, r.cluster, r.entry = h, e.kind, e.scc, a.res.cluster, a.entry
	r.x0, r.y0, r.size = a.res.x0, a.res.y0, a.res.size
	words := (h.graph.counts.sccs + 63) / 64
	r.seen = slices.Grow(r.seen[:0], words)[:words]
	clear(r.seen)
	from := []int32{e.scc}
	if e.kind != InSCC {
		from = a.res.outs(e)
	}
	if len(from) == 0 {
		return r
	}
	s := getScratch()
	defer putScratch(s)
	queue := s.sccQueue[:0]
	for _, x := range from {
		if !r.has(x) {
			r.add(x)
			queue = append(queue, x)
		}
	}
	popped := 0
	for len(queue) > 0 {
		x := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		popped++
		lo, hi := h.graph.condRange(x)
		for i := lo; i < hi; i++ {
			if t := h.graph.condTarget(i); !r.has(t) {
				r.add(t)
				queue = append(queue, t)
			}
		}
	}
	s.sccQueue = queue
	h.countSearch(popped)
	return r
}

// holds reports whether r was gathered from a's patch.
func (r *Reach) holds(a Member, e entry) bool {
	if e.kind == InSCC {
		return r.kind == InSCC && r.scc == e.scc
	}
	return r.kind != InSCC && r.cluster == a.res.cluster && r.entry == a.entry
}

func (r *Reach) has(scc int32) bool { return r.seen[scc>>6]&(1<<(scc&63)) != 0 }

func (r *Reach) add(scc int32) { r.seen[scc>>6] |= 1 << (scc & 63) }

// Has is Reachable(a, b) for the asker a r was gathered from.
func (r *Reach) Has(b Member) bool {
	e := b.res.entries[b.entry]
	if e.kind == InSCC {
		return r.has(e.scc)
	}
	if r.kind != InSCC && r.cluster == b.res.cluster && r.entry == b.entry {
		return true
	}
	return slices.ContainsFunc(b.res.ins(e), r.has)
}

// Near reports whether a cell whose centre lies within radius of at
// horizontally, on any layer of its column, may be one Has takes. False is
// certain, as SCCNear's is: no such cell is in a reached SCC, none in no
// abstract SCC is reached through an SCC that reaches it, and the asker's own
// patch, which only its own cluster holds, is too far.
//
// The SCCs near a point are gathered once and kept for the life of the
// process (SCCNear): pass static places only.
func (r *Reach) Near(at location.Location, radius float64) bool {
	n := r.h.nearOf(at, radius)
	return slices.ContainsFunc(n.sccs, r.has) || slices.ContainsFunc(n.ins, r.has) || r.ownCluster(at, radius)
}

// ownCluster reports whether the asker stands in no abstract SCC and its
// cluster has a column within radius of at's.
func (r *Reach) ownCluster(at location.Location, radius float64) bool {
	if r.kind == InSCC || engine.OutOfWorld(at.X, at.Y) {
		return false
	}
	gx, gy := engine.GeoX(at.X), engine.GeoY(at.Y)
	rc := int(math.Ceil(radius/block.CellSize)) + 1
	return gx+rc >= r.x0 && gx-rc < r.x0+r.size && gy+rc >= r.y0 && gy-rc < r.y0+r.size
}
