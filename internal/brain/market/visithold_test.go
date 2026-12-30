package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// holdRig is saleVisit's holder (a piece a customer alone demands, five cheap materials and one
// dear one a workshop of the town wants one of each) with every one of them kept for its buyer.
func holdRig(t *testing.T) (*tradeRig, *botclient.StoreRegistry) {
	t.Helper()
	h, reg := saleVisit(t)
	h.p.Shop.SellAt = 5
	list := &needs.List{}
	list.Add(needs.Provider{Keeps: func(id int32) bool { return h.m.Keeps(id) }})
	h.m.d.Shop = shop.New(shop.Deps{World: h.w, Persona: h.p, Travel: h.tm, Meter: h.meter, Needs: list})
	h.m.hunt.kept = map[int32]time.Time{visitGear: t0, visitCheap: t0, visitDear: t0}
	return h, reg
}

// storeRow is a buy store's row for the whole of a carried stack, at price over a reference of
// price.
func storeRow(object, item, count, price int32) botclient.BuyStoreItem {
	return botclient.BuyStoreItem{ObjectID: object, TemplateID: item, Count: count, ReferencePrice: price, Price: price, Wanted: 100}
}

// sold is what the bot sells a store that lists rows, by template.
func (s *tradeRig) sold(rows ...botclient.BuyStoreItem) map[int32]int32 {
	out := make(map[int32]int32)
	for _, r := range s.m.saleRows(botclient.PrivateStoreListBuy{OwnerID: visitShop, Items: rows}) {
		out[r.TemplateID] += r.Count
	}
	return out
}

// whole lists all the holder carries.
func (s *tradeRig) whole() map[int32]int32 {
	return s.sold(storeRow(0x30000e11, visitGear, 1, 10000), storeRow(0x30000e12, visitCheap, 5, 100), storeRow(0x30000e13, visitDear, 1, 600))
}

func wantSold(t *testing.T, what string, got map[int32]int32, gear, cheap, dear int32) {
	t.Helper()
	if got[visitGear] != gear || got[visitCheap] != cheap || got[visitDear] != dear {
		t.Fatalf("%s: a store is sold gear %d, cheap %d, dear %d, want %d, %d, %d", what, got[visitGear], got[visitCheap], got[visitDear], gear, cheap, dear)
	}
}

// TestSpecVisitHoldsItsSales: a buy store is sold what the town visit's customer sales will not
// take of what is kept for a buyer: before the first post, the first offer's units and the units a
// workshop of the town wants; while a post stands, its units too; all of it once the visit's posts
// are over, out of time or left behind.
func TestSpecVisitHoldsItsSales(t *testing.T) {
	h, _ := holdRig(t)
	wantSold(t, "armed", h.whole(), 0, 4, 0)
	if h.tr.Hand().Sale != 0 || h.m.items != (itemVisit{}) {
		t.Fatalf("reading the holds changed the visit: %+v", h.m.items)
	}
	if got := h.sale(at(time.Second)); got != visitGear {
		t.Fatalf("first post %d, want the piece", got)
	}
	wantSold(t, "the piece posted", h.whole(), 0, 4, 0)

	// The fourth post stands: no more after it, its unit still held.
	h.m.items.posts = itemVisitPosts
	wantSold(t, "the last post standing", h.whole(), 0, 5, 1)
	h.m.items.over = true
	wantSold(t, "the last post standing, the visit over", h.whole(), 0, 5, 1)

	// The sale is off the board: one post is left, the dearer material's.
	h.tr.Hand().ID, h.m.items.over, h.m.items.posts = 0, false, itemVisitPosts-1
	wantSold(t, "one post left", h.whole(), 1, 5, 0)
	h.m.items.posts = 1
	wantSold(t, "three posts left", h.whole(), 1, 4, 0)

	h.m.items.over = true
	wantSold(t, "over", h.whole(), 1, 5, 1)
	h.m.items.over, h.m.items.end = false, t0.Add(botclient.HandoverPostTTL-time.Second)
	wantSold(t, "out of time", h.whole(), 1, 5, 1)
	h.m.items.end, h.m.items.town = t0.Add(itemVisitWait), 1
	wantSold(t, "another town", h.whole(), 1, 5, 1)
}

