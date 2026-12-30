package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// storedObj is the warehouse's stack of skins.
const storedObj = int32(0x40000001)

// storedRig is a bot with adena and items in town 0, whose workshop listed there wants units
// skins at price, over a merchant's 5.
func storedRig(t *testing.T, units, price int32, items ...botclient.Item) (*tradeRig, *botclient.StoreRegistry) {
	t.Helper()
	reg := twoTowns()
	h := newTradeRig(t, reg, holder, append([]botclient.Item{adena(1000)}, items...)...)
	h.publishAt(workshopListing(visitShop, 0), 0)
	if units > 0 {
		skinsWanted(reg, visitShop, units, price)
	}
	return h, reg
}

// skinsWanted sets owner's want of units skins at price.
func skinsWanted(reg *botclient.StoreRegistry, owner, units, price int32) {
	var w botclient.WantPiece
	w.SetItem(skinTpl)
	w.SetUnits(units)
	w.SetPrice(int64(price))
	reg.SetWants(owner, []botclient.WantPiece{w})
}

// TestStoredTakeBack holds what a take-back asks of the private warehouse (#1596): of the
// wanted materials, the units the town's workshops still ask for, within load and slots.
func TestStoredTakeBack(t *testing.T) {
	stored := func(id, n int32) []botclient.WarehouseRow {
		return []botclient.WarehouseRow{{TemplateID: id, Count: n, Object: storedObj}}
	}
	carried := func(n int32) botclient.Item {
		return botclient.Item{ObjectID: 0x30000e12, TemplateID: skinTpl, Count: n}
	}
	tests := []struct {
		name   string
		units  int32
		price  int32
		stored []botclient.WarehouseRow
		items  []botclient.Item
		edit   func(*tradeRig, *botclient.StoreRegistry)
		want   int32
	}{
		{name: "the units wanted", units: 6, price: 100, stored: stored(skinTpl, 40), want: 6},
		{name: "no more than stored", units: 60, price: 100, stored: stored(skinTpl, 40), want: 40},
		{name: "less what is carried", units: 6, price: 100, stored: stored(skinTpl, 40), items: []botclient.Item{carried(2)}, want: 4},
		{name: "enough carried", units: 6, price: 100, stored: stored(skinTpl, 40), items: []botclient.Item{carried(6)}},
		{
			name: "less what another's post brings", units: 6, price: 100, stored: stored(skinTpl, 40), want: 2,
			edit: func(_ *tradeRig, reg *botclient.StoreRegistry) {
				reg.PostItemSaleUnits(holder+1, skinTpl, 0, []int32{visitShop}, 100, 4, time.Minute, t0)
			},
		},
		{name: "a price a merchant pays", units: 6, price: 5, stored: stored(skinTpl, 40)},
		{name: "no want", units: 0, price: 100, stored: stored(skinTpl, 40)},
		{
			name: "the workshop is in another town", units: 6, price: 100, stored: stored(skinTpl, 40),
			edit: func(h *tradeRig, _ *botclient.StoreRegistry) { h.moveTo(Point{X: 100000}) },
		},
		{
			name: "out of town", units: 6, price: 100, stored: stored(skinTpl, 40),
			edit: func(h *tradeRig, _ *botclient.StoreRegistry) { h.moveTo(Point{X: 50000}) },
		},
		{
			name: "no keep for a buyer", units: 6, price: 100, stored: stored(skinTpl, 40),
			edit: func(h *tradeRig, _ *botclient.StoreRegistry) {
				h.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
				h.cfg.Spots.SetDemand(botclient.DemandSettings{})
			},
		},
		{
			name: "a workshop served past its want takes nothing from another's", units: 2, price: 100, stored: stored(skinTpl, 40), want: 3,
			edit: func(h *tradeRig, reg *botclient.StoreRegistry) {
				other := workshopListing(visitShop+1, 0)
				other.SetName("other")
				h.publishAt(other, 500)
				skinsWanted(reg, visitShop+1, 3, 100)
				reg.PostItemSaleUnits(holder+1, skinTpl, 0, []int32{visitShop}, 100, 4, time.Minute, t0)
			},
		},
		{
			name: "the bot keeps it", units: 6, price: 100, stored: stored(skinTpl, 40),
			edit: func(h *tradeRig, _ *botclient.StoreRegistry) { h.p.Shop.Keep = []int32{skinTpl} },
		},
		{
			name: "equipment is no material", units: 0, price: 100, stored: stored(legs, 3),
			edit: func(_ *tradeRig, reg *botclient.StoreRegistry) {
				var w botclient.WantPiece
				w.SetItem(legs)
				w.SetUnits(1)
				w.SetPrice(9000)
				reg.SetWants(visitShop, []botclient.WantPiece{w})
			},
		},
		{
			name: "up to the half-speed band", units: 6, price: 100, stored: stored(skinTpl, 40), want: 2,
			edit: func(h *tradeRig, _ *botclient.StoreRegistry) { h.w.Self.Load, h.w.Self.MaxLoad = 663, 1000 },
		},
		{
			name: "already slowed", units: 6, price: 100, stored: stored(skinTpl, 40),
			edit: func(h *tradeRig, _ *botclient.StoreRegistry) { h.w.Self.Load, h.w.Self.MaxLoad = 700, 1000 },
		},
		{
			name: "no free slot", units: 6, price: 100, stored: stored(skinTpl, 40),
			edit: func(h *tradeRig, _ *botclient.StoreRegistry) { h.w.Self.InvLimit = 6 },
		},
		{
			name: "no slot needed for a stack carried", units: 6, price: 100, stored: stored(skinTpl, 40), items: []botclient.Item{carried(1)}, want: 5,
			edit: func(h *tradeRig, _ *botclient.StoreRegistry) { h.w.Self.InvLimit = 6 },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, reg := storedRig(t, tc.units, tc.price, tc.items...)
			if tc.edit != nil {
				tc.edit(h, reg)
			}
			var want []botclient.WarehouseRow
			if tc.want > 0 {
				want = stored(skinTpl, tc.want)
			}
			if got := h.m.TakeBack(tc.stored, t0); !slices.Equal(got, want) {
				t.Fatalf("TakeBack = %+v, want %+v", got, want)
			}
		})
	}
}

