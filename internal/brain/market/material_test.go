package market

import (
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	salesCat = int32(31075) // the Ivory Tower's merchant without a spawn
	catMob   = int32(20001)
)

// catSells adds the Sales Cat's buylist of items to dp, and a monster whose category of
// kind gives each of drops.
func catSells(dp *datapack.Datapack, kind datapack.DropKind, items, drops []int32) {
	list := datapack.BuyList{ID: 5720, NPCID: salesCat}
	for _, id := range items {
		list.Products = append(list.Products, datapack.Product{ItemID: id, Price: int32(dp.Prices[id])})
	}
	dp.BuyLists = append(dp.BuyLists, list)
	dp.NPCs[salesCat] = datapack.NPC{ID: salesCat, Type: "Merchant"}
	cat := datapack.DropCategory{Kind: kind, Chance: 100}
	for _, id := range drops {
		cat.Drops = append(cat.Drops, datapack.Drop{ItemID: id, Min: 1, Max: 1, Chance: 50})
	}
	if len(cat.Drops) > 0 {
		dp.NPCs[catMob] = datapack.NPC{ID: catMob, Type: "Monster", Drops: []datapack.DropCategory{cat}}
	}
}

// catRig is a rig whose datapack the Sales Cat's list and a monster's drops are added to.
func catRig(t *testing.T, kind datapack.DropKind, listed, dropped []int32, items ...botclient.Item) *rig {
	t.Helper()
	dp := datapackOf()
	catSells(dp, kind, listed, dropped)
	r := newRigDP(t, dp, func(p *botclient.Persona) {
		p.Supply.Extra = nil
		p.Shop.SellAt = 1
	}, items...)
	r.m.d.Now = func() time.Time { return t0 }
	return r
}

// TestSpecWantPiecesFoundOnly: a workshop wants a shortfall material that only the unspawned
// Sales Cat's list names when a monster gives it, as one no list names; never one a spawned
// merchant sells.
func TestSpecWantPiecesFoundOnly(t *testing.T) {
	tests := []struct {
		name    string
		item    int32
		kind    datapack.DropKind
		listed  bool
		dropped bool
		want    bool
	}{
		{name: "the Cat's list alone, a monster drops it", item: chainY, kind: datapack.DropKindDrop, listed: true, dropped: true, want: true},
		{name: "the Cat's list alone, a monster spoils it", item: chainY, kind: datapack.DropKindSpoil, listed: true, dropped: true, want: true},
		{name: "the Cat's list alone, no monster gives it", item: chainY, listed: true},
		{name: "a spawned merchant sells it too", item: chainX, kind: datapack.DropKindDrop, listed: true, dropped: true},
		{name: "the Cat's list alone, no recipe takes it", item: thread, kind: datapack.DropKindDrop, listed: true, dropped: true},
		{name: "no list names it", item: chainZ, want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var listed, dropped []int32
			if tc.listed {
				listed = []int32{tc.item}
			}
			if tc.dropped {
				dropped = []int32{tc.item}
			}
			r := catRig(t, tc.kind, listed, dropped, adena(100000))
			r.m.d.Hooks.HuntShortfall = func() map[int32]bool { return map[int32]bool{tc.item: true} }
			var got []int32
			for _, w := range r.m.wantPieces() {
				got = append(got, w.Item())
			}
			want := []int32(nil)
			if tc.want {
				want = []int32{tc.item}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("wants %v, want %v", got, want)
			}
		})
	}
}

// TestSpecWantPiecesFoundPart: a drive part only the Sales Cat's list names is wanted in its
// units when a monster gives it.
func TestSpecWantPiecesFoundPart(t *testing.T) {
	for _, dropped := range []bool{true, false} {
		r := partRig(t, []datapack.Ingredient{{ItemID: chainX, Count: 3}}, true, func(dp *datapack.Datapack) {
			var drops []int32
			if dropped {
				drops = []int32{wsPart}
			}
			catSells(dp, datapack.DropKindDrop, []int32{wsPart}, drops)
		})
		if got := partWant(r); (got > 1) != dropped || (got == 0) == dropped {
			t.Errorf("dropped %v: the part wanted in %d units, want its units only when a monster gives it", dropped, got)
		}
	}
}

// TestSpecSaleFoundOnlyLast: a town visit posts one sale, so the found-only materials come
// after every other item of a sale, whatever their ids.
func TestSpecSaleFoundOnlyLast(t *testing.T) {
	stack := func(obj, id int32) botclient.Item {
		return botclient.Item{ObjectID: obj, TemplateID: id, Count: 5, SubCategory: 5}
	}
	r := catRig(t, datapack.DropKindDrop, []int32{chainY}, []int32{chainY, chainZ}, stack(401, chainY), stack(402, chainZ), stack(403, thread))
	if got, want := r.m.saleItems(), []int32{thread, chainZ, chainY}; !slices.Equal(got, want) {
		t.Fatalf("saleItems = %v, want %v", got, want)
	}
}

// shopKeeps gives the rig's shop the market's keeps, as the brain's needs list does.
func (r *rig) shopKeeps() {
	list := &needs.List{}
	list.Add(needs.Provider{Keeps: func(id int32) bool { return r.m.Keeps(id) }})
	r.shop = shop.New(shop.Deps{World: r.w, Persona: r.p, Travel: r.tm, Meter: r.meter, Needs: list})
	r.rebuild()
	r.m.d.Now = func() time.Time { return t0 }
}

