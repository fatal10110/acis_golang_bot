package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// TestMarketEntry holds the entry to its form: the feature Market at the place market with the
// tags market and demand; on, the row, the errand (counted, a town one), the handlers, the sent
// hooks and the three calls are supplied and the hooks of the packages below that wait for the
// market are set (the status's Demand, the spots' seven, the supply trip's three, the trip's
// BuyTown, the trade's seven, the warehouse's SaleScroll); off, none of it.
func TestMarketEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "market" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureMarket || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"market", "demand"}) {
		t.Fatalf("the table holds %+v for market, want the Market feature with a wire and the tags market and demand", entry)
	}
	places := []string{"spots", "status", "trip", "supplytrip", "trade", "warehouse", "market"}
	features := []botclient.Feature{botclient.FeatureSpots, botclient.FeatureGatekeeperTrip, botclient.FeatureSupplyTrip, botclient.FeatureTrade, botclient.FeatureWarehouse}
	on := entryRig(t, places, append(slices.Clone(features), botclient.FeatureMarket)...)
	if peek[*market.Market](on.b, "market") == nil {
		t.Fatal("the persona names market and the brain holds none")
	}
	if row, ok := on.b.rules.play["market"]; !ok || row.stop == nil {
		t.Error("no row market is supplied, or it has no stop (the board is left when Run ends)")
	}
	if h := peek[*warehouse.Warehouse](on.b, "warehouse").Hooks(); h == nil || h.SaleScroll == nil {
		t.Error("the warehouse's SaleScroll is not the market's")
	}
	if !slices.ContainsFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == market.ErrandName }) {
		t.Errorf("errands %v, want the market's among them", on.b.errands)
	}
	if got := errandOrder[errandRank(market.ErrandName)].kind; got != errandCounted {
		t.Errorf("the market's errand is of kind %v, want a counted one", got)
	}
	for _, name := range []string{"market", "listing", "order", "chainArrival", "chainUnlinked"} {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %s", name)
		}
	}
	for _, name := range []string{"marketSent", "orderSent"} {
		if _, ok := on.b.sends.hooks[name]; !ok {
			t.Errorf("no sent hook %s", name)
		}
	}
	if h := peek[*status.Status](on.b, "status").Hooks(); h == nil || h.Demand == nil {
		t.Error("the status's Demand is not the market's")
	}
	if h := peek[*spots.Spots](on.b, "spots").Hooks(); h == nil || h.DemandWants == nil || h.DemandCands == nil || h.DemandHolds == nil ||
		h.HuntMoves == nil || h.ClaimWantsAt == nil || h.ReleaseWants == nil || h.ClaimHuntSpot == nil {
		t.Error("a demand hook of the spots is not the market's")
	}
	if h := peek[*supplytrip.SupplyTrip](on.b, "supplytrip").Hooks(); h == nil || h.DemandFound == nil || h.BuyCalled == nil || h.DemandTripped == nil {
		t.Error("a demand hook of the supply trip is not the market's")
	}
	if h := peek[*trip.Trip](on.b, "trip").Hooks(); h == nil || h.BuyTown == nil || h.SaleTown == nil {
		t.Error("the trip's BuyTown or SaleTown (the customer sale's item half, #1163) is not the market's")
	}
	if h := peek[*trade.Trade](on.b, "trade").Hooks(); h == nil || h.ReadBoard == nil || h.WorkshopCovers == nil || h.ChainStock == nil ||
		h.WantSaleOver == nil || h.ItemBuy == nil || h.BuysUnits == nil || h.PostItemSale == nil || h.ItemSaleOver == nil || h.ItemBought == nil || h.ItemSaleStands == nil || h.ItemSaleUnclaimed == nil {
		t.Error("a market hook of the trade is not the market's")
	}
	// A town arrival makes the chain's withdrawal due, and the derived events reach the handlers.
	on.b.emit(facts.TownArrived{}, t0)
	on.b.emit(facts.ChainUnlinked{}, t0)

	off := entryRig(t, places, features...)
	if peek[*market.Market](off.b, "market") != nil {
		t.Error("a brain whose set lacks market holds one")
	}
	if _, ok := off.b.rules.play["market"]; ok {
		t.Error("the row market is supplied with the feature off")
	}
	if slices.ContainsFunc(off.b.errands, func(e errand.Errand) bool { return e.Name() == market.ErrandName }) {
		t.Error("the market's errand is held with the feature off")
	}
	for _, name := range []string{"market", "listing", "order", "chainArrival", "chainUnlinked"} {
		if _, ok := off.b.lists.handlers[name]; ok {
			t.Errorf("the handler %s is supplied with the feature off", name)
		}
	}
	for _, name := range []string{"marketSent", "orderSent"} {
		if _, ok := off.b.sends.hooks[name]; ok {
			t.Errorf("the sent hook %s is supplied with the feature off", name)
		}
	}
	if h := peek[*warehouse.Warehouse](off.b, "warehouse").Hooks(); h == nil || h.SaleScroll != nil {
		t.Error("the warehouse's SaleScroll is set with the feature off")
	}
	th := peek[*trade.Trade](off.b, "trade").Hooks()
	sh := peek[*spots.Spots](off.b, "spots").Hooks()
	if peek[*status.Status](off.b, "status").Hooks().Demand != nil || sh.DemandWants != nil || sh.DemandCands != nil || sh.DemandHolds != nil ||
		sh.HuntMoves != nil || sh.ClaimWantsAt != nil || sh.ReleaseWants != nil || sh.ClaimHuntSpot != nil ||
		peek[*supplytrip.SupplyTrip](off.b, "supplytrip").Hooks().DemandFound != nil || peek[*trip.Trip](off.b, "trip").Hooks().BuyTown != nil || peek[*trip.Trip](off.b, "trip").Hooks().SaleTown != nil ||
		th.ReadBoard != nil || th.ItemBuy != nil || th.BuysUnits != nil || th.PostItemSale != nil || th.ItemSaleOver != nil || th.ItemBought != nil || th.ItemSaleStands != nil || th.ItemSaleUnclaimed != nil || th.WantSaleOver != nil {
		t.Error("a hook is set with the feature off")
	}
}