// TestStoredTakeBackSlots holds that two materials the bot carries none of take one free slot
// each: with one slot, one of them comes out.
func TestStoredTakeBackSlots(t *testing.T) {
	h, reg := storedRig(t, 0, 0)
	var skin, cord botclient.WantPiece
	skin.SetItem(skinTpl)
	skin.SetUnits(2)
	skin.SetPrice(100)
	cord.SetItem(thread)
	cord.SetUnits(2)
	cord.SetPrice(100)
	reg.SetWants(visitShop, []botclient.WantPiece{skin, cord})
	h.w.Self.InvLimit = 7 // one stack carried: one more below the full bag
	stored := []botclient.WarehouseRow{{TemplateID: skinTpl, Count: 9, Object: storedObj}, {TemplateID: thread, Count: 9, Object: storedObj + 1}}
	if got := h.m.TakeBack(stored, t0); len(got) != 1 || got[0].Count != 2 {
		t.Fatalf("TakeBack = %+v, want one material", got)
	}
}

// TestStoredWantedForSale holds what a deposit leaves carried: a material a workshop asks for
// over a merchant's price.
func TestStoredWantedForSale(t *testing.T) {
	tests := []struct {
		name  string
		item  int32
		units int32
		price int32
		edit  func(*tradeRig, *botclient.StoreRegistry)
		want  bool
	}{
		{name: "a wanted material", item: skinTpl, units: 6, price: 100, want: true},
		{name: "no want", item: skinTpl, price: 100},
		{name: "at a merchant's price", item: skinTpl, units: 6, price: 5},
		{name: "another item", item: thread, units: 6, price: 100},
		{
			name: "the bot's own want", item: skinTpl, price: 100,
			edit: func(h *tradeRig, reg *botclient.StoreRegistry) { skinsWanted(reg, h.w.Self.ObjectID, 6, 100) },
		},
		{
			name: "the bot demands it", item: skinTpl, units: 6, price: 100,
			edit: func(h *tradeRig, reg *botclient.StoreRegistry) { h.demands(reg, 100) },
		},
		{
			name: "no sale route", item: skinTpl, units: 6, price: 100,
			edit: func(h *tradeRig, _ *botclient.StoreRegistry) {
				h.p.Workshop.TownMax = 1
			},
		},
		{
			name: "no demand keep", item: skinTpl, units: 6, price: 100,
			edit: func(h *tradeRig, _ *botclient.StoreRegistry) {
				h.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
				h.cfg.Spots.SetDemand(botclient.DemandSettings{})
			},
		},
		{
			name: "equipment is no material", item: legs, price: 100,
			edit: func(_ *tradeRig, reg *botclient.StoreRegistry) {
				var w botclient.WantPiece
				w.SetItem(legs)
				w.SetUnits(1)
				w.SetPrice(9000)
				reg.SetWants(visitShop, []botclient.WantPiece{w})
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, reg := storedRig(t, tc.units, tc.price)
			if tc.edit != nil {
				tc.edit(h, reg)
			}
			if got := h.m.WantedForSale(tc.item, t0); got != tc.want {
				t.Fatalf("WantedForSale = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestStoredTookBack holds that a material taken back is kept from the shop, is no find of the
// hunt and lets the visit post its sale with no arrival, until the bot leaves the town.
func TestStoredTookBack(t *testing.T) {
	h, _ := storedRig(t, 6, 100)
	h.m.wantChecks(t0) // the hunt has seen none carried
	h.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 0x30000e12, TemplateID: skinTpl, Count: 6}}}}, t0)
	h.m.TookBack([]botclient.WarehouseRow{{TemplateID: skinTpl, Count: 6, Object: storedObj}}, t0)
	h.m.wantChecks(at(time.Second))
	if _, claimed := h.m.hunt.claims[skinTpl]; claimed || h.m.DemandFound() {
		t.Fatalf("a withdrawn material is a find: claims %v", h.m.hunt.claims)
	}
	if !h.m.Keeps(skinTpl) {
		t.Fatal("the withdrawn material is not kept from the shop")
	}
	if held := h.m.visitHolds(at(time.Second))[skinTpl]; held != 6 {
		t.Fatalf("visit holds %d skins, want 6", held)
	}
	h.moveTo(Point{X: 50000})
	if h.sale(at(time.Second)) != 0 {
		t.Fatal("a sale posted out of town")
	}
	h.moveTo(Point{})
	if got := h.sale(at(2 * time.Second)); got != 0 {
		t.Fatalf("post %d after leaving town with no arrival", got)
	}
	h.m.TookBack([]botclient.WarehouseRow{{TemplateID: skinTpl, Count: 6, Object: storedObj}}, t0)
	if got := h.sale(at(3 * time.Second)); got != skinTpl {
		t.Fatalf("post %d, want the skins", got)
	}
}
