package walk

import (
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// swimOutBudget is the cells a swim-out search expands: five walks' worth
// (botclient spots_ashore.go swimOutBudget).
const swimOutBudget = 5 * walkBudget

// SwimFor names what a SwimOut search looked for, as its land predicate
// depends on it: the pick's landing in an SCC that holds a spot within
// travel (the zero value, ashore), or the landing of a walk to dest
// (Walker.swimFor, landsFor), or the landing of the way off ground with no
// way (off, Walker.wayOff), which searches the shores only. A search's failure
// holds only for the one it ran for.
type SwimFor struct {
	walk  bool
	dest  botclient.Point
	drops bool
	off   bool
}

// NavPoint is a point on walkable ground and its place in the hierarchy.
type NavPoint struct {
	At botclient.Point
	M  nav.Member
}

// Locate is p on the layer nearest its Z with its place in the hierarchy;
// false without navigation or off the nav cache. The walker's pins answer for
// the ground it stands on and walks to.
func (w *Walker) Locate(p botclient.Point) (NavPoint, bool) {
	if w.nav == nil {
		return NavPoint{}, false
	}
	c, ok := w.plan.Locate(toLoc(p))
	if !ok {
		return NavPoint{}, false
	}
	m, err := w.nav.Hier.Locate(c, &w.pins)
	if err != nil {
		return NavPoint{}, false
	}
	p.Z = int32(c.Z)
	return NavPoint{At: p, M: m}, true
}

// LocatePlace is Locate for a static place, the same for every bot (a
// gatekeeper, a teleport's landing): the hierarchy's place table answers it
// after the first time, however long ago the LRU dropped its cluster
// (nav.Hierarchy.LocatePlace). Never where a bot stands: the table keeps every
// cell it is asked.
func (w *Walker) LocatePlace(p botclient.Point) (NavPoint, bool) {
	if w.nav == nil {
		return NavPoint{}, false
	}
	c, ok := w.plan.Locate(toLoc(p))
	if !ok {
		return NavPoint{}, false
	}
	m, err := w.nav.Hier.LocatePlace(c)
	if err != nil {
		return NavPoint{}, false
	}
	p.Z = int32(c.Z)
	return NavPoint{At: p, M: m}, true
}

// SwimOut is the swimming cell planner's route from from, in water, to the
// dry landing in an abstract SCC that land takes and that it reaches first
// (Planner.RouteToNearest, wet steps weighed at their swim cost), however far
// it swims: a bot left in water drowns once its breath runs out, so a landing
// past one breath's swim (breath) is still its way out, and a drowning ends in
// the death and restart flow (#809). The search spends at most
// swimOutBudget cells. A swim past one breath is logged once per standing
// point (swamFrom), at INFO. False without a swim speed or with no landing
// within the budget.
//
// A search runs under the swim-out gate, so from the standing point of the last
// one run with no avoided columns none runs again (out): its route is taken
// again when land takes its landing, as the walk to the spot the pick swam
// out to does (ashore, then planRoute), and its failure stands only for what
// it looked for (want): a pick, or a walk to the same destination, from a
// point no landing was found from leaves the water another way (LeaveWater,
// the walker's /unstuck), while a search for another land runs. The caller
// ran size.
func (w *Walker) SwimOut(from location.Location, want SwimFor, land func(NavPoint) bool) ([]location.Location, bool) {
	if w.breath <= 0 {
		return nil, false
	}
	fresh := w.plan.Avoid.Len() == 0
	o := &w.out
	if want.off {
		o = &w.off
	}
	if fresh && o.ok && o.from == from {
		if o.route == nil && o.want == want {
			return nil, false
		}
		if o.route != nil {
			if l, ok := w.Locate(fromLoc(o.route[len(o.route)-1])); ok && land(l) {
				return slices.Clone(o.route), true
			}
		}
	}
	route, err := w.swimOutSearch(from, want, land)
	if err != nil || len(route) < 2 {
		route = nil
	}
	if fresh {
		o.from, o.want, o.route, o.ok = from, want, slices.Clone(route), true
	}
	if route == nil {
		return nil, false
	}
	if swim := w.plan.LongestSwim(route); swim > w.breath && w.swamFrom != from {
		w.swamFrom = from
		w.log.Info("swimming ashore past one breath", "from", logPoint(fromLoc(from)),
			"landing", logPoint(fromLoc(route[len(route)-1])), "swim", int(swim), "breath", int(w.breath))
	}
	return route, true
}

// swimOutSearch runs SwimOut's search under the process's swim-out gate
// (botclient.SwimOutGate, the one gate of both brains: #1353), released on a
// panic too: a panic that one bot's supervisor recovers must not leave the gate
// locked for every other bot's next search.
func (w *Walker) swimOutSearch(from location.Location, want SwimFor, land func(NavPoint) bool) ([]location.Location, error) {
	h, far := w.nav.Hier, w.plan
	far.Swim, far.Budget = math.Inf(1), swimOutBudget
	w.joinShore(&far, want, from.Z)
	gate := botclient.SwimOutGate()
	asked := w.clock.Now()
	gate.Lock()
	defer gate.Unlock()
	held := w.clock.Now()
	w.gateWait += held.Sub(asked)
	defer func() { w.searched += w.clock.Now().Sub(held) }()
	return far.RouteToNearest(from, func(c nav.Cell) bool {
		m, err := h.Locate(c, nil)
		return err == nil && m.Kind() == nav.InSCC && land(NavPoint{At: fromLoc(c.World()), M: m})
	})
}

// TakeSwimTimes is how long the swim searches since its last call waited for
// the process's swim-out gate and how long they ran under it: a wait and a
// computation of a brain's goroutine that last seconds, for the late-wakeup
// line.
func (w *Walker) TakeSwimTimes() (wait, search time.Duration) {
	wait, search = w.gateWait, w.searched
	w.gateWait, w.searched = 0, 0
	return wait, search
}