// TestSpecVisitHoldsWantedUnits: a material is held for as many units as the workshops of the
// town want of it, at most what the posts a visit has left can hand, over every row the store
// lists: one post hands a stack's units up to the want (#1595), and one of any other item.
func TestSpecVisitHoldsWantedUnits(t *testing.T) {
	tests := []struct {
		units, sold int32
		single      bool // the material does not stack: a post hands one
	}{{units: 1, sold: 4}, {units: 2, sold: 3}, {units: 9, sold: 0}, {units: 9, sold: 2, single: true}}
	for _, tt := range tests {
		h, reg := holdRig(t)
		var cheap botclient.WantPiece
		cheap.SetItem(visitCheap)
		cheap.SetUnits(tt.units)
		cheap.SetPrice(100)
		reg.SetWants(visitShop, []botclient.WantPiece{cheap})
		if tt.single {
			delete(h.tm.Stackable(), visitCheap)
		}
		row := storeRow(0x30000e12, visitCheap, 5, 100)
		dearer := row
		dearer.Price = 101
		if got := h.sold(row, dearer)[visitCheap]; got != tt.sold {
			t.Errorf("want of %d: %d sold over both rows, want %d", tt.units, got, tt.sold)
		}
		got := h.m.saleRows(botclient.PrivateStoreListBuy{OwnerID: visitShop, Items: []botclient.BuyStoreItem{row}})
		var want []botwire.SaleRow
		if tt.sold > 0 {
			want = []botwire.SaleRow{{Object: row.ObjectID, TemplateID: visitCheap, Count: tt.sold, Price: 100}}
		}
		if !slices.Equal(got, want) {
			t.Errorf("want of %d: saleRows = %+v, want %+v", tt.units, got, want)
		}
	}
}

// TestSpecTripHoldsKept: on the way to a town visit nothing kept is sold to a buy store: the
// visit's posts are still to plan.
func TestSpecTripHoldsKept(t *testing.T) {
	h, _ := holdRig(t)
	h.tr.Hand().Post = false
	wantSold(t, "no visit", h.whole(), 1, 5, 1)
	h.m.d.SupplyTrip = underWay(t, h.rig)
	wantSold(t, "on the way", h.whole(), 0, 0, 0)
	h.store(buyer, 60, botclient.StoreTypeBuy)
	if h.m.startSale(at(11 * time.Second)) {
		t.Fatal("went to a buy store with nothing free to sell it")
	}
	// What is not kept is junk on the way too.
	delete(h.m.hunt.kept, visitCheap)
	wantSold(t, "on the way, the cheap one not kept", h.whole(), 0, 5, 0)
}

// TestSpecTripHoldsNoFoundOnly: a found-only material is never held from a buy store, on the way
// to a visit neither.
func TestSpecTripHoldsNoFoundOnly(t *testing.T) {
	found := botclient.Item{ObjectID: 401, TemplateID: chainY, Count: 5, SubCategory: 5}
	other := botclient.Item{ObjectID: 402, TemplateID: chainZ, Count: 5, SubCategory: 5}
	r := catRig(t, datapack.DropKindDrop, []int32{chainY}, []int32{chainY, chainZ}, adena(10000), found, other)
	r.shopKeeps()
	r.m.hunt.kept = map[int32]time.Time{chainY: t0, chainZ: t0}
	r.m.d.SupplyTrip = underWay(t, r)
	got := r.m.saleRows(botclient.PrivateStoreListBuy{OwnerID: buyer, Items: []botclient.BuyStoreItem{
		storeRow(found.ObjectID, chainY, 5, 160), storeRow(other.ObjectID, chainZ, 5, 320),
	}})
	if want := []botwire.SaleRow{{Object: found.ObjectID, TemplateID: chainY, Count: 5, Price: 160}}; !slices.Equal(got, want) {
		t.Fatalf("saleRows = %+v, want %+v", got, want)
	}
}

