package botclient

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The products fixture's stacks: the sword and the helm (learned targets'
// products), the sword's scroll (its recipe in the book: spare), the
// shield's scroll (its recipe above Create Item 1: kept), ten Crystal C
// (no target takes any) and five ore (a target's material).
var (
	pdSword        = Item{ObjectID: 9601, TemplateID: wsSword, Count: 1}
	pdHelm         = Item{ObjectID: 9602, TemplateID: wsHelm, Count: 1}
	pdSwordScroll  = Item{ObjectID: 9603, TemplateID: wsSwordScroll, Count: 1}
	pdShieldScroll = Item{ObjectID: 9604, TemplateID: wsShieldScroll, Count: 1}
	pdCrystals     = Item{ObjectID: 9605, TemplateID: crystalC, Count: 10}
	pdOre          = Item{ObjectID: 9606, TemplateID: wsOre, Count: 5}
)

// pdManage is the sell store manage list of the fixture: every stack.
var pdManage = PrivateStoreManageListSell{OwnerID: selfID, Adena: 1000, Candidates: []StoreItem{
	pdCand(pdOre), pdCand(pdShieldScroll), pdCand(pdSwordScroll), pdCand(pdHelm), pdCand(pdCrystals), pdCand(pdSword),
}}

func pdCand(it Item) StoreItem {
	return StoreItem{ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count}
}

// newProductBrain is newManufactureBrain with products to sell: the
// fixture's stacks and 1000 adena carried, the scrolls at 1000 and 2000
// adena and Crystal C at 3000, a fixed 100 % markup, a budget of 5000000,
// buy stores off, the sell store limit at 5 rows and its gear errand off,
// so it wears none of its products.
func newProductBrain(t *testing.T, items ...Item) *Brain {
	t.Helper()
	b := newManufactureBrain(t)
	m := b.cfg.Travel
	m.prices[wsSwordScroll], m.prices[wsShieldScroll], m.prices[crystalC] = 1000, 2000, 3000
	p := &b.persona.Workshop
	p.ProductMarkupMin, p.ProductMarkupMax, p.Budget = 100, 100, 5000000
	b.world.Self.StorageLimits.SellStore = 5
	b.persona.Gear.Equip = false
	if items == nil {
		items = []Item{adenaStack(1000), pdSword, pdHelm, pdSwordScroll, pdShieldScroll, pdCrystals, pdOre}
	}
	b.world.Apply(ItemList{Items: items}, t0)
	return b
}

