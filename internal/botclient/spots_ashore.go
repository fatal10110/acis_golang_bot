package botclient

import (
	"math"

	"github.com/fatal10110/acis_golang_bot/internal/geo/location"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// ashore is where the bot standing at here picks its spot from: here, unless
// it stands in water. The hierarchy keeps out of water and calls that ground
// isolated, so no spot lies in its SCC: a bot in water claimed none, sent no
// move and stayed in the water for good (#809). In water it is the landing
// the bot swims out to (Brain.swimOut) in an SCC that holds a spot within
// its travel (spotsFrom): the nearest landing may be a beach cut off from
// the island, where nothing is to be claimed. The walk to the spot swims out
// from where the bot stands (Brain.planRoute). False when no landing is in
// reach.
func (b *Brain) ashore(here navPoint) (navPoint, bool) {
	if here.m.Kind() != nav.Isolated {
		return here, true
	}
	w := b.walker()
	from := toLoc(here.at)
	if !w.nav.Water.Contains(from.X, from.Y, from.Z) {
		return here, true
	}
	// Per landing, not per SCC: an SCC as large as the island holds spots
	// out of travel from some of its shores and in travel from others.
	route, ok := b.swimOut(from, b.spotsFrom)
	if !ok {
		return navPoint{}, false
	}
	return b.locate(fromLoc(route[len(route)-1]))
}

// spotsFrom reports whether any spot within the bot's travel of here (the
// straight line candsWhere bounds) lies in here's SCC (spotPoint), whether
// it fits the bot or not: the claim's fallbacks take spots that do not. The
// distance comes first, so only spots near here cost a spotPoint, and that
// is cached per spot and SCC.
func (b *Brain) spotsFrom(here navPoint) bool {
	r, p := b.cfg.Spots, &b.persona.Spots
	far := max(float64(p.MaxTravel), float64(p.Wander))
	for i := range r.spots {
		sp := &r.spots[i]
		if math.Sqrt(float64(horizontal2(here.at, Point{X: sp.Center.X, Y: sp.Center.Y}))) > far {
			continue
		}
		if _, ok := b.spotPoint(i, here); ok {
			return true
		}
	}
	return false
}

// swimOut is the swimming cell planner's route from from, in water, to the
// dry landing in an abstract SCC that land takes and that it reaches first
// (Planner.RouteToNearest, wet steps weighed at their swim cost), however
// far it swims: a bot left in water drowns once its breath runs out, so a
// landing past one breath's swim (walker plan.Swim) is still its way out,
// and a drowning ends in the death and restart flow (#809). The search
// spends at most the walk's budget. A swim past one breath is logged once
// per standing point (walker.swamFrom), at INFO. False without a swim speed
// or with no landing within the budget. The caller ran walker().
func (b *Brain) swimOut(from location.Location, land func(navPoint) bool) ([]location.Location, bool) {
	w := &b.walk
	if w.plan.Swim <= 0 {
		return nil, false
	}
	h, far := w.nav.Hier, w.plan
	far.Swim = math.Inf(1)
	route, err := far.RouteToNearest(from, func(c nav.Cell) bool {
		m, err := h.Locate(c, nil)
		return err == nil && m.Kind() == nav.InSCC && land(navPoint{at: fromLoc(c.World()), m: m})
	})
	if err != nil || len(route) < 2 {
		return nil, false
	}
	if swim := w.plan.LongestSwim(route); swim > w.plan.Swim && w.swamFrom != from {
		w.swamFrom = from
		b.log.Info("swimming ashore past one breath", "from", logPoint(fromLoc(from)),
			"landing", logPoint(fromLoc(route[len(route)-1])), "swim", int(swim), "breath", int(w.plan.Swim))
	}
	return route, true
}
