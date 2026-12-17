package botclient

import "time"

// The gear goal's town (#880, docs/items.md section 7): the gear plan ranks
// every piece a spawned merchant sells (TravelMap.shopGear), whichever town
// sells it, and a supply trip fetching the goal goes to that town.

// gearTown is the town a supply trip fetches the gear goal (shopGoal) from,
// and whether the adena past the gear tier's floor pays the goal there
// (gearPaid), the goal fitting under the half-speed band on top of the load
// carried (loadFits) as the shop errand's gearWants requires. A piece got
// at an exchange list stands for the gear ingredients merchants sell
// (merchantGoal).
//
// The town is the zero point for the town the trip starts at (tripStart:
// where the bot's Scroll of Escape lands, else the town it walks to) when
// that town sells the goal (townSells), or no town of the travel map does.
// Else it is the town selling the goal its gatekeepers take the bot to for
// the least adena (townFare), and that fare is paid from the adena too,
// with the way back to a spot of its level (wayBack, #915): a town with
// none within Wander keeps the fare from there to one that has, so the
// purchase does not leave a low-level bot broke in a town it cannot farm
// from. A goal no town the gatekeepers reach sells (no fare within
// Travel.MaxPrice, or a bot with karma, which takes no gatekeeper), or
// sold only in towns with no way back, is not paid.
//
// With no gear goal paid, the trip goes to a list's NPC instead: a shadow
// rental due, then a planned exchange ready (multisellTown, #913, #925).
func (b *Brain) gearTown() (town Point, paid bool) {
	if !b.persona.Gear.Buy || b.cfg.Travel == nil {
		return Point{}, false
	}
	if town, paid = b.goalTown(); paid {
		return town, true
	}
	if t, ok := b.multisellTown(); ok {
		return t, true
	}
	return town, false
}

// goalTown is gearTown for the merchant gear goal alone.
func (b *Brain) goalTown() (Point, bool) {
	goal := b.merchantGoal(b.shopGoal())
	if len(goal) == 0 || !b.loadFits(oneEach(goal)...) {
		return Point{}, false
	}
	price := b.spend(goal)
	if price <= 0 {
		return Point{}, false
	}
	left := int64(b.carried(adenaID)) - b.floor(tierGear)
	town, fare, sold := b.tripTown(b.goalSellers(goal))
	switch {
	case !sold:
		return Point{}, left >= price
	case fare < 0:
		return Point{}, false
	}
	return town, left-fare >= price
}

// tripTown is the town a supply trip fetches what sellers sell from
// (goalSellers' shape: every piece's spawn points) and the gatekeepers'
// fare there: the zero point and no fare for the town the trip starts at
// (tripStart: where the bot's Scroll of Escape lands, else the town it
// walks to) when it sells everything (townSells), else the town selling it
// its gatekeepers take the bot to for the least adena (townFare), its way
// back to a spot of its level (wayBack, #915) counted in the fare: a
// low-level bot is not left broke in a town it cannot farm from. The fare
// is below 0, the town the zero point, for no such town within
// Travel.MaxPrice, none with a way back, or for a bot with karma, which
// takes no gatekeeper. sold reports whether a town sells it, false too
// with no town at all.
func (b *Brain) tripTown(sellers [][]Point) (town Point, fare int64, sold bool) {
	near := b.tripStart()
	switch {
	case near == nil:
		return Point{}, 0, false
	case b.townSells(*near, sellers):
		return Point{}, 0, true
	}
	fare = -1
	for _, t := range b.towns {
		if !b.townSells(t, sellers) {
			continue
		}
		sold = true
		f, ok := b.townFare(*near, t)
		if !ok {
			continue
		}
		if back, ok := b.wayBack(t); ok && (fare < 0 || f+back < fare) {
			town, fare = t, f+back
		}
	}
	if fare < 0 || b.world.Self.Karma > 0 {
		return Point{}, -1, sold
	}
	return town, fare, sold
}

// paidTowns are the towns of the travel map other than near, the one the
// bot stands nearest (Status.Town), its gatekeepers take it to for a fare
// within Travel.MaxPrice (townFare) its adena pays with its way back from
// there to a spot of its level (wayBack, #915) on top, as tripTown prices a
// trip: none for no town, nor for a bot with karma, which takes no
// gatekeeper. The organizer seats a healer no party of its town takes with a
// party of one of them (#995).
func (b *Brain) paidTowns(near *Point) []Point {
	if near == nil || b.world.Self.Karma > 0 {
		return nil
	}
	adena := b.adena()
	var out []Point
	for _, t := range b.travelTowns() {
		if t == *near {
			continue
		}
		f, ok := b.townFare(*near, t)
		if !ok || f > adena {
			continue
		}
		if back, ok := b.wayBack(t); ok && f+back <= adena {
			out = append(out, t)
		}
	}
	return out
}

