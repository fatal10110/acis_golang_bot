package botclient

import (
	"math"
	"slices"
	"sync"

	"github.com/fatal10110/acis_golang/shared/model/location"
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
// reach (#971): the pick names that case (spotState.adrift) and the bot
// leaves the water another way (Brain.leaveWater).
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
	route, ok := b.swimOut(from, swimFor{}, b.spotsFrom)
	if !ok {
		return navPoint{}, false
	}
	return b.locate(fromLoc(route[len(route)-1]))
}

// swimOutBudget caps the cells swimOut's search expands, five times
// walkBudget: the open sea off Talking Island has no landing within
// walkBudget cells of hz950's point (#971), and one within 2,000,000. The
// search expands outward with no heuristic, so open sea spends cells
// fast. One search past walkBudget spends about two seconds of one core
// (hz950's point on the owner's box) and allocates about 0.2-0.25 GB of
// scratch (the search's open set and cell index, pprof alloc_space on
// TestOwnerWaterEscape), which the planner does not keep past 32 MB:
// swimOutGate runs one at a time in the process.
const swimOutBudget = 5 * walkBudget

// swimOutGate lets one swimOut search run at a time in the process, so the
// searches of several bots in water at once (a swarm restarted in open
// sea) hold at most one search's scratch, about 0.25 GB, inside the
// swarm's GOMEMLIMIT of 1 GiB (docs/home.md), and one core. A bot waiting
// on it holds its brain for each search ahead of it, about two seconds
// each at most. It is held while the search calls its land predicate, which
// takes the spot-point cache's lock (SpotPoints.mu, through spotsFrom): that
// lock is a leaf and nothing takes swimOutGate under another lock, so the
// order is swimOutGate, then SpotPoints.mu.
//
// It is the one gate of the process, whichever brain a bot runs: the new
// brain's walker takes it through SwimOutGate (#1353).
var swimOutGate sync.Mutex

// SwimOutGate returns the process's swim-out gate (swimOutGate), the one both
// brains' searches run under, so a process that plays bots on both holds at
// most one search's scratch, not one per brain. The caller locks it around a
// search and releases it on every path, a panic too, and takes a leaf lock
// of its own only under it, never the gate under another lock.
func SwimOutGate() *sync.Mutex { return &swimOutGate }

// swimFor names what a swimOut search looked for, as its land predicate
// depends on it: the pick's landing in an SCC that holds a spot within
// travel (the zero value, ashore), or the landing of a walk to dest
// (walker.swimFor, landsFor). A search's failure holds only for the one it
// ran for.
type swimFor struct {
	walk  bool
	dest  Point
	drops bool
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
// landing past one breath's swim (walker.breath) is still its way out,
// and a drowning ends in the death and restart flow (#809). The search
// spends at most the walk's budget. A swim past one breath is logged once
// per standing point (walker.swamFrom), at INFO. False without a swim speed
// or with no landing within swimOutBudget cells.
//
// A search spends up to about two seconds of one core on the owner's box
// (hz950's, #971) and runs under swimOutGate, so from the standing point of
// the last one run with no avoided columns none runs again (walker.out):
// its route is taken again when land takes its landing, as the walk to the
// spot the pick swam out to does (ashore, then planRoute), and its failure
// stands only for what it looked for (want): a pick, or a walk to the same
// destination, from a point no landing was found from leaves the water
// another way (leaveWater, the walker's /unstuck), while a search for
// another land runs. The caller ran walker().
func (b *Brain) swimOut(from location.Location, want swimFor, land func(navPoint) bool) ([]location.Location, bool) {
	w := &b.walk
	if w.breath <= 0 {
		return nil, false
	}
	fresh := w.plan.Avoid.Len() == 0
	if o := &w.out; fresh && o.ok && o.from == from {
		if o.route == nil && o.want == want {
			return nil, false
		}
		if o.route != nil {
			if l, ok := b.locate(fromLoc(o.route[len(o.route)-1])); ok && land(l) {
				return slices.Clone(o.route), true
			}
		}
	}
	route, err := w.swimOutSearch(from, land)
	if err != nil || len(route) < 2 {
		route = nil
	}
	if fresh {
		w.out.from, w.out.want, w.out.route, w.out.ok = from, want, slices.Clone(route), true
	}
	if route == nil {
		return nil, false
	}
	if swim := w.plan.LongestSwim(route); swim > w.breath && w.swamFrom != from {
		w.swamFrom = from
		b.log.Info("swimming ashore past one breath", "from", logPoint(fromLoc(from)),
			"landing", logPoint(fromLoc(route[len(route)-1])), "swim", int(swim), "breath", int(w.breath))
	}
	return route, true
}

// swimOutSearch runs swimOut's search under swimOutGate, released on a
// panic too: Bot.attempt recovers one bot's panic and leaves the others
// playing, and a gate left locked would hold every other bot's next swimOut
// for good.
func (w *walker) swimOutSearch(from location.Location, land func(navPoint) bool) ([]location.Location, error) {
	h, far := w.nav.Hier, w.plan
	far.Swim, far.Budget = math.Inf(1), swimOutBudget
	swimOutGate.Lock()
	defer swimOutGate.Unlock()
	return far.RouteToNearest(from, func(c nav.Cell) bool {
		m, err := h.Locate(c, nil)
		return err == nil && m.Kind() == nav.InSCC && land(navPoint{at: fromLoc(c.World()), m: m})
	})
}