// TestProductRows: the list names the products only (a learned target's
// product, a scroll the workshop cannot register, Crystal C its targets do
// not take; never a material, a scroll it may still register or a worn
// product), the most valuable first, at the markup, under a merchant's
// price, cut to the row limit, the workshop budget left and the int32 room
// over the adena carried.
func TestProductRows(t *testing.T) {
	all := []storeRow{
		{Object: pdSword.ObjectID, Count: 1, Price: 50000},
		{Object: pdCrystals.ObjectID, Count: 10, Price: 3000},
		{Object: pdHelm.ObjectID, Count: 1, Price: 3000},
		{Object: pdSwordScroll.ObjectID, Count: 1, Price: 1000},
	}
	shield := storeRow{Object: pdShieldScroll.ObjectID, Count: 1, Price: 2000}
	crystalsTaken := func(n int32) func(b *Brain) {
		return func(b *Brain) {
			r := b.cfg.Travel.recipes[wsSwordRcp]
			r.Materials = []datapack.Ingredient{{ItemID: wsOre, Count: 2}, {ItemID: crystalC, Count: n}}
			b.cfg.Travel.recipes[wsSwordRcp] = r
			b.ws.planned = false
		}
	}
	tests := []struct {
		name  string
		setup func(b *Brain)
		want  []storeRow
	}{
		{name: "every product by value", want: all},
		{name: "a dwarf before ExStorageMaxCount: 5 rows", setup: func(b *Brain) {
			b.world.Self.StorageLimits.SellStore, b.world.Self.Race = 0, RaceDwarf
			b.ws.refused = map[int32]bool{wsShieldScroll: true}
		}, want: []storeRow{all[0], all[1], all[2], shield, all[3]}},
		{name: "another race before ExStorageMaxCount: 4 rows", setup: func(b *Brain) {
			b.world.Self.StorageLimits.SellStore, b.world.Self.Race = 0, RaceHuman
			b.ws.refused = map[int32]bool{wsShieldScroll: true}
		}, want: []storeRow{all[0], all[1], all[2], shield}},
		{name: "the sell store limit", setup: func(b *Brain) { b.world.Self.StorageLimits.SellStore = 2 }, want: all[:2]},
		{name: "the workshop budget", setup: func(b *Brain) { b.persona.Workshop.Budget = 60000 }, want: []storeRow{
			{Object: pdSword.ObjectID, Count: 1, Price: 50000},
			{Object: pdCrystals.ObjectID, Count: 3, Price: 3000},
			{Object: pdSwordScroll.ObjectID, Count: 1, Price: 1000},
		}},
		{name: "the workshop budget partly spent", setup: func(b *Brain) { b.store.productsSold = 4990000 }, want: []storeRow{
			{Object: pdCrystals.ObjectID, Count: 3, Price: 3000},
			{Object: pdSwordScroll.ObjectID, Count: 1, Price: 1000},
		}},
		{name: "the int32 room over the adena carried", setup: func(b *Brain) {
			b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemModified, Item: adenaStack(math.MaxInt32 - 55000)}}}, t0)
		}, want: []storeRow{
			{Object: pdSword.ObjectID, Count: 1, Price: 50000},
			{Object: pdCrystals.ObjectID, Count: 1, Price: 3000},
			{Object: pdSwordScroll.ObjectID, Count: 1, Price: 1000},
		}},
		{name: "markup 120 and a spawned merchant selling the helm", setup: func(b *Brain) {
			b.persona.Workshop.ProductMarkupMin, b.persona.Workshop.ProductMarkupMax = 120, 120
			b.cfg.Travel.cheapest[wsHelm] = 2500
			b.cfg.Travel.spawnedSold = map[int32]bool{wsHelm: true}
		}, want: []storeRow{
			{Object: pdSword.ObjectID, Count: 1, Price: 60000},
			{Object: pdCrystals.ObjectID, Count: 10, Price: 3600},
			{Object: pdHelm.ObjectID, Count: 1, Price: 2499},
			{Object: pdSwordScroll.ObjectID, Count: 1, Price: 1200},
		}},
		{name: "a spawned merchant's price leaving no room under it", setup: func(b *Brain) {
			b.cfg.Travel.cheapest[wsHelm] = 1
			b.cfg.Travel.spawnedSold = map[int32]bool{wsHelm: true}
		}, want: []storeRow{all[0], all[1], all[3]}},
		{name: "the targets take four crystals", setup: crystalsTaken(4), want: []storeRow{
			all[0], {Object: pdCrystals.ObjectID, Count: 6, Price: 3000}, all[2], all[3],
		}},
		{name: "the warehouse holds three of the four", setup: func(b *Brain) {
			crystalsTaken(4)(b)
			b.wh.private = WarehouseStatus{Known: true, Contents: []WarehouseItem{{TemplateID: crystalC, Count: 3}}}
		}, want: []storeRow{
			all[0], {Object: pdCrystals.ObjectID, Count: 9, Price: 3000}, all[2], all[3],
		}},
		{name: "the targets take every crystal", setup: crystalsTaken(10), want: []storeRow{all[0], all[2], all[3]}},
		{name: "the shield's scroll refused for good", setup: func(b *Brain) {
			b.ws.refused = map[int32]bool{wsShieldScroll: true}
		}, want: []storeRow{all[0], all[1], all[2], shield, all[3]}},
		{name: "products the gear errand wears next", setup: func(b *Brain) { b.persona.Gear.Equip = true }, want: []storeRow{all[1], all[3]}},
		{name: "a worn product", setup: func(b *Brain) {
			it := pdSword
			it.Equipped = true
			b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemModified, Item: it}}}, t0)
		}, want: all[1:]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newProductBrain(t)
			if tt.setup != nil {
				tt.setup(b)
			}
			b.store.candidates, b.store.products = pdManage.Candidates, true
			got := b.productRows()
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rows %+v, want %+v", got, tt.want)
			}
			var total int64
			for _, r := range got {
				total += int64(r.Count) * int64(r.Price)
			}
			if adena, _ := b.world.Inventory.ByTemplate(adenaID); int64(adena.Count)+total > math.MaxInt32 {
				t.Errorf("adena %d plus list total %d past the largest int32", adena.Count, total)
			}
			if len(b.store.listed) != len(got) {
				t.Errorf("listed %+v, want the %d rows kept for the board", b.store.listed, len(got))
			}
		})
	}
}

