package botclient

import (
	"cmp"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// otherOwner is a second store owner, out of a bot's sight.
const otherOwner = int32(0x10000061)

// boardRegistry is a store registry of a town at the origin and another at
// (100000, 0) whose board lists ls, the first under claim 1, each at its
// place or else at (boardStoreX, 0), out of a bot's sight at (520, 0).
func boardRegistry(t *testing.T, ls ...marketListing) *StoreRegistry {
	t.Helper()
	r := NewStoreRegistry([]Point{{}, {X: 100000}}, nil, 5, 150)
	for _, l := range ls {
		at := l.at
		if at == (Point{}) {
			at = Point{X: boardStoreX}
		}
		claim, ok := r.claim(at, l.kind == storeManufacture)
		if !ok || !r.publish(claim, l, t0) {
			t.Fatal("claim or publish refused")
		}
	}
	return r
}

// placed is l at x on the x axis.
func placed(l marketListing, x int32) marketListing {
	l.at = Point{X: x}
	return l
}

// skinBuyer is buyerObj's buy store listing wanting 20 animal skins at
// price.
func skinBuyer(owner, price int32) marketListing {
	return marketListing{kind: storeBuy, owner: owner, name: "buyer", buy: []marketBuyRow{{item: animalSkin, count: 20, price: price, wanted: 20}}}
}

// chainWorkshop is crafterObj's workshop listing listing recipes at the
// chain's fees, its crafter at Create Item 5 and 500 max MP.
func chainWorkshop(owner int32, recipes ...int32) marketListing {
	products := map[int32]int32{chainLow: chainA, chainMid: chainB, chainTop: salamanderMail}
	l := marketListing{kind: storeManufacture, owner: owner, name: "crafter", createItem: 5, maxMP: 500}
	for _, r := range recipes {
		l.craft = append(l.craft, marketCraftRow{recipe: r, product: products[r], fee: allChainFee[r]})
	}
	return l
}

// TestBoardWalkSale walks a bot carrying animal skins to the buy store the
// board lists out of its sight in its town, paying 70 % of their reference
// price, over the merchant's buy-back (#811): it walks to the listed
// place, ignores a list it did not open, clicks the owner once in sight
// and sells from the list its click opened with one request, no second
// one for the list again.
func TestBoardWalkSale(t *testing.T) {
	b := newSaleBrain(t, skin)
	b.persona.Shop.SellAt = 5 // the shop errand stays out of it
	b.cfg.Market = boardRegistry(t, skinBuyer(buyerObj, 7))
	runTrainerSteps(t, b, []trainerStep{
		{name: "listed out of sight: walk there", at: time.Second, wantRule: "market", wantKind: actMove, wantTo: Point{X: boardStoreX}, wantWithin: visitArrive},
	})
	if !b.market.buyer || b.market.v.at != (Point{X: boardStoreX}) {
		t.Fatalf("visit %+v, want a sale at the listed store", b.market)
	}
	sold := botwire.EncodeRequestPrivateStoreSell(buyerObj, []botwire.SaleRow{{Object: skin.ObjectID, TemplateID: animalSkin, Count: 10, Price: 7}})
	runTrainerSteps(t, b, []trainerStep{
		{
			name: "owner in sight, a list no click opened: select", at: 20 * time.Second, events: []Event{buyStore(buyerObj, boardStoreX), skinWanted(buyerObj, 7)},
			setup:    func(b *Brain) { b.world.Self.move = stopAt(Point{X: boardStoreX - 80}) },
			wantRule: "market", wantKind: actSelect,
		},
		{name: "second click opens the list", at: 21 * time.Second, events: []Event{MyTargetSelected{ObjectID: buyerObj}}, wantRule: "market", wantKind: actTalk},
		{name: "wait for the list", at: 22 * time.Second, wantRule: "market"},
		{name: "list read: the skins sold", at: 23 * time.Second, events: []Event{skinWanted(buyerObj, 7)}, wantRule: "market", wantKind: actStoreSell, wantPayload: sold},
		{name: "the list again: no second request", at: 24 * time.Second, events: []Event{skinWanted(buyerObj, 7)}, wantRule: "market"},
	})
}

// TestBoardWalkSaleStart checks which board buy store listings a sale
// walks to: only one in the town the bot stands in, out of sight, not its
// own, not cooling down, wanting a junk template over the merchant's
// buy-back; one in sight is visited where it stands; the nearer of a
// listing and a listed store in sight wins; a walk ends with the listing
// gone, the owner cooling down.
func TestBoardWalkSaleStart(t *testing.T) {
	tests := []struct {
		name    string
		l       marketListing
		more    []marketListing
		setup   func(b *Brain)
		want    bool
		wantObj int32
		wantAt  Point
	}{
		{name: "over the buy-back: walked to", l: skinBuyer(buyerObj, 7), want: true, wantAt: Point{X: boardStoreX}},
		{name: "at the buy-back: ignored", l: skinBuyer(buyerObj, 5)},
		{name: "no longer wanted", l: marketListing{kind: storeBuy, owner: buyerObj, buy: []marketBuyRow{{item: animalSkin, count: 20, price: 7}}}},
		{name: "another template", l: marketListing{kind: storeBuy, owner: buyerObj, buy: []marketBuyRow{{item: thread, count: 20, price: 7, wanted: 20}}}},
		{name: "the bot's own store", l: skinBuyer(selfID, 7)},
		{name: "owner cooling down", l: skinBuyer(buyerObj, 7), setup: func(b *Brain) {
			b.market.cooled = map[int32]time.Time{buyerObj: at(time.Hour)}
		}},
		{name: "bot in another town", l: skinBuyer(buyerObj, 7), setup: func(b *Brain) {
			b.world.Self.move = stopAt(Point{X: 100500})
		}},
		{name: "in sight: visited where it stands", l: skinBuyer(buyerObj, 7), setup: func(b *Brain) {
			b.world.Apply(buyStore(buyerObj, 600), t0)
		}, want: true},
		{
			name: "listed store in sight nearer than a listing: visited where it stands",
			l:    placed(skinBuyer(buyerObj, 7), 600), more: []marketListing{skinBuyer(otherOwner, 7)},
			setup: func(b *Brain) { b.world.Apply(buyStore(buyerObj, 600), t0) },
			want:  true,
		},
		{
			name: "listing nearer than a listed store in sight: walked to",
			l:    placed(skinBuyer(buyerObj, 7), 2900), more: []marketListing{skinBuyer(otherOwner, 7)},
			setup: func(b *Brain) { b.world.Apply(buyStore(buyerObj, 2900), t0) },
			want:  true, wantObj: otherOwner, wantAt: Point{X: boardStoreX},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newSaleBrain(t, skin)
			b.cfg.Market = boardRegistry(t, append([]marketListing{tc.l}, tc.more...)...)
			if tc.setup != nil {
				tc.setup(b)
			}
			now := at(time.Second)
			if got := b.startSale(now); got != tc.want {
				t.Fatalf("startSale = %v (visit %+v), want %v", got, b.market.v, tc.want)
			}
			wantObj := cmp.Or(tc.wantObj, buyerObj)
			if tc.want && (!b.market.buyer || b.market.v.obj != wantObj || b.market.v.at != tc.wantAt) {
				t.Fatalf("visit %+v, want a sale to %#x at %v", b.market, wantObj, tc.wantAt)
			}
			if !b.listings.nextPeek.IsZero() {
				t.Fatalf("nextPeek = %v, want no peek", b.listings.nextPeek)
			}
		})
	}
}

