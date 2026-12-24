package market

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// SaleTown is the town a supply trip takes the carried items a customer sale may post to (DH6, the
// trip's Hooks.SaleTown), the zero point for the trip's own town: the town the trip starts at (the
// trip's TripStart: where the bot's Scroll of Escape lands, else the town it walks to). It is another
// town of the board only when no buyer of the own town offers more for any of them and a town does,
// over both the gatekeepers' fare there (the trip's TownFare, within Travel.MaxPrice) and what a
// merchant pays for it (MerchantPays): the cheapest such fare, one the adena past the gear floor
// pays. A bot with karma takes no gatekeeper. It is the present brain's saleTown for a bot with no
// recipe project: the board and the travel map are all the sale needs. Off: the zero point.
func (m *Market) SaleTown(now time.Time) botclient.Point { return m.SaleTownWith(now, nil) }

// SaleTownWith is SaleTown for a bot that has another sale to carry, which takes decides: takes
// reports whether the other sale has a buyer in board town at a gatekeeper's fare (the recipe
// project's scroll sale, which the project's entry sets as the trip's hook). A nil takes is no other
// sale. Off: the zero point.
func (m *Market) SaleTownWith(now time.Time, takes func(town int, fare int64) bool) botclient.Point {
	if !m.on() {
		return botclient.Point{}
	}
	r := m.registry()
	if r == nil || m.travel() == nil || m.d.World.Self.Karma > 0 {
		return botclient.Point{}
	}
	var items []int32
	if m.itemSaleOn() {
		items = m.saleItems()
	}
	near := m.d.Trip.TripStart()
	if takes == nil && len(items) == 0 || near == nil {
		return botclient.Point{}
	}
	home, inBoard := r.Town(*near)
	buys := func(town int, fare int64) bool {
		return takes != nil && takes(town, fare) || slices.ContainsFunc(items, func(t int32) bool {
			buyers, price := m.itemBuyers(t, town, now)
			return len(buyers) > 0 && price > max(fare, m.merchantPays(t))
		})
	}
	if inBoard && buys(home, -1) {
		return botclient.Point{}
	}
	left := int64(m.carried(adenaID)) - m.floor(needs.TierGear)
	town, best := botclient.Point{}, int64(-1)
	for i := range r.Towns() {
		if inBoard && i == home {
			continue
		}
		at := r.TownPoint(i)
		fare, ok := m.d.Trip.TownFare(*near, at)
		if ok && fare <= left && (best < 0 || fare < best) && buys(i, fare) {
			town, best = at, fare
		}
	}
	return town
}
