package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// A party's fallback under its levels (#1373, docs/parties/spots.md "Lower spot"):
// with nothing of its levels to take, neither in reach nor by a trip, a leader of
// bot members takes a spot far under them rather than break its party up.

// partyLowerGap is how many levels under the leader the highest monster of such a
// spot is at least. A nearer one is never a fallback: stays 4 to 17 levels under
// died too often (#1373).
const partyLowerGap = 18

// partyLowerFits reports whether sp fits the leader's party at now as that
// fallback: partyLowerGap levels or more under the leader, safe by level for its
// lowest member (FitsBand's bounds against it), no pack a death taught the bot, a
// pack the leader and that member last against, asked of a band of any width,
// and nothing its deaths bar.
func (s *Spots) partyLowerFits(sp *datapack.Spot, now time.Time) bool {
	self, p := &s.w.Self, &s.p.Spots
	level := int(self.Level)
	lo, _, ok := s.botLevels()
	return ok && sp.MaxLevel <= level-partyLowerGap && sp.MaxLevel <= lo+p.Below && sp.AggroLevel <= lo+p.AggroAboveOf(lo) &&
		s.spotOpen(sp, now) && !s.visit.pack.covers(sp, level, self.RunSpeed, now) && s.packLasts(sp, lo, true, now) && !s.deathBars(sp, now)
}

// pickPartyLower is a pick's last claim, a party leader's alone: with nothing of
// its party's levels taken by the runs before it, their yields included, and no
// trip, it picks again for a lower spot (claimPartyLower) with the route question
// asked as of any claim. The yields come first, so a spot of the party's levels
// that only a yield gives is never passed over for a lower one. A pick for a
// demand party's hunt spot alone (no toBand) reads no spot of the band, so it
// takes no lower one either.
func (s *Spots) pickPartyLower(now time.Time) {
	v := &s.visit
	if v.farming() || !v.toBand || !s.leadsBotMembers() || s.hooks.TripActive != nil && s.hooks.TripActive() {
		return
	}
	v.fleet.off, v.lowPass = false, true
	defer func() { v.lowPass = false }()
	s.pickRouted(now)
}

// keepPartyLower reports whether the leader keeps the spot it holds as its lower
// fallback: one that still fits as such (partyLowerFits), whatever band or level
// it misfits, so the party does not leave it and pick it again each spotRetry. Past
// its cap it moves to another with room, if there is one.
func (s *Spots) keepPartyLower(here walk.NavPoint, now time.Time) bool {
	v := &s.visit
	if !v.held || !s.partyLowerFits(s.spotAt(v.idx), now) {
		return false
	}
	if s.registry().OverCap(v.idx) {
		s.claimPartyLower(here, now, false)
	}
	return true
}

// claimPartyLower claims, for the leader's whole party, the best spot that fits
// as its lower fallback (partyLowerFits): the order is a wide band's, by the
// party's exp an hour whatever the band (claimOrderBy), within MaxTravel before
// beyond it, and past the cap when over and SpotPolicy.Overflow. A spot it holds
// is left only for the one claimed.
func (s *Spots) claimPartyLower(here walk.NavPoint, now time.Time, over bool) {
	r, v := s.registry(), &s.visit
	cands := s.candsNear(here, now, s.partyLowerFits)
	if len(cands) == 0 {
		return
	}
	order, n := s.claimOrderBy(cands, nil, true, now)
	w := s.spotWeight()
	i, ok := r.ClaimN(order[:n], w)
	if !ok {
		i, ok = r.ClaimN(order[n:], w)
	}
	if !ok && over && s.p.Spots.Overflow {
		i, ok = r.ClaimOverN(order, w)
	}
	if !ok || !s.routeKeeps(i, w, "party-lower", false) {
		return
	}
	s.endOnward()
	s.leaveSpot()
	v.idx, v.held, v.lower, v.at, v.weight, v.tiered = i, true, true, candAt(cands, i), w, false
	sp, level := s.spotAt(i), int(s.w.Self.Level)
	lo, hi, _ := s.botLevels()
	s.logger().Info("party leader: nothing of its levels to take, a lower spot taken",
		"spot", sp.Maker, "level", level, "lo", lo, "hi", hi, "spot_level", sp.MaxLevel, "gap", level-sp.MaxLevel, "places", w)
}