// TestSpecStoreTakesKeptMaterial: a material kept for a buyer, found-only or not, goes to a buy
// store that pays over the merchant when no town visit's customer sale can take it (#1674); the
// merchant gets neither.
func TestSpecStoreTakesKeptMaterial(t *testing.T) {
	found := botclient.Item{ObjectID: 401, TemplateID: chainY, Count: 5, SubCategory: 5}
	other := botclient.Item{ObjectID: 402, TemplateID: chainZ, Count: 5, SubCategory: 5}
	price := map[int32]int32{chainY: 160, chainZ: 320}
	for _, path := range []string{"peek", "listed in sight", "listed out of sight"} {
		for _, it := range []botclient.Item{found, other} {
			t.Run(path, func(t *testing.T) {
				r := catRig(t, datapack.DropKindDrop, []int32{chainY}, []int32{chainY, chainZ}, adena(10000), it)
				r.p.Shop.SellAt = 5 // the shop errand stays out of it
				r.shopKeeps()
				r.m.hunt.kept = map[int32]time.Time{it.TemplateID: t0}
				if junk := r.shop.Junk(); len(junk) != 0 {
					t.Fatalf("junk %v, want the kept item held from the merchant", junk)
				}
				if path != "peek" {
					r.publish(60, false, buyListing(buyer, it.TemplateID, 20, price[it.TemplateID], 20))
					r.m.nextPeek = at(time.Hour)
				}
				if path != "listed out of sight" {
					r.store(buyer, 60, botclient.StoreTypeBuy)
				}
				if !r.m.startSale(at(time.Second)) {
					t.Fatalf("item %d: no sale started", it.TemplateID)
				}
			})
		}
	}
	r := catRig(t, datapack.DropKindDrop, []int32{chainY}, []int32{chainY, chainZ}, found, other)
	r.shopKeeps()
	r.m.hunt.kept = map[int32]time.Time{chainY: t0, chainZ: t0}
	row := func(it botclient.Item) botclient.BuyStoreItem {
		return botclient.BuyStoreItem{ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count, ReferencePrice: price[it.TemplateID], Price: price[it.TemplateID], Wanted: 20}
	}
	got := r.m.saleRows(botclient.PrivateStoreListBuy{OwnerID: buyer, Items: []botclient.BuyStoreItem{row(found), row(other)}})
	want := []botwire.SaleRow{{Object: found.ObjectID, TemplateID: chainY, Count: 5, Price: price[chainY]}, {Object: other.ObjectID, TemplateID: chainZ, Count: 5, Price: price[chainZ]}}
	if !slices.Equal(got, want) {
		t.Fatalf("saleRows = %+v, want %+v", got, want)
	}
}

// TestSpecFoundOnlyNoTrip: finding a found-only material a workshop wants starts no sale trip
// and is not reported as found, so it ends no demand party; a scroll's find does both, and so
// does the find of a material no list names.
func TestSpecFoundOnlyNoTrip(t *testing.T) {
	const workshop = int32(0x10000e21)
	material := func(t *testing.T) (*rig, *botclient.StoreRegistry) {
		r := catRig(t, datapack.DropKindDrop, []int32{chainY}, []int32{chainY, chainZ}, adena(5000))
		r.cfg.Market = botclient.NewStoreRegistry([]Point{{}, {X: 100000}}, r.tm, 5, 150)
		r.m.d.Log = slog.New(slog.NewTextHandler(&r.log, nil))
		return r, r.cfg.Market
	}
	scroll := func(t *testing.T) (*rig, *botclient.StoreRegistry) { return scrollRig(t, adena(5000)) }
	tests := []struct {
		name string
		rig  func(*testing.T) (*rig, *botclient.StoreRegistry)
		item int32
		trip bool
	}{
		{name: "found-only material", rig: material, item: chainY},
		{name: "material no list names", rig: material, item: chainZ, trip: true},
		{name: "scroll", rig: scroll, item: scrollTop, trip: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, reg := tc.rig(t)
			var want botclient.WantPiece
			want.SetItem(tc.item)
			want.SetUnits(1)
			want.SetPrice(1500)
			reg.SetWants(workshop, []botclient.WantPiece{want})
			r.publishAt(workshopListing(workshop, 0), 0)
			r.m.DemandTick(at(time.Second))
			r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 901, TemplateID: tc.item, Count: 1}}}}, at(2*time.Second))
			r.m.DemandTick(at(10 * time.Second))
			if !strings.Contains(r.log.String(), "hunt: demand found") {
				t.Fatalf("no find:\n%s", r.log.String())
			}
			if got := r.m.DemandFound(); got != tc.trip {
				t.Errorf("DemandFound = %v, want %v", got, tc.trip)
			}
			var found []int32
			if tc.trip {
				found = []int32{tc.item}
			}
			var st botclient.Status
			r.m.DemandStatus(&st, at(10*time.Second))
			if !slices.Equal(st.Found, found) {
				t.Errorf("status Found = %v, want %v", st.Found, found)
			}
		})
	}
}
