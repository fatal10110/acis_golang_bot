package spots

import (
	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// spotSnap is how far from a spot's centre the bot looks for walkable ground
// inside the spot's territory when the centre itself lies on none (a wall, a
// ledge, another SCC).
const spotSnap = 400

// SpotPoint is spot i's centre on walkable ground inside its territory and
// reachable from from: the centre itself, else the walkable cell nearest it
// within spotSnap that is inside the territory and reachable; false when none
// is, and for a brain with no walker or no spot i. From an abstract SCC the
// registry's SpotPoints answers after the first time: the answer depends on
// the spot and that SCC only, so every bot of the process asks the hierarchy
// once per spot and SCC, not at every spot pick and trip plan (#496). It
// reads the walker's pins for the ground it stands on, nothing else of it.
func (s *Spots) SpotPoint(i int, from walk.NavPoint) (walk.NavPoint, bool) {
	if !s.active() || s.walker == nil || s.walker.Nav() == nil || s.Spot(i) == nil {
		return walk.NavPoint{}, false
	}
	return s.spotPoint(i, from)
}

func (s *Spots) spotPoint(i int, from walk.NavPoint) (walk.NavPoint, bool) {
	r, h := s.registry(), s.walker.Nav().Hier
	sp := s.spotAt(i)
	if from.M.Kind() != nav.InSCC {
		return s.snapSpot(sp, from)
	}
	k := botclient.SpotPointKey{Spot: i, SCC: from.M.SCC()}
	if hit, ok := r.Points().Get(h, k); ok {
		return walk.NavPoint{At: hit.Point(), M: hit.Member()}, hit.OK()
	}
	p, ok := s.snapSpot(sp, from)
	if ok {
		// p is in from's SCC: keep it as a place, without its cluster.
		m, err := h.LocatePlace(p.M.Cell())
		if err != nil {
			return p, ok
		}
		p.M = m
	}
	r.Points().Put(h, k, botclient.NewSpotPointHit(p.At, p.M, ok))
	return p, ok
}

// snapSpot is spotPoint's search. For a bot in an abstract SCC that has no
// cell within spotSnap of a centre it cannot walk to, there is nothing to
// search: the hierarchy gathers the SCCs near a spot once (SCCNear), so a
// search of every SCC a swim out asks about does not walk every spot's cells
// again (#1717).
func (s *Spots) snapSpot(sp *datapack.Spot, from walk.NavPoint) (walk.NavPoint, bool) {
	c := Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z}
	if p, ok := s.locatePlace(c); ok && s.walkable(from, p) {
		return p, true
	}
	if from.M.Kind() == nav.InSCC && !s.walker.Nav().Hier.SCCNear(toLoc(c), spotSnap, from.M.SCC()) {
		return walk.NavPoint{}, false
	}
	var got walk.NavPoint
	_, ok := s.walker.Plan().NearestWalkableFunc(toLoc(c), spotSnap, func(cell nav.Cell) bool {
		at := Point{X: int32(engine.WorldX(cell.X)), Y: int32(engine.WorldY(cell.Y)), Z: int32(cell.Z)}
		if sp.Territory != nil && !sp.Territory.Contains(datapack.Point{X: at.X, Y: at.Y}) {
			return false
		}
		p, ok := s.walker.Locate(at)
		if !ok || !s.walkable(from, p) {
			return false
		}
		got = p
		return true
	})
	return got, ok
}

// locatePlace is the walker's Locate for a static place, the same for every
// bot (a spot's centre): the hierarchy's place table answers it after the
// first time (Hierarchy.LocatePlace). Never where a bot stands: the table
// keeps every cell it is asked.
func (s *Spots) locatePlace(p Point) (walk.NavPoint, bool) {
	cell, ok := s.walker.Plan().Locate(toLoc(p))
	if !ok {
		return walk.NavPoint{}, false
	}
	m, err := s.walker.Nav().Hier.LocatePlace(cell)
	if err != nil {
		return walk.NavPoint{}, false
	}
	p.Z = int32(cell.Z)
	return walk.NavPoint{At: p, M: m}, true
}

// walkable reports whether the bot standing at from can walk to to: both in
// one SCC, or to reached by dropping off one-way-out ground.
func (s *Spots) walkable(from, to walk.NavPoint) bool {
	h := s.walker.Nav().Hier
	if from.M.Kind() == nav.OneWayOut {
		return h.Reachable(from.M, to.M)
	}
	return h.SameSCC(from.M, to.M)
}

func toLoc(p Point) location.Location {
	return location.Location{X: int(p.X), Y: int(p.Y), Z: int(p.Z)}
}
