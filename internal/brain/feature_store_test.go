package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/enchant"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partyrooms"
	"github.com/fatal10110/acis_golang_bot/internal/brain/store"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
)

// TestStoreEntry holds the entry to its form: the feature Store at the place store with the tag store, an always
// part and a wire. On, the rows of both tables with the stop, the store's fact, the three handlers, the sent hook,
// the errand and the hooks of the trade, the party rooms and the enchant are there; off, only the rows, the stop and
// the fact are, and no layer above finds a value.
func TestStoreEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "store" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureStore || entry.wire == nil || entry.always == nil || !slices.Equal(entry.tags, []string{"store"}) {
		t.Fatalf("the table holds %+v for store, want the Store feature with an always part, a wire and the tag store", entry)
	}
	places := []string{"trade", "partyrooms", "enchant", "store"}
	on := entryRig(t, places, botclient.FeatureTrade, botclient.FeaturePartyRooms, botclient.FeatureEnchant, botclient.FeatureStore)
	s := peek[*store.Store](on.b, "store")
	if s == nil {
		t.Fatal("the persona names the store and the brain holds none")
	}
	for name, table := range map[string]map[string]rule{"play": on.b.rules.play, "store": on.b.rules.store} {
		if r, ok := table["store"]; !ok {
			t.Errorf("no row store in the %s table", name)
		} else if (name == "play") != (r.stop != nil) {
			t.Errorf("the %s row has stop %v, want the play table's alone to have one", name, r.stop != nil)
		}
	}
	if on.b.rules.storeFact != s.Fact() {
		t.Error("the store's fact is not the one decide reads")
	}
	for _, name := range []string{"threat", "storeClose", "storeManageList"} {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("no handler %s", name)
		}
	}
	if h, ok := on.b.sends.hooks["storeSent"]; !ok || len(h.kinds) != 4 {
		t.Errorf("the sent hook storeSent is %+v, want the four store frames", h)
	}
	if i := slices.IndexFunc(on.b.errands, func(x errand.Errand) bool { return x.Name() == "store" }); i < 0 {
		t.Errorf("errands %v, want store among them", on.b.errands)
	}
	if h := peek[*trade.Trade](on.b, "trade").Hooks(); h.StoreActive == nil || h.StorePrice == nil || h.LootPrice == nil || h.StoreLoot == nil || h.EndSession == nil || h.StoreStands == nil {
		t.Errorf("trade's store hooks %+v, want all six set", h)
	}
	if h := peek[*partyrooms.Rooms](on.b, "partyrooms").Hooks(); h.StoreOpen == nil {
		t.Error("partyrooms' StoreOpen is not set")
	}
	if h := peek[*enchant.Enchant](on.b, "enchant").Hooks(); h.StoreActive == nil {
		t.Error("enchant's StoreActive is not set")
	}
	// The hooks answer for the store.
	h := peek[*trade.Trade](on.b, "trade").Hooks()
	if h.StoreActive() || h.StoreStands() {
		t.Error("a store not started is active")
	}

	off := entryRig(t, places, botclient.FeatureTrade, botclient.FeaturePartyRooms, botclient.FeatureEnchant)
	if peek[*store.Store](off.b, "store") != nil {
		t.Error("a brain whose set lacks the store holds one")
	}
	for name, table := range map[string]map[string]rule{"play": off.b.rules.play, "store": off.b.rules.store} {
		if _, ok := table["store"]; !ok {
			t.Errorf("the always row store is missing from the %s table of a persona with the store off", name)
		}
	}
	if off.b.rules.play["store"].stop == nil {
		t.Error("the stop of the store row is missing with the store off")
	}
	if off.b.rules.storeFact == nil {
		t.Error("the store's fact is missing with the store off")
	}
	for _, name := range []string{"threat", "storeClose", "storeManageList"} {
		if _, ok := off.b.lists.handlers[name]; ok {
			t.Errorf("the handler %s is supplied with the store off", name)
		}
	}
	if _, ok := off.b.sends.hooks["storeSent"]; ok {
		t.Error("the sent hook storeSent is supplied with the store off")
	}
	if slices.ContainsFunc(off.b.errands, func(x errand.Errand) bool { return x.Name() == "store" }) {
		t.Error("the errand store is held with the store off")
	}
	if h := peek[*trade.Trade](off.b, "trade").Hooks(); h.StoreActive != nil || h.StorePrice != nil || h.EndSession != nil {
		t.Error("trade's store hooks are set with the store off")
	}
	if h := peek[*partyrooms.Rooms](off.b, "partyrooms").Hooks(); h.StoreOpen != nil {
		t.Error("partyrooms' StoreOpen is set with the store off")
	}
	if h := peek[*enchant.Enchant](off.b, "enchant").Hooks(); h.StoreActive != nil {
		t.Error("enchant's StoreActive is set with the store off")
	}
}
