package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// TestGearEntry holds the entry to its form: the feature Gear at the place gear with the tag
// gear; on, the row, the errand, the handlers, the sent hook and the needs are supplied and
// the hooks of the packages below are set (the shop's, loot's and shots' by Wire, the supply
// trip's GearPaid, the status's PaidTowns, the trip's GearTown, the warehouse's five and its
// own Warehouse); off, none of it.
func TestGearEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "gear" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureGear || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"gear"}) {
		t.Fatalf("the table holds %+v for gear, want the Gear feature with a wire and the tag gear", entry)
	}
	places := []string{"spots", "status", "trip", "shots", "loot", "shop", "supplytrip", "warehouse", "gear"}
	features := []botclient.Feature{
		botclient.FeatureSpots, botclient.FeatureGatekeeperTrip, botclient.FeatureShots, botclient.FeatureLoot, botclient.FeatureShop,
		botclient.FeatureSupplyTrip, botclient.FeatureWarehouse,
	}
	on := entryRig(t, places, append(slices.Clone(features), botclient.FeatureGear)...)
	g := peek[*gear.Gear](on.b, "gear")
	if g == nil {
		t.Fatal("the persona names gear and the brain holds none")
	}
	if _, ok := on.b.rules.play["gear"]; !ok {
		t.Error("no row gear is supplied")
	}
	if !slices.ContainsFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == gear.ErrandName }) {
		t.Errorf("errands %v, want the gear's among them", on.b.errands)
	}
	for _, name := range []string{"gearArrival", "gearUnlinked"} {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %s", name)
		}
	}
	if h, ok := on.b.sends.hooks["gearSent"]; !ok || !slices.Equal(h.kinds, []botclient.ActionKind{botclient.ActUseItem}) {
		t.Errorf("the sent hook gearSent is %+v, want the UseItem", h)
	}
	if h := peek[*supplytrip.SupplyTrip](on.b, "supplytrip").Hooks(); h == nil || h.GearPaid == nil {
		t.Error("the supply trip's GearPaid is not the gear's")
	}
	if h := peek[*status.Status](on.b, "status").Hooks(); h == nil || h.PaidTowns == nil {
		t.Error("the status's PaidTowns is not the gear's")
	}
	if h := peek[*trip.Trip](on.b, "trip").Hooks(); h == nil || h.GearTown == nil {
		t.Error("the trip's GearTown is not the gear's")
	}
	if h := peek[*warehouse.Warehouse](on.b, "warehouse").Hooks(); h == nil || h.Upgrade == nil || h.FallsBack == nil || h.KeepsForSet == nil || h.SpareSetPiece == nil || h.QueueSetFetch == nil {
		t.Error("a warehouse hook of the gear is not set")
	}
	if g.Hooks().Warehouse == nil {
		t.Error("the gear's Warehouse is not the warehouse's status")
	}
	if h := peek[*shop.Shop](on.b, "shop").Hooks(); h == nil || h.GearGoal == nil || h.ShopGoal == nil || h.NextWeapon == nil {
		t.Error("the shop's hooks are not the gear's (Wire)")
	}
	if h := peek[*loot.Loot](on.b, "loot").Hooks(); h == nil || h.BeatsWorn == nil || h.FallsBack == nil {
		t.Error("loot's hooks are not the gear's (Wire)")
	}
	if h := peek[*shots.Shots](on.b, "shots").Hooks(); h == nil || h.FallsBack == nil {
		t.Error("shots' FallsBack is not the gear's (Wire)")
	}
	// The derived events the warehouse and the arrival emit reach the handlers: an arrival makes
	// the second set's withdrawal due, and a keeper with no private link makes it due again at
	// once. A request queued ahead of the set's holds the queue, so the due flag stays set.
	if g.FetchDue() {
		t.Fatal("the withdrawal is due before any arrival")
	}
	on.b.emit(facts.TownArrived{}, t0)
	if !g.FetchDue() {
		t.Error("a town arrival did not make the second set's withdrawal due (gearArrival)")
	}
	unlinked := entryRig(t, places, append(slices.Clone(features), botclient.FeatureGear)...)
	ug := peek[*gear.Gear](unlinked.b, "gear")
	peek[*warehouse.Warehouse](unlinked.b, "warehouse").Put(warehouse.SourceStash, botclient.WarehouseRequest{Look: true})
	unlinked.b.emit(facts.SetFetchUnlinked{}, t0)
	if !ug.FetchDue() {
		t.Error("a keeper with no private link did not make the withdrawal due again (gearUnlinked)")
	}

	off := entryRig(t, places, features...)
	if peek[*gear.Gear](off.b, "gear") != nil {
		t.Error("a brain whose set lacks gear holds one")
	}
	if _, ok := off.b.rules.play["gear"]; ok {
		t.Error("the row gear is supplied with the feature off")
	}
	if slices.ContainsFunc(off.b.errands, func(e errand.Errand) bool { return e.Name() == gear.ErrandName }) {
		t.Error("the gear's errand is held with the feature off")
	}
	for _, name := range []string{"gearArrival", "gearUnlinked"} {
		if _, ok := off.b.lists.handlers[name]; ok {
			t.Errorf("the handler %s is supplied with the feature off", name)
		}
	}
	if _, ok := off.b.sends.hooks["gearSent"]; ok {
		t.Error("the sent hook gearSent is supplied with the feature off")
	}
	wh := peek[*warehouse.Warehouse](off.b, "warehouse").Hooks()
	if peek[*supplytrip.SupplyTrip](off.b, "supplytrip").Hooks().GearPaid != nil || peek[*status.Status](off.b, "status").Hooks().PaidTowns != nil ||
		peek[*trip.Trip](off.b, "trip").Hooks().GearTown != nil || wh.Upgrade != nil || wh.QueueSetFetch != nil ||
		peek[*shop.Shop](off.b, "shop").Hooks().GearGoal != nil || peek[*loot.Loot](off.b, "loot").Hooks().BeatsWorn != nil ||
		peek[*shots.Shots](off.b, "shots").Hooks().FallsBack != nil {
		t.Error("a hook is set with the feature off")
	}
}

