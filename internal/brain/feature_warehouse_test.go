package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// TestWarehouseEntry holds the entry to its form: the feature Warehouse at the place
// warehouse with the tag warehouse; on, the row, the errand, the handlers, the sent
// hook are supplied and the supply trip's Stash and StashOpen, the status's Stash
// and the spots' Stored are set; off, none of it.
func TestWarehouseEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "warehouse" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureWarehouse || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"warehouse"}) {
		t.Fatalf("the table holds %+v for warehouse, want the Warehouse feature with a wire and the tag warehouse", entry)
	}
	places := []string{"spots", "status", "trip", "shop", "supplytrip", "warehouse"}
	features := []botclient.Feature{
		botclient.FeatureSpots, botclient.FeatureGatekeeperTrip, botclient.FeatureShop, botclient.FeatureSupplyTrip,
	}
	on := entryRig(t, places, append(slices.Clone(features), botclient.FeatureWarehouse)...)
	w := peek[*warehouse.Warehouse](on.b, "warehouse")
	if w == nil {
		t.Fatal("the persona names warehouse and the brain holds none")
	}
	if _, ok := on.b.rules.play["warehouse"]; !ok {
		t.Error("no row warehouse is supplied")
	}
	if !slices.ContainsFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == warehouse.ErrandName }) {
		t.Errorf("errands %v, want the warehouse's among them", on.b.errands)
	}
	for _, name := range []string{"warehouse", "stashArrival"} {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %s", name)
		}
	}
	wantKinds := []botclient.ActionKind{
		botclient.ActSelect, botclient.ActTalk, botclient.ActBypass, botclient.ActWarehouseDeposit, botclient.ActWarehouseWithdraw,
	}
	if h, ok := on.b.sends.hooks["whSent"]; !ok || !slices.Equal(h.kinds, wantKinds) {
		t.Errorf("the sent hook whSent is %+v, want the clicks, the links and the two requests", h)
	}
	if h := peek[*supplytrip.SupplyTrip](on.b, "supplytrip").Hooks(); h == nil || h.Stash == nil || h.StashOpen == nil {
		t.Error("the supply trip's Stash or StashOpen is not the warehouse's")
	}
	if h := peek[*status.Status](on.b, "status").Hooks(); h == nil || h.Stash == nil {
		t.Error("the status's Stash is not the warehouse's")
	}
	if h := peek[*spots.Spots](on.b, "spots").Hooks(); h == nil || h.Stored == nil {
		t.Error("the spots' Stored is not the warehouse's")
	}
	// The way back to the sources above is derived events, with no handler until
	// those features are written.
	for _, ev := range []any{facts.ProjectUnlinked{}, facts.ChainUnlinked{}, facts.SetFetchUnlinked{}} {
		on.b.emit(ev, t0)
	}

	off := entryRig(t, places, features...)
	if peek[*warehouse.Warehouse](off.b, "warehouse") != nil {
		t.Error("a brain whose set lacks warehouse holds one")
	}
	if _, ok := off.b.rules.play["warehouse"]; ok {
		t.Error("the row warehouse is supplied with the feature off")
	}
	if slices.ContainsFunc(off.b.errands, func(e errand.Errand) bool { return e.Name() == warehouse.ErrandName }) {
		t.Error("the warehouse's errand is held with the feature off")
	}
	for _, name := range []string{"warehouse", "stashArrival"} {
		if _, ok := off.b.lists.handlers[name]; ok {
			t.Errorf("the handler %s is supplied with the feature off", name)
		}
	}
	if _, ok := off.b.sends.hooks["whSent"]; ok {
		t.Error("the sent hook whSent is supplied with the feature off")
	}
	if peek[*supplytrip.SupplyTrip](off.b, "supplytrip").Hooks().Stash != nil || peek[*supplytrip.SupplyTrip](off.b, "supplytrip").Hooks().StashOpen != nil ||
		peek[*status.Status](off.b, "status").Hooks().Stash != nil || peek[*spots.Spots](off.b, "spots").Hooks().Stored != nil {
		t.Error("a hook is set with the feature off")
	}
}
