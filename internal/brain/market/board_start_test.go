package market

import (
	"cmp"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// other is a second store owner, out of the bot's sight.
const other = int32(0x10000061)

// The town registry of the board tests: a town at the origin and another at (100000, 0).
func twoTowns() *botclient.StoreRegistry {
	return botclient.NewStoreRegistry([]Point{{}, {X: 100000}}, nil, 5, 150)
}

// workshopListing is owner's workshop listing listing recipes at the chain's fees, its
// crafter at Create Item createItem and 500 max MP.
func workshopListing(owner, createItem int32, recipes ...int32) botclient.MarketListing {
	products := map[int32]int32{chainLow: chainA, chainMid: chainB, chainTop: shirt}
	var rows []botclient.MarketCraftRow
	for _, id := range recipes {
		var row botclient.MarketCraftRow
		row.SetRecipe(id)
		row.SetProduct(products[id])
		row.SetFee(allChainFee[id])
		rows = append(rows, row)
	}
	var l botclient.MarketListing
	l.SetKind(botclient.StoreKindManufacture)
	l.SetOwner(owner)
	l.SetName("crafter")
	l.SetCreateItem(createItem)
	l.SetMaxMP(500)
	l.SetCraft(rows)
	return l
}

// newBoardChainRig is a rig carrying the chain's materials whose gear goal is the shirt,
// with the board of two towns listing the workshops, and the chain planned over them: no
// workshop is seen, so only the board knows one.
func newBoardChainRig(t *testing.T, listed ...placed) *rig {
	t.Helper()
	r := newRig(t, func(p *botclient.Persona) { p.Supply.Extra = nil }, adena(1000000), carriedX, carriedY, carriedZ)
	r.useGear()
	r.cfg.Market = twoTowns()
	r.publishAll(listed...)
	r.m.ChainTick(t0)
	return r
}

// publishAt puts l on the board at (x, 0).
func (r *rig) publishAt(l botclient.MarketListing, x int32) {
	r.t.Helper()
	claim, ok := r.cfg.Market.Claim(Point{X: x}, l.Kind() == botclient.StoreKindManufacture)
	if !ok || !r.cfg.Market.Publish(claim, l, t0) {
		r.t.Fatal("the board refused a listing")
	}
}

// skinBuy is owner's buy store listing wanting 20 animal skins at price.
func skinBuy(owner, price int32) botclient.MarketListing {
	return buyListing(owner, skinTpl, 20, price, 20)
}

// goTo moves the bot to (x, 0).
func (r *rig) goTo(x int32) {
	r.t.Helper()
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: x}, Fast: true}, t0)
}

// placed is a listing and where it stands on the board.
type placed struct {
	l botclient.MarketListing
	x int32
}

// publishAll puts the listings on the board at their places.
func (r *rig) publishAll(ls ...placed) {
	r.t.Helper()
	for _, p := range ls {
		r.publishAt(p.l, p.x)
	}
}

