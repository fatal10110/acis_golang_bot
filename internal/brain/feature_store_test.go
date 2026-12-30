package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/classchange"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/dyes"
	"github.com/fatal10110/acis_golang_bot/internal/brain/enchant"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/newbie"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partyrooms"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/store"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/training"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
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
	places := []string{"trade", "partyrooms", "party", "enchant", "store"}
	on := entryRig(t, places, botclient.FeatureTrade, botclient.FeaturePartyRooms, botclient.FeatureParty, botclient.FeatureEnchant, botclient.FeatureStore)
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
	if h := peek[*party.Party](on.b, "party").Hooks(); h == nil || h.StoreOpen == nil {
		t.Error("party's StoreOpen is not set")
	}
	if h := peek[*enchant.Enchant](on.b, "enchant").Hooks(); h.StoreActive == nil {
		t.Error("enchant's StoreActive is not set")
	}
	// The hooks answer for the store.
	h := peek[*trade.Trade](on.b, "trade").Hooks()
	if h.StoreActive() || h.StoreStands() {
		t.Error("a store not started is active")
	}

	off := entryRig(t, places, botclient.FeatureTrade, botclient.FeaturePartyRooms, botclient.FeatureParty, botclient.FeatureEnchant)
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
	if h := peek[*party.Party](off.b, "party").Hooks(); h != nil && h.StoreOpen != nil {
		t.Error("party's StoreOpen is set with the store off")
	}
	if h := peek[*enchant.Enchant](off.b, "enchant").Hooks(); h.StoreActive != nil {
		t.Error("enchant's StoreActive is set with the store off")
	}
}

// storeRig is a brain of the store's entry beside the packages it reads (every one of them on), with a
// metrics bot of its own.
func storeRig(t *testing.T) (*rig, *botmetrics.Registry) {
	t.Helper()
	reg := botmetrics.NewRegistry()
	var cfg botclient.BrainConfig
	cfg.Metrics = reg.NewBot()
	for _, f := range []botclient.Feature{botclient.FeatureCombat, botclient.FeaturePanelOrders, botclient.FeatureTrade, botclient.FeatureShop, botclient.FeatureGear, botclient.FeatureStore} {
		cfg.Persona.Features |= 1 << f
	}
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains([]string{"combat", "orders", "trade", "shop", "gear", "store"}, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r, reg
}

// TestStoreDepsAreWired holds each of the packages the store reads to be handed to it when it is on: the
// shop, gear's three answers, the orders, the trade, combat's cast, the visits and the metrics. Without one of
// them the store reads that feature as off and nothing else fails.
func TestStoreDepsAreWired(t *testing.T) {
	r, _ := storeRig(t)
	d := storeDeps(r.b)
	for name, set := range map[string]bool{
		"Shop": d.Shop != nil, "WearsNext": d.WearsNext != nil, "KeepsForSet": d.KeepsForSet != nil, "FallsBack": d.FallsBack != nil, "KeepsFallback": d.KeepsFallback != nil, "Orders": d.Orders != nil,
		"Trade": d.Trade != nil, "Cast": d.Cast != nil, "Visits": d.Visits != nil, "Metrics": d.Metrics != nil, "StoodAt": d.StoodAt != nil,
		"Rand": d.Rand != nil || r.b.rng == nil,
	} {
		if !set {
			t.Errorf("the store's %s is not set", name)
		}
	}
	var a botclient.Action
	peek[*combat.Combat](r.b, "combat").HoldCast(a, t0)
	if !d.Cast(t0) {
		t.Error("the store's Cast does not answer for the combat's cast in flight")
	}
	if d.Metrics != r.b.metrics || d.Shop != peek[*shop.Shop](r.b, "shop") || d.Orders != peek[*orders.Orders](r.b, "orders") || d.Trade != peek[*trade.Trade](r.b, "trade") {
		t.Error("the store is handed a value other than the brain's own")
	}
}

// TestStoreVisits holds the opening's gate to the six visits of the present tradeReady (the shop, the
// gatekeeper trip, the newbie guide, the class change, the dyes and the training), each held alone, and to no
// other errand: a bot on the warehouse, supply, gear or another errand still opens its store.
func TestStoreVisits(t *testing.T) {
	r, _ := storeRig(t)
	for _, tt := range []struct {
		name string
		want bool
	}{
		{shop.ErrandName, true},
		{trip.ErrandName, true},
		{newbie.ErrandName, true},
		{classchange.ErrandName, true},
		{dyes.ErrandName, true},
		{training.ErrandName, true},
		{"warehouse", false},
		{"supply", false},
		{"gear", false},
		{"enchant", false},
		{"valuables", false},
		{"market", false},
	} {
		e := &fakeErrand{name: tt.name}
		r.b.errands = []errand.Errand{e}
		if r.b.storeVisits() {
			t.Errorf("%s: a visit not under way holds the store", tt.name)
		}
		e.active = true
		if got := r.b.storeVisits(); got != tt.want {
			t.Errorf("%s under way: holds the store %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestStoreThreatHandler holds the handler of a creature walking up: only one that walks up to the bot
// is a threat to its store.
func TestStoreThreatHandler(t *testing.T) {
	const wolf = int32(0x20000001)
	for _, tt := range []struct {
		name   string
		target int32
		want   bool
	}{{"to the bot", self, true}, {"to another", self + 1, false}} {
		r, _ := storeRig(t)
		r.b.world.Objects[wolf] = &botclient.Object{Kind: botclient.KindNPC, Attackable: true}
		r.b.world.Self.StoreType = 1
		if err := r.b.events([]botclient.Event{botclient.MoveToPawn{ObjectID: wolf, TargetID: tt.target}}, t0); err != nil {
			t.Fatal(err)
		}
		a, ok := peek[*store.Store](r.b, "store").Rule(t0)
		if got := ok && a.Kind() == botclient.ActStoreQuit; got != tt.want {
			t.Errorf("a monster walking up %s: quit %v, want %v", tt.name, got, tt.want)
		}
	}
}