// TestSpecVisitHoldsWantsOnly: the posts after the first are for what a workshop of the town
// buys at the best price, the units it wants of each and the bot carries.
func TestSpecVisitHoldsWantsOnly(t *testing.T) {
	want := func(item, units, price int32) botclient.WantPiece {
		var w botclient.WantPiece
		w.SetItem(item)
		w.SetUnits(units)
		w.SetPrice(int64(price))
		return w
	}
	t.Run("a customer pays more", func(t *testing.T) {
		h, reg := holdRig(t)
		var dear botclient.DemandPiece
		dear.SetItem(visitDear)
		dear.SetMost(900)
		dear.SetPays(900)
		dear.SetUnits(1)
		var gear botclient.DemandPiece
		gear.SetItem(visitGear)
		gear.SetMost(9000)
		gear.SetPays(9000)
		gear.SetUnits(1)
		reg.SetDemand(selfID, []botclient.DemandPiece{gear, dear})
		wantSold(t, "armed", h.whole(), 0, 4, 1)
	})
	t.Run("the first post is a workshop's", func(t *testing.T) {
		h, reg := holdRig(t)
		reg.SetDemand(selfID, nil)
		reg.SetWants(visitShop, []botclient.WantPiece{want(visitCheap, 2, 100)})
		wantSold(t, "armed", h.whole(), 1, 3, 1)
	})
	t.Run("more wanted than carried", func(t *testing.T) {
		h, reg := holdRig(t)
		reg.SetDemand(selfID, nil)
		reg.SetWants(visitShop, []botclient.WantPiece{want(visitDear, 9, 600), want(visitCheap, 9, 100)})
		wantSold(t, "armed", h.whole(), 1, 0, 0)
	})
	t.Run("a workshop of no town here", func(t *testing.T) {
		h, reg := holdRig(t)
		reg.SetWants(visitShop+2, []botclient.WantPiece{want(visitCheap, 9, 100)})
		wantSold(t, "armed", h.whole(), 0, 4, 0)
	})
	t.Run("outside a board town", func(t *testing.T) {
		h, _ := holdRig(t)
		h.moveTo(botclient.Point{X: 1_000_000})
		wantSold(t, "armed", h.whole(), 1, 5, 1)
	})
}

// underWay is a supply trip of h under way: it claims the one spot, stands on it and leaves for
// town for a demanded item found.
func underWay(t *testing.T, h *rig) *supplytrip.SupplyTrip {
	t.Helper()
	h.p.Spots = botclient.DefaultPersona().Spots
	h.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "s", Center: datapack.Point{X: 1000}, MinLevel: 14, MaxLevel: 16, MaximumNPCs: 3}}, 1)
	h.w.SetGround(splitNav(t).Engine)
	wk := walk.New(h.w, &fakeClock{now: t0}, nil, h.metrics, splitNav(t), walk.Hooks{})
	sp := spots.New(spots.Deps{World: h.w, Persona: h.p, Cfg: h.cfg, Walker: wk, Clock: &fakeClock{now: t0}})
	sp.Rule(at(time.Second))
	h.w.Apply(botclient.StopMove{ObjectID: h.w.Self.ObjectID, Pos: sp.Farm().At}, t0)
	for k := range 3 {
		sp.Rule(at(time.Duration(k+2) * time.Second))
	}
	if f := sp.Farm(); !f.Held || !f.Arrived {
		t.Fatalf("the spot is not reached: farm %+v (%s)", f, sp.Why())
	}
	// A Scroll of Escape to read, so the trip lasts.
	h.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 0x30000e14, TemplateID: 736, Count: 1}}}}, t0)
	trip := supplytrip.New(supplytrip.Deps{World: h.w, Persona: h.p, Cfg: h.cfg, Spots: sp})
	trip.Hooks().DemandFound = func() bool { return true }
	trip.Rule(at(10 * time.Second))
	if !trip.Active() {
		t.Fatal("the supply trip did not start")
	}
	return trip
}
