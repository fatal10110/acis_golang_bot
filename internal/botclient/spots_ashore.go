package botclient

import (
	"github.com/fatal10110/acis_golang_bot/internal/geo/block"
	"github.com/fatal10110/acis_golang_bot/internal/geo/engine"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// ashore is where the bot standing at here picks its spot from: here, unless
// it stands in water. The hierarchy keeps out of water and calls that ground
// isolated, so no spot lies in its SCC: a bot in water claimed none, sent no
// move and stayed in the water for good (#809). In water it is the dry
// landing, in an abstract SCC, that the swimming cell planner reaches first
// (Planner.RouteToNearest) within one breath's swim of here (walker
// plan.Swim); the walk to the spot swims out from where the bot stands
// (walker.swimRoute). False when no landing is in reach.
func (b *Brain) ashore(here navPoint) (navPoint, bool) {
	if here.m.Kind() != nav.Isolated {
		return here, true
	}
	w := b.walker()
	from := toLoc(here.at)
	if !w.nav.Water.Contains(from.X, from.Y, from.Z) {
		return here, true
	}
	if w.plan.Swim <= 0 {
		return navPoint{}, false
	}
	h, reach := w.nav.Hier, int(w.plan.Swim)/block.CellSize
	cx, cy := engine.GeoX(from.X), engine.GeoY(from.Y)
	plan, side := w.plan, 2*reach+1
	plan.Budget = min(plan.Budget, side*side*block.MaxLayers)
	route, err := plan.RouteToNearest(from, func(c nav.Cell) bool {
		if abs(c.X-cx) > reach || abs(c.Y-cy) > reach {
			return false
		}
		m, err := h.Locate(c, nil)
		return err == nil && m.Kind() == nav.InSCC
	})
	if err != nil || len(route) < 2 {
		return navPoint{}, false
	}
	return b.locate(fromLoc(route[len(route)-1]))
}
