package walk

import "github.com/fatal10110/acis_golang/shared/model/location"

// A claim asks for the route to a spot and, kept, walks it in the same decision: the walker
// keeps the last answer of Hierarchy.Route and gives it back to the next ask while every
// input of the search is the same, so that route is searched once (#1613).

// routeKey is what one Hierarchy.Route with the walker's planner answers from: the ends, on
// their floors, the door table's change count and the planner's settings. The planner's
// engine, budget and water are New's and never change, Route swims none, and a search with
// avoided columns or an area is not kept.
type routeKey struct {
	from, to                 location.Location
	doors                    uint64
	lmax, height, maxSegment float64
}

// lastRoute is the answer HierRoute kept, ok false for none.
type lastRoute struct {
	ok    bool
	key   routeKey
	route []location.Location
	err   error
}

// HierRoute is Hierarchy.Route from from to to with the walker's planner, as it is sized now,
// and the doors as they stand. The caller does not change the route. The walker must have a
// hierarchy (Nav().Hier).
func (w *Walker) HierRoute(from, to location.Location) ([]location.Location, error) {
	k, keep := w.routeKey(from, to)
	if keep && w.last.ok && w.last.key == k {
		return w.last.route, w.last.err
	}
	w.searches++
	route, err := w.nav.Hier.Route(&w.plan, from, to, w.nav.Closed())
	if keep {
		w.last = lastRoute{ok: true, key: k, route: route, err: err}
	}
	return route, err
}

// Searches is how many hierarchy routes HierRoute searched: one given back counts none.
func (w *Walker) Searches() int { return w.searches }

// Budget is the cells one search of a walk expands at most. A plan may hold several.
const Budget = walkBudget

// Cells is how many cells the searches of the walker's planner have expanded since it was
// built (nav.Planner.Expanded): a caller that takes it before and after knows what its plans
// cost without a clock.
func (w *Walker) Cells() int { return w.cells }

// routeKey is the key of a search from from to to as the planner stands, false for one whose
// answer is not kept: with avoided columns or an area, which the key cannot hold, or an end
// off the geodata. The door count is read before the search reads the door state, so a door
// toggled while it runs leaves its answer unused.
func (w *Walker) routeKey(from, to location.Location) (routeKey, bool) {
	if w.plan.Avoid.Len() > 0 || w.plan.Avoid.Area != nil {
		return routeKey{}, false
	}
	a, okA := w.plan.Locate(from)
	b, okB := w.plan.Locate(to)
	if !okA || !okB {
		return routeKey{}, false
	}
	from.Z, to.Z = int(a.Z), int(b.Z)
	return routeKey{
		from: from, to: to, doors: w.nav.DoorChanges(), lmax: w.plan.Lmax,
		height: w.plan.CollisionHeight, maxSegment: w.plan.MaxSegment,
	}, true
}
