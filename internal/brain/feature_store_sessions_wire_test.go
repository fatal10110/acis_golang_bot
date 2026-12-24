package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/store"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/brain/workshop"
)

// TestStoreSessionReads: every read the sessions take of the packages below the store is set with the
// features on, the chain tier's floor is the reserve floor of the gear tier, and a planned exchange
// that is none plans no crystal.
func TestStoreSessionReads(t *testing.T) {
	r := sessionsRig(t, sessionsFeatures()...)
	reads := storeSessionReads(r.b)
	if got := nilFields(&reads); len(got) != 0 {
		t.Errorf("reads unset with every feature on: %v", got)
	}
	r.b.cfg.Persona.Gear.KeepAdena = 5000
	if got := reads.Floor(); got != 5000 {
		t.Errorf("Floor = %d, want the persona's KeepAdena 5000, past the supplies tier's reserve", got)
	}
	if c, ok := reads.PlannedCrystals(); ok || c != [2]int64{} {
		t.Errorf("PlannedCrystals = %v %v with no exchange planned, want none", c, ok)
	}
	peek[*multisell.Multisell](r.b, "multisell").Hooks().CrystalBatch = func() (multisell.Offer, bool) {
		return multisell.Offer{Crystals: [2]int64{7, 1}}, true
	}
	if c, ok := reads.PlannedCrystals(); !ok || c != [2]int64{7, 1} {
		t.Errorf("PlannedCrystals = %v %v with a Crystal batch planned, want 7 and 1", c, ok)
	}
}

// TestStoreSessionsSelector: each kind registered with the session selector is its own work: a
// product alone makes the sell kind's work, materials alone the buy kind's, and the workshop's
// manufacture has work with a recipe in the book.
func TestStoreSessionsSelector(t *testing.T) {
	adena := botclient.Item{ObjectID: 5001, TemplateID: 57, Count: 100000, SubCategory: 5}
	for _, c := range []struct {
		name  string
		items []botclient.Item
		want  []workshop.Kind
	}{
		{"a product alone", []botclient.Item{adena, {ObjectID: 5002, TemplateID: ssSword, Count: 1}}, []workshop.Kind{workshop.Sell, workshop.Manufacture}},
		{"materials alone", []botclient.Item{adena, {ObjectID: 5003, TemplateID: ssOre, Count: 1}, {ObjectID: 5004, TemplateID: ssGem, Count: 1}}, []workshop.Kind{workshop.Buy, workshop.Manufacture}},
		{"nothing carried", []botclient.Item{adena}, []workshop.Kind{workshop.Manufacture, workshop.Manufacture}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := sessionsRig(t, sessionsFeatures()...)
			r.b.world.Apply(botclient.ItemList{Items: c.items}, t0)
			sel := peek[*workshop.Workshop](r.b, "workshop").Sessions()
			var got []workshop.Kind
			for range len(c.want) {
				k, ok := sel.Next()
				if !ok {
					break
				}
				got = append(got, k)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("the selector picked %v, want %v", got, c.want)
			}
		})
	}
}

// openStore plays the store's rule from the opening's manage request to the server showing the store
// (storeType), each frame the rule wrote told back through the sent hook.
func openStore(t *testing.T, s *store.Store, storeType uint8) {
	t.Helper()
	s.Sent(storeAction(botclient.ActStoreManage), t0)
	for range 4 {
		if a, ok := s.Rule(t0); ok && a.Kind() != 0 {
			s.Sent(a, t0)
		}
		if s.Counting() {
			break
		}
	}
	if !s.Counting() {
		t.Fatal("the store never listed")
	}
	s.Rule(t0)
}

// TestStoreSessionsBuyInventory: the buy store ends once its shortfall is met on an InventoryUpdate;
// the other events the inventory arm carries leave it open.
func TestStoreSessionsBuyInventory(t *testing.T) {
	r := sessionsRig(t, sessionsFeatures()...)
	s, h := peek[*store.Store](r.b, "store"), peek[*workshop.Workshop](r.b, "workshop").Hooks()
	r.b.cfg.Persona.Workshop.BuyMarkupMin, r.b.cfg.Persona.Workshop.BuyMarkupMax = 70, 70
	carry := func(ores, gems int32) {
		r.b.world.Apply(botclient.ItemList{Items: []botclient.Item{
			{ObjectID: 5001, TemplateID: 57, Count: 100000, SubCategory: 5}, {ObjectID: 5003, TemplateID: ssOre, Count: ores}, {ObjectID: 5004, TemplateID: ssGem, Count: gems},
		}}, t0)
	}
	carry(1, 1)
	h.Pick(workshop.Buy, t0)
	s.Sent(storeAction(botclient.ActStoreManage), t0)
	r.b.lists.handlers["buyManageList"].fn(botclient.PrivateStoreManageListBuy{OwnerID: self, Candidates: []botwire.BuyStoreItem{{TemplateID: ssOre, Count: 1}, {TemplateID: ssGem, Count: 1}}}, t0)
	for range 4 {
		if a, ok := s.Rule(t0); ok && a.Kind() != 0 {
			s.Sent(a, t0)
		}
	}
	r.b.world.Self.StoreType = 3
	s.Rule(t0)
	inv := r.b.lists.handlers["buyInventory"]
	carry(2, 3)
	for _, ev := range []any{botclient.ItemList{}, botclient.BuyList{}, botclient.SellList{}} {
		inv.fn(ev, t0)
		if !s.Counting() {
			t.Fatalf("a %T ended the buy store", ev)
		}
	}
	inv.fn(botclient.InventoryUpdate{}, t0)
	if s.Counting() {
		t.Error("an InventoryUpdate with the shortfall met leaves the buy store open")
	}
}

// TestStoreSessionsListedKey: the valuables read the price a released valuable of its template and
// enchant is listed at in the open store.
func TestStoreSessionsListedKey(t *testing.T) {
	r := sessionsRig(t, sessionsFeatures()...)
	s := peek[*store.Store](r.b, "store")
	vh := peek[*valuables.Valuables](r.b, "valuables").Hooks()
	r.b.world.Apply(botclient.ItemList{Items: []botclient.Item{
		{ObjectID: 5001, TemplateID: 57, Count: 100000, SubCategory: 5}, {ObjectID: 5006, TemplateID: 9999, Count: 2, Enchant: 2},
	}}, t0)
	s.Hooks().ValuableRows = func([]botclient.StoreItem, *int64) []store.Row {
		return []store.Row{{Object: 5006, Count: 2, Price: 150}}
	}
	s.Sent(storeAction(botclient.ActStoreManage), t0)
	s.ManageList(botclient.PrivateStoreManageListSell{OwnerID: self})
	for range 4 {
		if a, ok := s.Rule(t0); ok && a.Kind() != 0 {
			s.Sent(a, t0)
		}
	}
	r.b.world.Self.StoreType = 1
	s.Rule(t0)
	if p, ok := vh.StoreListed(botclient.NewValuableKey(9999, 2)); !ok || p != 150 {
		t.Errorf("StoreListed = %d %v, want the row's 150", p, ok)
	}
	if _, ok := vh.StoreListed(botclient.NewValuableKey(9999, 0)); ok {
		t.Error("a valuable of another enchant is listed")
	}
}
