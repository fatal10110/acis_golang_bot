package botclient

// Stranding (#915): a broke low-level bot left in a town with no spot of its
// level within walking reach farms nothing there (#905). The trips that can
// leave it there (the gear goal's town, a leader's gatekeeper trip followed
// as a join member, the supply trip's any-town fallback) keep its way back.

// farmsNear reports whether a spot of the bot's level (SpotPolicy.fits)
// lies within max(MaxTravel, Wander) of at in straight line: a bot standing
// there finds one to walk to. Without a spot registry every place farms.
func (b *Brain) farmsNear(at Point) bool {
	r := b.cfg.Spots
	if r == nil {
		return true
	}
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
// price.
func (b *Brain) wayBack(at Point) (int64, bool) {
	if b.farmsNear(at) {
		return 0, true
	}
	town := b.nearestTown(at)
	if town == nil {
		return 0, false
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
	return best, best >= 0
}