// TestBoardSaleStart checks which board buy stores a sale walks to: only one in the town
// the bot stands in, out of sight, not cooling down, wanting a junk stack over the
// buy-back; one in sight is visited where it stands, the nearer of a listing and a store in
// sight winning.
func TestBoardSaleStart(t *testing.T) {
	tests := []struct {
		name    string
		listed  []placed
		setup   func(r *rig)
		want    bool
		wantObj int32
		wantAt  Point
	}{
		{name: "over the buy-back: walked to", listed: []placed{{skinBuy(buyer, 7), 2000}}, want: true, wantAt: Point{X: 2000}},
		{name: "at the buy-back: ignored", listed: []placed{{skinBuy(buyer, 5), 2000}}},
		{name: "no longer wanted", listed: []placed{{buyListing(buyer, skinTpl, 20, 7, 0), 2000}}},
		{name: "another template", listed: []placed{{buyListing(buyer, thread, 20, 7, 20), 2000}}},
		{name: "the bot's own store", listed: []placed{{skinBuy(selfID, 7), 2000}}},
		{name: "owner cooling down", listed: []placed{{skinBuy(buyer, 7), 2000}}, setup: func(r *rig) { r.m.cooled[buyer] = at(time.Hour) }},
		{name: "bot in another town", listed: []placed{{skinBuy(buyer, 7), 2000}}, setup: func(r *rig) { r.goTo(100500) }},
		{
			name: "in sight: visited where it stands", listed: []placed{{skinBuy(buyer, 600), 600}},
			setup: func(r *rig) { r.store(buyer, 600, botclient.StoreTypeBuy) }, want: true,
		},
		{
			name: "listed store in sight nearer than a listing: visited where it stands", listed: []placed{{skinBuy(buyer, 7), 600}, {skinBuy(other, 7), 2000}},
			setup: func(r *rig) { r.store(buyer, 600, botclient.StoreTypeBuy) }, want: true,
		},
		{
			name: "listing nearer than a listed store in sight: walked to", listed: []placed{{skinBuy(buyer, 7), 2900}, {skinBuy(other, 7), 1000}},
			setup: func(r *rig) { r.store(buyer, 2900, botclient.StoreTypeBuy) }, want: true, wantObj: other, wantAt: Point{X: 1000},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newSaleRig(t, adena(10000), skin)
			r.p.Shop.SellAt = 5 // the shop errand stays out of it
			r.cfg.Market = twoTowns()
			r.publishAll(tc.listed...)
			if tc.setup != nil {
				tc.setup(r)
			}
			if got := r.m.startSale(at(time.Second)); got != tc.want {
				t.Fatalf("startSale = %v (visit %+v), want %v", got, r.m.v, tc.want)
			}
			if tc.want && (!r.m.v.buyer || r.m.v.obj != cmp.Or(tc.wantObj, buyer) || r.m.v.at != tc.wantAt) {
				t.Fatalf("visit %+v, want a sale to %#x at %v", r.m.v, cmp.Or(tc.wantObj, buyer), tc.wantAt)
			}
			if !r.m.nextPeek.IsZero() {
				t.Fatalf("nextPeek = %v, want no peek", r.m.nextPeek)
			}
		})
	}
}

// TestBoardOrderStart checks which board workshops an order walks to: only one in the town
// the bot stands in, out of sight, not cooling down, listing the chain's recipe; one in
// sight is visited where it stands; the nearer of a listing and a workshop in sight wins.
func TestBoardOrderStart(t *testing.T) {
	all := func(owner int32) botclient.MarketListing {
		return workshopListing(owner, 5, chainLow, chainMid, chainTop)
	}
	tests := []struct {
		name    string
		listed  []placed
		setup   func(r *rig)
		want    bool
		wantObj int32
		wantAt  Point
	}{
		{name: "listing the recipe: walked to", listed: []placed{{all(crafter), 2000}}, want: true, wantAt: Point{X: 2000}},
		{name: "owner cooling down", listed: []placed{{all(crafter), 2000}}, setup: func(r *rig) { r.m.cooled[crafter] = at(time.Hour) }},
		{name: "bot in another town", listed: []placed{{all(crafter), 2000}}, setup: func(r *rig) { r.goTo(100500) }},
		{
			name: "in sight: visited where it stands", listed: []placed{{all(crafter), 600}},
			setup: func(r *rig) {
				r.w.Apply(botclient.CharInfo{ObjectID: crafter, Name: "crafter", Pos: Point{X: 600}, StoreType: botclient.StoreTypeManufacture}, t0)
			}, want: true,
		},
		{
			name: "workshop in sight nearer than a listing: visited where it stands", listed: []placed{{all(crafter), 600}, {all(other), 2000}},
			setup: func(r *rig) {
				r.w.Apply(botclient.CharInfo{ObjectID: crafter, Name: "crafter", Pos: Point{X: 600}, StoreType: botclient.StoreTypeManufacture}, t0)
			}, want: true,
		},
		{
			name: "listing nearer than a workshop in sight: walked to", listed: []placed{{all(crafter), 2900}, {all(other), 1000}},
			setup: func(r *rig) {
				r.w.Apply(botclient.CharInfo{ObjectID: crafter, Name: "crafter", Pos: Point{X: 2900}, StoreType: botclient.StoreTypeManufacture}, t0)
			},
			want: true, wantObj: other, wantAt: Point{X: 1000},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newBoardChainRig(t, tc.listed...)
			if recipe, _ := r.m.ChainRecipe(); recipe != chainTop {
				t.Fatalf("chain recipe = %d, want %d", recipe, chainTop)
			}
			if tc.setup != nil {
				tc.setup(r)
			}
			if got := r.m.startOrder(at(time.Second)); got != tc.want {
				t.Fatalf("startOrder = %v (visit %+v), want %v", got, r.m.v, tc.want)
			}
			if tc.want && (!r.m.v.workshop || r.m.v.obj != cmp.Or(tc.wantObj, crafter) || r.m.v.at != tc.wantAt) {
				t.Fatalf("visit %+v, want an order from %#x at %v", r.m.v, cmp.Or(tc.wantObj, crafter), tc.wantAt)
			}
		})
	}
}