// TestBoardWalkOrder walks a customer carrying the chain's materials to
// the workshop the board lists out of its sight in its town (#817): it
// walks to the listed place, clicks the crafter once in sight, ignores a
// window its click did not open and sends its first order only after the
// window the click opened.
func TestBoardWalkOrder(t *testing.T) {
	b := newChainBrain(t, nil, carriedX, carriedY, carriedZ)
	b.cfg.Market = boardRegistry(t, chainWorkshop(crafterObj, chainLow, chainMid, chainTop))
	runTrainerSteps(t, b, []trainerStep{
		{name: "listed out of sight: walk there", at: time.Second, wantRule: "market", wantKind: actMove, wantTo: Point{X: boardStoreX}, wantWithin: visitArrive},
	})
	if b.chain.recipe != chainTop || !b.market.workshop || b.market.v.at != (Point{X: boardStoreX}) {
		t.Fatalf("chain recipe %d, visit %+v: want an order at the listed workshop", b.chain.recipe, b.market)
	}
	char := CharInfo{ObjectID: crafterObj, Name: "crafter", Pos: Point{X: boardStoreX}, StoreType: storeTypeManufacture}
	runTrainerSteps(t, b, []trainerStep{
		{
			name: "crafter in sight, a window no click opened: select", at: 20 * time.Second, events: []Event{char, workshopWindow(300)},
			setup:    func(b *Brain) { b.world.Self.move = stopAt(Point{X: boardStoreX - 80}) },
			wantRule: "market", wantKind: actSelect,
		},
		{name: "second click opens the window", at: 21 * time.Second, events: []Event{MyTargetSelected{ObjectID: crafterObj}}, wantRule: "market", wantKind: actTalk},
		{name: "wait for the window", at: 22 * time.Second, wantRule: "market"},
		{name: "window read: first order", at: 23 * time.Second, events: []Event{workshopWindow(300)}, wantRule: "market", wantKind: actOrder, wantPayload: orderOf(chainLow)},
	})
}

