package botclient

// Stranding (#915): a broke low-level bot left in a town with no spot of its
// level within walking reach farms nothing there (#905). The trips that can
// leave it there (the gear goal's town, a leader's gatekeeper trip followed
// as a join member, the supply trip's any-town fallback) keep its way back.

// strandCache memoizes, at one level of the bot, farmsNear and wayBack by
// the point asked: gearPaid asks them of every seller town on each supply
// check (supplyCause, every few seconds), and each answer scans the spot
// registry, wayBack a fare search per town besides. Every caller asks of a
// travel map point (a town, a gatekeeper destination's landing) or a
// spot's (a party fare's goal, #970), so the maps stay bounded by the
// travel map and the spot registry. The persona and the travel map do
// not change in a session; a level change empties both maps. The brain
// loop owns it.
type strandCache struct {
	level int32
	farms map[Point]bool
	// back is wayBack's adena per point, -1 for no way back.
	back map[Point]int64
}

// strandFor is the brain's strandCache for the bot's level now, emptied
// when the level changed since it was filled.
func (b *Brain) strandFor() *strandCache {
	c := &b.strand
	if level := b.world.Self.Level; c.farms == nil || c.level != level {
		*c = strandCache{level: level, farms: map[Point]bool{}, back: map[Point]int64{}}
	}
	return c
}

// farmsNear reports whether a spot of the bot's level (SpotPolicy.fits)
// lies within max(MaxTravel, Wander) of at in straight line: a bot standing
// there finds one to walk to. Without a spot registry every place farms.
// The answer is memoized at the bot's level (strandCache).
func (b *Brain) farmsNear(at Point) bool {
	if b.cfg.Spots == nil {
		return true
	}
	c := b.strandFor()
	ok, seen := c.farms[at]
	if !seen {
		ok = b.spotNear(at)
		c.farms[at] = ok
	}
	return ok
}

// spotNear is farmsNear unmemoized.
func (b *Brain) spotNear(at Point) bool {
	r := b.cfg.Spots
	p, level := &b.persona.Spots, int(b.world.Self.Level)
	far := int64(max(p.MaxTravel, p.Wander))
	for i := range r.spots {
		sp := &r.spots[i]
		if p.fits(sp, level) && horizontal2(at, Point{X: sp.Center.X, Y: sp.Center.Y}) <= far*far {
			return true
		}
	}
	return false
}

// wayBack is the adena a bot landing at at keeps for its way back to a
// spot of its level: 0 where it farms (farmsNear), else the least fare
// from the town nearest at (the one its walk home reaches) to a town that
// farms (townFare, within Travel.MaxPrice). It reports false for no such
// town in the gatekeepers' reach: a bot left there is stranded at any
// price. The answer is memoized at the bot's level (strandCache).
func (b *Brain) wayBack(at Point) (int64, bool) {
	if b.farmsNear(at) {
		return 0, true
	}
	c := b.strandFor()
	fare, seen := c.back[at]
	if !seen {
		fare = b.fareBack(at)
		c.back[at] = fare
	}
	return max(fare, 0), fare >= 0
}

// fareBack is wayBack's fare unmemoized for a place that does not farm,
// -1 for no way back.
func (b *Brain) fareBack(at Point) int64 {
	town := b.nearestTown(at)
	if town == nil {
		return -1
	}
	best := int64(-1)
	for _, t := range b.towns {
		if !b.farmsNear(t) {
			continue
		}
		if f, ok := b.townFare(*town, t); ok && (best < 0 || f < best) {
			best = f
		}
	}
	return best
}
