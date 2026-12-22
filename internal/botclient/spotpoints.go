package botclient

import (
	"sync"

	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// SpotPoints keeps spotPoint's answers for bots standing in an abstract SCC
// (#496): the answer depends on the spot and that SCC only, so every bot of
// the process asks the hierarchy once per spot and SCC, not at every spot
// pick and trip plan. It holds a few entries per spot, one for each SCC its
// bots stood in when they asked, each a place (Hierarchy.LocatePlace), never
// a cluster's labels. mu owns hier and kept; hier is the hierarchy of the
// first answer, and a brain on another one (a test's) bypasses the table.
type SpotPoints struct {
	mu   sync.Mutex
	hier *nav.Hierarchy
	kept map[SpotPointKey]SpotPointHit
}

// SpotPointKey is what a kept answer depends on: the spot's index in its
// registry and the SCC the asking bot stood in.
type SpotPointKey struct {
	Spot int
	SCC  int32
}

// SpotPointHit is a kept spotPoint answer: the point and its place in the
// hierarchy (what the brain's navPoint holds), or no point (ok false).
type SpotPointHit struct {
	at Point
	m  nav.Member
	ok bool
}

// NewSpotPointHit is the answer a spotPoint gave: the point at, its place m
// in the hierarchy, and whether there was one.
func NewSpotPointHit(at Point, m nav.Member, ok bool) SpotPointHit {
	return SpotPointHit{at: at, m: m, ok: ok}
}

// Point returns the point of a SpotPointHit.
func (h SpotPointHit) Point() Point { return h.at }

// Member returns the place of a SpotPointHit in the hierarchy.
func (h SpotPointHit) Member() nav.Member { return h.m }

// OK returns whether a SpotPointHit holds a point.
func (h SpotPointHit) OK() bool { return h.ok }

// Get returns the answer kept for k, and whether one is. It reports none
// for a hierarchy other than the one of the first answer.
func (s *SpotPoints) Get(h *nav.Hierarchy, k SpotPointKey) (SpotPointHit, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hier != h {
		return SpotPointHit{}, false
	}
	hit, ok := s.kept[k]
	return hit, ok
}

// Put keeps hit as the answer for k on hierarchy h; the first hierarchy put
// is the one the table serves.
func (s *SpotPoints) Put(h *nav.Hierarchy, k SpotPointKey, hit SpotPointHit) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hier == nil {
		s.hier, s.kept = h, make(map[SpotPointKey]SpotPointHit)
	}
	if s.hier == h {
		s.kept[k] = hit
	}
}

// spotPoint is spot i's centre on walkable ground inside its territory and
// reachable from from: the centre itself, else the walkable cell nearest it
// within spotSnap that is inside the territory and reachable; false when
// none is. From an abstract SCC the registry's SpotPoints answers after the
// first time.
func (b *Brain) spotPoint(i int, from navPoint) (navPoint, bool) {
	r, h := b.cfg.Spots, b.walk.nav.Hier
	sp := &r.spots[i]
	if from.m.Kind() != nav.InSCC {
		return b.snapSpot(sp, from)
	}
	k := SpotPointKey{Spot: i, SCC: from.m.SCC()}
	if hit, ok := r.points.Get(h, k); ok {
		return navPoint{at: hit.at, m: hit.m}, hit.ok
	}
	p, ok := b.snapSpot(sp, from)
	if ok {
		// p is in from's SCC: keep it as a place, without its cluster.
		m, err := h.LocatePlace(p.m.Cell())
		if err != nil {
			return p, ok
		}
		p.m = m
	}
	r.points.Put(h, k, NewSpotPointHit(p.at, p.m, ok))
	return p, ok
}
