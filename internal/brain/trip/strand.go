package trip

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Stranding (#915): a broke low-level bot left in a town with no spot of its
// level within walking reach farms nothing there (#905). The trips that can
// leave it there (the gear goal's town, a leader's gatekeeper trip followed as
// a join member, the supply trip's any-town fallback) keep its way back.

// strandCache memoizes, at one level of the bot, FarmsNear and WayBack by the
// point asked: the gear goal asks them of every seller town on each supply
// check (every few seconds), and each answer scans the spot registry, WayBack
// a fare search per town besides. Every caller asks of a travel map point (a
// town, a gatekeeper destination's landing) or a spot's (a party fare's goal),
// so the maps stay bounded by the travel map and the spot registry. The
// persona and the travel map do not change in a session; a level change
// empties both maps. The brain's goroutine owns it.
type strandCache struct {
	level int32
	farms map[Point]bool
	// back is WayBack's adena per point, -1 for no way back.
	back map[Point]int64
}

// forLevel is the cache for the bot's level now, emptied when the level
// changed since it was filled.
func (t *Trip) forLevel() *strandCache {
	c := &t.strand
	if level := t.d.World.Self.Level; c.farms == nil || c.level != level {
		*c = strandCache{level: level, farms: map[Point]bool{}, back: map[Point]int64{}}
	}
	return c
}

// FarmsNear reports whether a spot of the bot's level (SpotPolicy.Fits) lies
// within max(MaxTravel, Wander) of at in straight line: a bot standing there
// finds one to walk to. Without a spot registry every place farms, and so it
// does for a trip that is off. The answer is memoized at the bot's level.
func (t *Trip) FarmsNear(at Point) bool {
	if !t.on() || t.d.Cfg.Spots == nil {
		return true
	}
	c := t.forLevel()
	ok, seen := c.farms[at]
	if !seen {
		ok = t.spotNear(at)
		c.farms[at] = ok
	}
	return ok
}

// spotNear is FarmsNear unmemoized.
func (t *Trip) spotNear(at Point) bool {
	r, p, level := t.d.Cfg.Spots, &t.d.Persona.Spots, int(t.d.World.Self.Level)
	far := int64(max(p.MaxTravel, p.Wander))
	for i := range r.Len() {
		sp := &r.Spots()[i]
		if p.Fits(sp, level) && horizontal2(at, Point{X: sp.Center.X, Y: sp.Center.Y}) <= far*far {
			return true
		}
	}
	return false
}

// WayBack is the adena a bot landing at at keeps for its way back to a spot of
// its level: 0 where it farms (FarmsNear), else the least fare from the town
// nearest at (the one its walk home reaches) to a town that farms (TownFare,
// within Travel.MaxPrice). It reports false for no such town in the
// gatekeepers' reach: a bot left there is stranded at any price. The answer is
// memoized at the bot's level. A trip that is off keeps nothing.
func (t *Trip) WayBack(at Point) (int64, bool) {
	if !t.on() {
		return 0, true
	}
	if t.FarmsNear(at) {
		return 0, true
	}
	c := t.forLevel()
	fare, seen := c.back[at]
	if !seen {
		fare = t.fareBack(at)
		c.back[at] = fare
	}
	return max(fare, 0), fare >= 0
}

// fareBack is WayBack's fare unmemoized for a place that does not farm, -1 for
// no way back.
func (t *Trip) fareBack(at Point) int64 {
	town := t.nearestTown(at)
	if town == nil {
		return -1
	}
	best := int64(-1)
	for _, tn := range t.towns() {
		if !t.FarmsNear(tn) {
			continue
		}
		if f, ok := t.TownFare(*town, tn); ok && (best < 0 || f < best) {
			best = f
		}
	}
	return best
}

// nearestTown is the town of the travel map nearest to at (status's), nil
// without one.
func (t *Trip) nearestTown(at Point) *Point { return t.d.Status.NearestTown(at) }

// towns are the travel map's towns, filled on first use, none without a travel
// map.
func (t *Trip) towns() []Point {
	if t.fares.towns == nil && t.d.Cfg.Travel != nil {
		t.fares.towns = t.d.Cfg.Travel.Towns()
	}
	return t.fares.towns
}

// fareTable is the fares between the travel map's towns, computed once per bot
// with its towns.
type fareTable struct {
	towns []Point
	// cheapest are the cheapest single teleports between the towns, by town
	// index, -1 for none: a gatekeeper of the town to a destination landing in
	// the other.
	cheapest [][]int64
}

// townIndex is the index in the towns of the town within StoreTownRadius of at,
// the nearest, -1 for none.
func (t *Trip) townIndex(at Point) int {
	towns := t.towns()
	best := -1
	for i, tn := range towns {
		if d := botclient.Dist2D(at, tn); d <= botclient.StoreTownRadius && (best < 0 || d < botclient.Dist2D(at, towns[best])) {
			best = i
		}
	}
	return best
}

// TownFare is the least adena the gatekeepers take the bot for from town from
// to town to, teleport after teleport, each landing within StoreTownRadius of a
// town and each gatekeeper standing within it of one: Dijkstra over the travel
// map's towns. It reports false for no such path, or none within
// Travel.MaxPrice, which caps a trip's teleports together (PlanPath). False for
// a trip that is off.
func (t *Trip) TownFare(from, to Point) (int64, bool) {
	if !t.on() || t.d.Cfg.Travel == nil {
		return 0, false
	}
	if t.fares.cheapest == nil {
		t.fares.cheapest = t.singleFares()
	}
	src, dst := t.townIndex(from), t.townIndex(to)
	if src < 0 || dst < 0 {
		return 0, false
	}
	n := len(t.towns())
	fare, done := make([]int64, n), make([]bool, n)
	for i := range fare {
		fare[i] = -1
	}
	fare[src] = 0
	for {
		u := -1
		for i := range n {
			if !done[i] && fare[i] >= 0 && (u < 0 || fare[i] < fare[u]) {
				u = i
			}
		}
		switch {
		case u < 0:
			return 0, false
		case u == dst:
			return fare[u], fare[u] <= int64(t.d.Persona.Travel.MaxPrice)
		}
		done[u] = true
		for v, f := range t.fares.cheapest[u] {
			if f >= 0 && !done[v] && (fare[v] < 0 || fare[u]+f < fare[v]) {
				fare[v] = fare[u] + f
			}
		}
	}
}

// singleFares are the cheapest single teleports between the travel map's
// towns, by town index, -1 for none.
func (t *Trip) singleFares() [][]int64 {
	n := len(t.towns())
	out := make([][]int64, n)
	for i := range out {
		out[i] = make([]int64, n)
		for j := range out[i] {
			out[i][j] = -1
		}
	}
	m := t.d.Cfg.Travel
	for gi := range m.Gatekeepers() {
		g := m.Gate(gi)
		u := t.townIndex(g.At())
		if u < 0 {
			continue
		}
		for _, d := range g.Dests() {
			if v := t.townIndex(d.At()); v >= 0 && v != u && (out[u][v] < 0 || int64(d.Price()) < out[u][v]) {
				out[u][v] = int64(d.Price())
			}
		}
	}
	return out
}