// goalSellers are, per piece of goal, the spawn points of the merchants
// whose buylists sell it.
func (b *Brain) goalSellers(goal []int32) [][]Point {
	m := b.cfg.Travel
	out := make([][]Point, len(goal))
	for i, id := range goal {
		for npcID := range m.shops {
			if m.npcSells(npcID, id) {
				out[i] = append(out[i], m.spawns[npcID]...)
			}
		}
	}
	return out
}

// townSells reports whether every piece of a goal has a merchant
// (goalSellers) spawned within Shop.Reach of town: one the shop errand
// visits from there (startShop).
func (b *Brain) townSells(town Point, sellers [][]Point) bool {
	reach := int64(b.persona.Shop.Reach) * int64(b.persona.Shop.Reach)
	for _, spawns := range sellers {
		sold := false
		for _, at := range spawns {
			if dist2(town, at) <= reach {
				sold = true
				break
			}
		}
		if !sold {
			return false
		}
	}
	return true
}

// townIndex is the index in b.towns of the town within storeTownRadius of
// at, the nearest, -1 for none.
func (b *Brain) townIndex(at Point) int {
	best := -1
	for i, t := range b.towns {
		if d := Dist2D(at, t); d <= StoreTownRadius && (best < 0 || d < Dist2D(at, b.towns[best])) {
			best = i
		}
	}
	return best
}

// townFare is the least adena the gatekeepers take the bot for from town
// from to town to, teleport after teleport, each landing within
// storeTownRadius of a town and each gatekeeper standing within it of one:
// Dijkstra over the travel map's towns (fares). It reports false for no
// such path, or none within Travel.MaxPrice, which caps a trip's teleports
// together (planPath).
func (b *Brain) townFare(from, to Point) (int64, bool) {
	if b.fares == nil {
		b.fares = b.townFares()
	}
	src, dst := b.townIndex(from), b.townIndex(to)
	if src < 0 || dst < 0 {
		return 0, false
	}
	n := len(b.towns)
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
			return fare[u], fare[u] <= int64(b.persona.Travel.MaxPrice)
		}
		done[u] = true
		for v, f := range b.fares[u] {
			if f >= 0 && !done[v] && (fare[v] < 0 || fare[u]+f < fare[v]) {
				fare[v] = fare[u] + f
			}
		}
	}
}

// townFares are the cheapest single teleports between the travel map's
// towns, by town index (townIndex), -1 for none: a gatekeeper of the town
// to a destination landing in the other. Computed once per bot, with its
// towns.
func (b *Brain) townFares() [][]int64 {
	n := len(b.towns)
	out := make([][]int64, n)
	for i := range out {
		out[i] = make([]int64, n)
		for j := range out[i] {
			out[i][j] = -1
		}
	}
	for _, g := range b.cfg.Travel.gatekeepers {
		u := b.townIndex(g.at)
		if u < 0 {
			continue
		}
		for _, d := range g.dests {
			if v := b.townIndex(d.at); v >= 0 && v != u && (out[u][v] < 0 || int64(d.price) < out[u][v]) {
				out[u][v] = int64(d.price)
			}
		}
	}
	return out
}

// towardGoal plans the supply trip's gatekeeper trip from where the bot
// stands to the goal's town (supplyTrip.goal: the gear goal's, gearTown, or
// the sale scrolls', saleTown) when it stands in none
// of its towns: the cheapest path whose last teleport lands there
// (planPath, within Travel.MaxPrice, the adena carried and Travel.Gap). It
// reports whether it planned one, and makes the goal's town the trip's,
// the trip a gatekeeper's (gateHome).
func (b *Brain) towardGoal(now time.Time) bool {
	v, tr := &b.supplyTrip, &b.trip
	at := b.world.Self.Position(now)
	if v.goal == (Point{}) || Dist2D(at, v.goal) <= StoreTownRadius {
		return false
	}
	here, ok := b.locate(at)
	if !ok {
		return false
	}
	onward := tr.onward
	if !b.planPath(here, now, []Point{v.goal}, StoreTownRadius) {
		tr.onward = onward
		return false
	}
	v.town, v.gate = v.goal, true
	return true
}

// supplyTeleported is supplyTrip.teleported, but for a Scroll of Escape
// landing short of the gear goal's town: the trip goes on from there
// (walkHome, towardGoal) instead of arriving.
func (b *Brain) supplyTeleported(now time.Time, gk bool) bool {
	v := &b.supplyTrip
	if v.active() && !v.gate && !v.escapeAt.IsZero() && v.goal != (Point{}) && Dist2D(b.world.Self.Position(now), v.goal) > StoreTownRadius {
		v.escapeAt, v.walk = time.Time{}, true
		return false
	}
	return v.teleported(now, gk, b.trip.onward)
}
