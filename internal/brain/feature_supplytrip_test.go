package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
)

// TestSupplyTripEntry holds the entry to its form: the feature SupplyTrip at the
// place supplytrip with the tag supplytrip; on, the rows "escape" and "supply", the
// errand, the warp handler, the sent hook and the start are supplied and the hooks of
// combat, spots, status, usemeter, orders, death, the trip and the shop are set;
// off, none of it.
func TestSupplyTripEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "supplytrip" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureSupplyTrip || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"supplytrip"}) {
		t.Fatalf("the table holds %+v for supplytrip, want the SupplyTrip feature with a wire and the tag supplytrip", entry)
	}
	places := []string{"combat", "spots", "orders", "status", "trip", "usemeter", "death", "shop", "supplytrip"}
	on := entryRig(t, places, botclient.FeatureCombat, botclient.FeatureSpots, botclient.FeaturePanelOrders, botclient.FeatureGatekeeperTrip,
		botclient.FeatureDeath, botclient.FeatureShop, botclient.FeatureSupplyTrip)
	s := peek[*supplytrip.SupplyTrip](on.b, "supplytrip")
	if s == nil {
		t.Fatal("the persona names supplytrip and the brain holds none")
	}
	for _, name := range []string{"escape", "supply"} {
		if _, ok := on.b.rules.play[name]; !ok {
			t.Errorf("no row %s is supplied", name)
		}
	}
	if !slices.ContainsFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == supplytrip.ErrandName }) {
		t.Errorf("errands %v, want the supply trip's among them", on.b.errands)
	}
	if _, ok := on.b.lists.handlers["supplyWarp"]; !ok {
		t.Error("no handler supplyWarp")
	}
	if h, ok := on.b.sends.hooks["supplyTripSent"]; !ok || !slices.Equal(h.kinds, []botclient.ActionKind{botclient.ActUseItem}) {
		t.Errorf("the sent hook supplyTripSent is %+v, want the item use's", h)
	}
	if h := peek[*combat.Combat](on.b, "combat").Hooks(); h == nil || h.Escaping == nil {
		t.Error("combat's Escaping is not the supply trip's")
	}
	if h := peek[*spots.Spots](on.b, "spots").Hooks(); h == nil || h.Preparing == nil {
		t.Error("spots' Preparing is not the supply trip's")
	}
	if h := peek[*status.Status](on.b, "status").Hooks(); h == nil || h.Preparing == nil {
		t.Error("status's Preparing is not the supply trip's")
	}
	if h := peek[*usemeter.Meter](on.b, "usemeter").Hooks(); h == nil || h.PrepArmed == nil {
		t.Error("usemeter's PrepArmed is not the supply trip's")
	}
	if h := peek[*orders.Orders](on.b, "orders").Hooks(); h == nil || h.ToSpot == nil {
		t.Error("orders' ToSpot is not the supply trip's")
	}
	if h := peek[*death.Death](on.b, "death").Hooks(); h == nil || h.TripActive == nil || h.Revived == nil || h.TripActive() {
		t.Error("death's TripActive or Revived is not the supply trip's, or a trip is under way with none")
	}
	if h := peek[*trip.Trip](on.b, "trip").Hooks(); h == nil || h.SupplyCause == nil || h.SupplyWalk == nil || h.SetGoal == nil || h.SetWalk == nil {
		t.Error("the trip's supply hooks are not the supply trip's")
	}
	if h := peek[*shop.Shop](on.b, "shop").Hooks(); h == nil || h.LoadSendsHome == nil || h.LoadSendsHome() {
		t.Error("the shop's LoadSendsHome is not the supply trip's, or the load sends a bot with none home")
	}
	// The start arms nothing without a spot registry, a travel map and the shop; it
	// runs after orders' (layer order), which a standing order to a spot ended the
	// gate through.
	if len(on.b.starts) == 0 {
		t.Error("no start is supplied")
	}
	for _, start := range on.b.starts {
		start(t0)
	}
	if s.PrepArmed() {
		t.Error("the gate is armed for a bot with no registry and no travel map")
	}
	// An order to a spot ends the gate.
	on.b.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
	h := peek[*orders.Orders](on.b, "orders").Hooks()
	h.ToSpot(t0)
	if s.PrepArmed() {
		t.Error("the gate is armed after an order to a spot")
	}

	off := entryRig(t, places, botclient.FeatureCombat, botclient.FeatureSpots, botclient.FeatureShop)
	if peek[*supplytrip.SupplyTrip](off.b, "supplytrip") != nil {
		t.Error("a brain whose set lacks supplytrip holds one")
	}
	for _, name := range []string{"escape", "supply"} {
		if _, ok := off.b.rules.play[name]; ok {
			t.Errorf("the row %s is supplied with the feature off", name)
		}
	}
	if h := peek[*combat.Combat](off.b, "combat").Hooks(); h != nil && h.Escaping != nil {
		t.Error("combat's Escaping is set with the supply trip off")
	}
	if h := peek[*spots.Spots](off.b, "spots").Hooks(); h != nil && h.Preparing != nil {
		t.Error("spots' Preparing is set with the supply trip off")
	}
	if h := peek[*shop.Shop](off.b, "shop").Hooks(); h != nil && h.LoadSendsHome != nil {
		t.Error("the shop's LoadSendsHome is set with the supply trip off")
	}
}