// TestBoardWorkshopCapable plans the chain at a board workshop only when its crafter's
// Create Item reaches the top recipe (level 2) and it lists every step.
func TestBoardWorkshopCapable(t *testing.T) {
	tests := []struct {
		name    string
		listing botclient.MarketListing
		want    bool
	}{
		{name: "Create Item 2 listing every step", listing: workshopListing(crafter, 2, chainLow, chainMid, chainTop), want: true},
		{name: "Create Item 1", listing: workshopListing(crafter, 1, chainLow, chainMid, chainTop)},
		{name: "missing the middle step", listing: workshopListing(crafter, 5, chainLow, chainTop)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newBoardChainRig(t, placed{tc.listing, 2000})
			recipe, _ := r.m.ChainRecipe()
			if got := recipe == chainTop; got != tc.want {
				t.Fatalf("chain recipe = %d, want capable %v", recipe, tc.want)
			}
			if got := r.m.startOrder(at(time.Second)); got != tc.want {
				t.Fatalf("startOrder = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestBoardWalkEnds ends a walk to a board buy store or workshop once its listing is gone
// from the board, the owner cooling down: the walk reads the listing of the visit's kind.
func TestBoardWalkEnds(t *testing.T) {
	tests := []struct {
		name  string
		rig   func(t *testing.T) *rig
		start func(r *rig) bool
		owner int32
	}{
		{name: "buy store", owner: buyer, start: func(r *rig) bool { return r.m.startSale(at(time.Second)) }, rig: func(t *testing.T) *rig {
			r := newSaleRig(t, adena(10000), skin)
			r.p.Shop.SellAt = 5
			r.cfg.Market = twoTowns()
			r.publishAt(skinBuy(buyer, 7), 2000)
			return r
		}},
		{name: "workshop", owner: crafter, start: func(r *rig) bool { return r.m.startOrder(at(time.Second)) }, rig: func(t *testing.T) *rig {
			return newBoardChainRig(t, placed{workshopListing(crafter, 5, chainLow, chainMid, chainTop), 2000})
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := tc.rig(t)
			if !tc.start(r) {
				t.Fatal("the visit did not start at the listing")
			}
			r.cfg.Market.Leave(tc.owner)
			if _, ok := r.m.Rule(at(time.Minute)); ok || r.m.Active() {
				t.Fatalf("a listing gone: visit running %v, want it over", r.m.Active())
			}
			if !r.m.cooled.Held(tc.owner, at(time.Minute)) {
				t.Fatal("the owner is not cooling down")
			}
			if got := r.gaveUp(); len(got) == 0 || got[len(got)-1] != "step=walk reason=lost" {
				t.Fatalf("give-ups %v, want the walk lost", got)
			}
		})
	}
}