// TestProductWork: the sell kind has work while the workshop carries a
// product priced within the workshop budget left.
func TestProductWork(t *testing.T) {
	tests := []struct {
		name  string
		items []Item
		setup func(b *Brain)
		want  bool
	}{
		{name: "products", want: true},
		{name: "a product only", items: []Item{adenaStack(1000), pdHelm}, want: true},
		{name: "a spare scroll only", items: []Item{adenaStack(1000), pdSwordScroll}, want: true},
		{name: "spare crystals only", items: []Item{adenaStack(1000), pdCrystals}, want: true},
		{name: "materials and a scroll it may register", items: []Item{adenaStack(1000), pdOre, pdShieldScroll}},
		{name: "crystals the targets take", items: []Item{adenaStack(1000), pdCrystals}, setup: func(b *Brain) {
			r := b.cfg.Travel.recipes[wsHelmRcp]
			r.Materials = []datapack.Ingredient{{ItemID: crystalC, Count: 10}}
			b.cfg.Travel.recipes[wsHelmRcp] = r
			b.ws.planned = false
		}},
		{name: "the budget spent", setup: func(b *Brain) { b.store.productsSold = 5000000 }},
		{name: "the budget left short of a unit", items: []Item{adenaStack(1000), pdHelm}, setup: func(b *Brain) { b.store.productsSold = 4997001 }},
		{name: "sell stores off", setup: func(b *Brain) { b.persona.Workshop.ProductMarkupMax = 0 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newProductBrain(t, tt.items...)
			if tt.setup != nil {
				tt.setup(b)
			}
			if got := b.productWork(); got != tt.want {
				t.Fatalf("productWork = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestProductSession walks a sell store session of the workshop's
// products: the town spell picks it, it opens on the town's workshop place
// with the sell manage request, titles with the workshop's title, lists
// its products, publishes them on the board, shows a sale there, and at
// its deadline quits, stands up, counts the sale in the workshop budget
// and gives the place back.
func TestProductSession(t *testing.T) {
	rows := []storeRow{
		{Object: pdSword.ObjectID, Count: 1, Price: 50000},
		{Object: pdCrystals.ObjectID, Count: 10, Price: 3000},
		{Object: pdHelm.ObjectID, Count: 1, Price: 3000},
		{Object: pdSwordScroll.ObjectID, Count: 1, Price: 1000},
	}
	closed := func(b *Brain) { b.world.Self.StoreType = 0 }
	const deadline = 10*time.Minute + 2*time.Second
	b := newProductBrain(t)
	runTrainerSteps(t, b, []trainerStep{
		{name: "the town spell picks the sell store", at: time.Second},
		{name: "open", at: 2 * time.Second, wantRule: "store", wantKind: actStoreManage, wantPayload: botwire.EncodeRequestPrivateStoreManageSell()},
		{name: "wait for the manage list", at: 2*time.Second + 500*time.Millisecond, wantRule: "store"},
		{name: "title", at: 3 * time.Second, events: []Event{pdManage}, wantRule: "store", wantKind: actStoreTitle, wantPayload: botwire.EncodeSetPrivateStoreMsgSell("Workshop")},
		{name: "list", at: 4 * time.Second, wantRule: "store", wantKind: actStoreList, wantPayload: botwire.EncodeSetPrivateStoreListSell(false, rows)},
		{name: "wait for the store", at: 5 * time.Second, wantRule: "store"},
		{
			name: "open for business", at: 6 * time.Second,
			setup:    func(b *Brain) { b.world.Self.StoreType = storeTypeSell },
			events:   []Event{ChangeWaitType{ObjectID: selfID, Type: WaitSitting}},
			wantRule: "store",
		},
	})
	st := &b.store
	if !st.products || st.kind != storeSell || !st.claimed || !b.cfg.Stores.stores[st.claim].workshop || !st.deadline.Equal(at(deadline)) {
		t.Fatalf("store %+v, want a products session on the workshop place with its deadline at %v", *st, at(deadline))
	}
	want := []marketSellRow{{item: wsSword, count: 1, price: 50000}, {item: crystalC, count: 10, price: 3000}, {item: wsHelm, count: 1, price: 3000}, {item: wsSwordScroll, count: 1, price: 1000}}
	if v := boardView(t, b.cfg.Stores, at(6*time.Second)); len(v.listings) != 1 || v.listings[0].kind != storeSell || !reflect.DeepEqual(v.listings[0].sell, want) {
		t.Fatalf("board listings %+v, want the product rows %+v", v.listings, want)
	}
	sale := InventoryUpdate{Changes: []ItemChange{
		{State: ItemModified, Item: adenaStack(13000)},
		{State: ItemModified, Item: Item{ObjectID: pdCrystals.ObjectID, TemplateID: crystalC, Count: 6}},
	}}
	runTrainerSteps(t, b, []trainerStep{{name: "a customer buys four crystals", at: time.Minute, events: []Event{sale}, wantRule: "store"}})
	want[1].count = 6
	if v := boardView(t, b.cfg.Stores, at(time.Minute)); len(v.listings) != 1 || !reflect.DeepEqual(v.listings[0].sell, want) {
		t.Fatalf("board listings %+v after the sale, want %+v", v.listings, want)
	}
	runTrainerSteps(t, b, []trainerStep{
		{name: "hold before the deadline", at: deadline - time.Second, wantRule: "store"},
		{name: "quit at the deadline", at: deadline, wantRule: "store", wantKind: actStoreQuit, wantPayload: botwire.EncodeRequestPrivateStoreQuitSell()},
		{name: "stand up", at: deadline + time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
		{name: "stood: session over", at: deadline + 2*time.Second, events: []Event{ChangeWaitType{ObjectID: selfID, Type: WaitStanding}}},
	})
	if st.active() || st.claimed || b.cfg.Stores.Open() != 0 || st.products || st.productMarkup != 0 || st.kind != storeSell {
		t.Errorf("store %+v, registry %d open, want it ended and released", *st, b.cfg.Stores.Open())
	}
	if st.productsSold != 12000 || st.sold != 0 || !st.nextAt.Equal(at(deadline+2*time.Second+5*time.Minute)) {
		t.Errorf("products sold %d loot sold %d next %v, want 12000 in the workshop budget and the next opening Retry away", st.productsSold, st.sold, st.nextAt)
	}
	if v := boardView(t, b.cfg.Stores, at(deadline+2*time.Second)); len(v.listings) != 0 {
		t.Errorf("board listings %+v after the session, want none", v.listings)
	}
}

// TestProductOpeningRefused: a sell manage list after the list went out is
// the server refusing it (FillSell: ExceededTheMaximum and the manage list
// again, network/privatestore.go setSellStoreList): the opening quits and
// the place goes back.
func TestProductOpeningRefused(t *testing.T) {
	b := newProductBrain(t)
	runTrainerSteps(t, b, []trainerStep{
		{name: "the town spell picks the sell store", at: time.Second},
		{name: "open", at: 2 * time.Second, wantRule: "store", wantKind: actStoreManage, wantPayload: botwire.EncodeRequestPrivateStoreManageSell()},
		{name: "title", at: 3 * time.Second, events: []Event{pdManage}, wantRule: "store", wantKind: actStoreTitle},
		{name: "list", at: 4 * time.Second, wantRule: "store", wantKind: actStoreList},
		{name: "refused: quit", at: 5 * time.Second, events: []Event{pdManage}, wantRule: "store", wantKind: actStoreQuit, wantPayload: botwire.EncodeRequestPrivateStoreQuitSell()},
	})
	if st := &b.store; st.active() || st.claimed || st.products || !st.nextAt.Equal(at(5*time.Second+5*time.Minute)) {
		t.Fatalf("store %+v, want the opening ended and the next Retry away", *st)
	}
}

// TestMerchantStoreUnchanged: a merchant's sell store of its loot is not a
// products session: it opens on an ordinary place under the merchant's
// title and budget.
func TestMerchantStoreUnchanged(t *testing.T) {
	b := newStoreBrain(t, 1000, adenaStack(1000), skinLoot)
	manage := PrivateStoreManageListSell{OwnerID: selfID, Adena: 1000, Candidates: []StoreItem{skinCand}}
	runTrainerSteps(t, b, []trainerStep{
		{name: "open", at: time.Second, wantRule: "store", wantKind: actStoreManage, wantPayload: botwire.EncodeRequestPrivateStoreManageSell()},
		{name: "title", at: 2 * time.Second, events: []Event{manage}, wantRule: "store", wantKind: actStoreTitle, wantPayload: botwire.EncodeSetPrivateStoreMsgSell("Loot for sale")},
		{name: "list", at: 3 * time.Second, wantRule: "store", wantKind: actStoreList, wantPayload: botwire.EncodeSetPrivateStoreListSell(false, []storeRow{{Object: 102, Count: 10, Price: 7}})},
	})
	if st := &b.store; st.products || st.kind != storeSell || !st.claimed || b.cfg.Stores.stores[st.claim].workshop {
		t.Fatalf("store %+v, want the merchant's loot store on an ordinary place", *st)
	}
}

// TestWorkshopPersonaProducts: the sell store asks 90-120 % of reference
// for up to 5000000 adena a session (D57), and a drawn markup stays in the
// range.
func TestWorkshopPersonaProducts(t *testing.T) {
	w := WorkshopPersona().Workshop
	if w.ProductMarkupMin != 90 || w.ProductMarkupMax != 120 || w.Budget != 5000000 {
		t.Fatalf("ProductMarkup %d-%d budget %d, want 90-120 and 5000000", w.ProductMarkupMin, w.ProductMarkupMax, w.Budget)
	}
	b := newProductBrain(t)
	b.persona.Workshop.ProductMarkupMin, b.persona.Workshop.ProductMarkupMax = w.ProductMarkupMin, w.ProductMarkupMax
	for range 50 {
		b.store.productMarkup, b.store.candidates = 0, pdManage.Candidates
		b.productRows()
		if m := b.store.productMarkup; m < 90 || m > 120 {
			t.Fatalf("drawn markup %d, want 90-120", m)
		}
	}
}