// TestGearNeeds holds the gear tier's register: the provider is gear's, its rows are one of
// each piece of the gear tier, and its layer is the layer of gear: after an exchange registered
// below it and before the dyes (needsAdd, the layer of the dyes' place), today's order inside
// the tier (docs/new-brain/shop.md).
func TestGearNeeds(t *testing.T) {
	p := gearNeeds(nil)
	if p.Feature != "gear" || p.Layer != slices.Index(layerOrder, "gear") || p.Wants == nil {
		t.Fatalf("the provider is %+v, want the feature gear at its place in the layer order with wants", p)
	}
	if got := p.Wants(); len(got) != 0 {
		t.Errorf("a nil gear wants %v", got)
	}
	rows := gearWants([]gear.BuyRow{{Item: 5, Count: 1}, {Item: 9, Count: 2}})
	if len(rows) != 2 || rows[1].Item != 9 || rows[1].Count != 2 || rows[0].Tier != needs.TierGear || rows[0].Whole || rows[0].Ingredient || rows[0].Rider {
		t.Errorf("rows = %+v, want each as a plain want of the gear tier", rows)
	}

	want := func(item int32) func() []needs.Want {
		return func() []needs.Want { return []needs.Want{{Row: needs.Row{Item: item, Count: 1}, Tier: needs.TierGear}} }
	}
	b := newTableBrain(t, botclient.Persona{})
	p.Wants = want(2)
	// The exchange the multisell lane registers, with a layer below gear's; the dyes, with
	// the layer of their place.
	b.needsList().Add(needs.Provider{Feature: "exchange", Layer: p.Layer - 1, Wants: want(1)})
	b.needsAdd("dyes", needs.Provider{Wants: want(3)})
	b.needsList().Add(p)
	var ids []int32
	for _, w := range b.needsList().Wants() {
		ids = append(ids, w.Item)
	}
	if !slices.Equal(ids, []int32{1, 2, 3}) {
		t.Errorf("wants %v, want the exchange, the gear, then the dyes", ids)
	}
}