// TestBoardWalkOrderStart checks which board workshops an order walks to:
// only one in the town the bot stands in, out of sight, not cooling down,
// listing the chain's recipe; one in sight is visited where it stands; the
// nearer of a listing and a workshop in sight wins.
func TestBoardWalkOrderStart(t *testing.T) {
	all := chainWorkshop(crafterObj, chainLow, chainMid, chainTop)
	other := chainWorkshop(otherOwner, chainLow, chainMid, chainTop)
	tests := []struct {
		name    string
		l       marketListing
		more    []marketListing
		setup   func(b *Brain)
		want    bool
		wantObj int32
		wantAt  Point
	}{
		{name: "listing the recipe: walked to", l: all, want: true, wantAt: Point{X: boardStoreX}},
		{name: "owner cooling down", l: all, setup: func(b *Brain) {
			b.market.cooled = map[int32]time.Time{crafterObj: at(time.Hour)}
		}},
		{name: "bot in another town", l: all, setup: func(b *Brain) {
			b.world.Self.move = stopAt(Point{X: 100500})
		}},
		{name: "in sight: visited where it stands", l: all, setup: func(b *Brain) {
			b.world.Apply(workshopChar(), t0)
		}, want: true},
		{name: "not listing the recipe", l: all, setup: func(b *Brain) {
			if !b.cfg.Market.publish(1, chainWorkshop(crafterObj, chainLow), t0) {
				t.Fatal("publish refused")
			}
		}},
		{
			name: "workshop in sight nearer than a listing: visited where it stands",
			l:    placed(all, 600), more: []marketListing{other},
			setup: func(b *Brain) { b.world.Apply(workshopChar(), t0) },
			want:  true,
		},
		{
			name: "listing nearer than a workshop in sight: walked to",
			l:    placed(all, 2900), more: []marketListing{other},
			setup: func(b *Brain) {
				c := workshopChar()
				c.Pos = Point{X: 2900}
				b.world.Apply(c, t0)
			},
			want: true, wantObj: otherOwner, wantAt: Point{X: boardStoreX},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newChainBrain(t, nil, carriedX, carriedY, carriedZ)
			b.cfg.Market = boardRegistry(t, append([]marketListing{tc.l}, tc.more...)...)
			now := at(time.Second)
			b.planChain(now)
			if b.chain.recipe != chainTop {
				t.Fatalf("chain recipe = %d, want %d", b.chain.recipe, chainTop)
			}
			if tc.setup != nil {
				tc.setup(b)
			}
			if got := b.startOrder(now); got != tc.want {
				t.Fatalf("startOrder = %v (visit %+v), want %v", got, b.market.v, tc.want)
			}
			wantObj := cmp.Or(tc.wantObj, crafterObj)
			if tc.want && (!b.market.workshop || b.market.v.obj != wantObj || b.market.v.at != tc.wantAt) {
				t.Fatalf("visit %+v, want an order from %#x at %v", b.market, wantObj, tc.wantAt)
			}
		})
	}
}

// TestBoardWalkEnds ends a walk to a board buy store or workshop once its
// listing is gone from the board, the owner cooling down: walkListed reads
// the listing of the visit's kind.
func TestBoardWalkEnds(t *testing.T) {
	tests := []struct {
		name  string
		brain func(t *testing.T) *Brain
		owner int32
	}{
		{name: "buy store", owner: buyerObj, brain: func(t *testing.T) *Brain {
			b := newSaleBrain(t, skin)
			b.persona.Shop.SellAt = 5
			b.cfg.Market = boardRegistry(t, skinBuyer(buyerObj, 7))
			return b
		}},
		{name: "workshop", owner: crafterObj, brain: func(t *testing.T) *Brain {
			b := newChainBrain(t, nil, carriedX, carriedY, carriedZ)
			b.cfg.Market = boardRegistry(t, chainWorkshop(crafterObj, chainLow, chainMid, chainTop))
			return b
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := tc.brain(t)
			runTrainerSteps(t, b, []trainerStep{
				{name: "walk there", at: time.Second, wantRule: "market", wantKind: actMove},
			})
			if a, ok := b.ruleMarket(at(2 * time.Second)); !ok || a.kind != actMove && a.kind != 0 {
				t.Fatalf("ruleMarket = %+v, %v: want the walk going on", a, ok)
			}
			b.cfg.Market.leave(tc.owner)
			if a, ok := b.ruleMarket(at(time.Minute)); ok || b.market.active() {
				t.Fatalf("ruleMarket = %+v, %v, visit %+v: want it over", a, ok, b.market.v)
			}
			if !b.market.cooled.held(tc.owner, at(time.Minute)) {
				t.Fatal("owner not cooling down")
			}
		})
	}
}
