package botclient

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// buyerObj is the buy store owner of the sale tests.
const buyerObj = int32(0x10000060)

// buyStore is player id's buy store at x on the x axis.
func buyStore(id, x int32) CharInfo {
	return CharInfo{ObjectID: id, Name: "buyer", Pos: Point{X: x}, StoreType: storeTypeBuy}
}

// newSaleBrain is newShopBrain with nothing to buy, selling on from one
// junk stack (SellAt 1), reference prices 10 for the animal skin and 1 for
// thread, standing within marketArrive of a store at (600, 0), carrying
// items.
func newSaleBrain(t *testing.T, items ...Item) *Brain {
	t.Helper()
	b := newShopBrain(t, items...)
	p := &b.persona
	p.Shop.Restock, p.Shop.Soulshots, p.Shop.Spiritshots = nil, ShotStock{}, ShotStock{}
	p.Supply, p.Gear.Buy, p.Shop.SellAt = SupplyPolicy{}, false, 1
	b.cfg.Travel.prices = map[int32]int32{animalSkin: 10, thread: 1}
	b.world.Self.move = stopAt(Point{X: 520})
	return b
}

// skinWanted is owner's buy store window wanting 20 animal skins at
// price, filled with the bot's 10 skins (object 102), and thread it holds
// none of.
func skinWanted(owner, price int32) PrivateStoreListBuy {
	return PrivateStoreListBuy{OwnerID: owner, SellerAdena: 0, Items: []BuyStoreItem{
		{TemplateID: thread, Count: 0, ReferencePrice: 1, Price: 5, Wanted: 50},
		{ObjectID: skin.ObjectID, TemplateID: animalSkin, Count: 10, ReferencePrice: 10, Price: price, Wanted: 20},
	}}
}

// TestSaleToBuyStore peeks at a buy store in sight with an animal skin
// stack, worth 5 to the merchant (half its reference price 10): a store
// paying 70 % of the reference price gets the stack, with one request at
// the listed price and object id, and is left alone afterwards; one
// paying 40 % gets nothing and the shop errand sells the stack to the
// merchant; a stack the keep hook keeps is never sold.
func TestSaleToBuyStore(t *testing.T) {
	tests := []struct {
		name  string
		price int32
		keep  bool
		// sold is the sale's payload, nil for none.
		sold []byte
	}{
		{
			name: "70 % of reference: sold to the store", price: 7,
			sold: botwire.EncodeRequestPrivateStoreSell(buyerObj, []botwire.SaleRow{{Object: skin.ObjectID, TemplateID: animalSkin, Count: 10, Price: 7}}),
		},
		{name: "40 % of reference: left to the merchant", price: 4},
		{name: "kept by the keep hook: never sold", price: 7, keep: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newSaleBrain(t, skin, shirt)
			if tc.keep {
				b.persona.Holds = func(_ *World, it Item) Hold { return Hold{Keep: it.TemplateID == animalSkin} }
			}
			last := trainerStep{name: "list read: nothing sold", at: 4 * time.Second, events: []Event{skinWanted(buyerObj, tc.price)}, wantRule: "shop", wantKind: actMove}
			if tc.sold != nil {
				last.name, last.wantRule, last.wantKind, last.wantPayload = "list read: the skins sold", "market", actStoreSell, tc.sold
			}
			runTrainerSteps(t, b, []trainerStep{
				{name: "buy store in sight: peek, select", at: time.Second, events: []Event{buyStore(buyerObj, 600)}, wantRule: "market", wantKind: actSelect},
				{name: "second click opens the list", at: 2 * time.Second, events: []Event{MyTargetSelected{ObjectID: buyerObj}}, wantRule: "market", wantKind: actTalk},
				{name: "wait for the list", at: 3 * time.Second, wantRule: "market"},
				last,
			})
			if want := at(time.Second + b.persona.Market.PeekGap); !b.listings.nextPeek.Equal(want) {
				t.Fatalf("nextPeek = %v, want %v", b.listings.nextPeek, want)
			}
			if tc.sold == nil {
				if b.market.active() || !b.market.cooled.held(buyerObj, at(4*time.Second)) {
					t.Fatalf("visit %+v: want it over and the owner cooling down", b.market)
				}
				return
			}
			runTrainerSteps(t, b, []trainerStep{
				// The list again is no window the visit opened: no second
				// request.
				{name: "wait for the deal", at: 5 * time.Second, events: []Event{skinWanted(buyerObj, tc.price)}, wantRule: "market"},
			})
			sold := InventoryUpdate{Changes: []ItemChange{{State: ItemRemoved, Item: skin}, {State: ItemAdded, Item: adenaStack(70)}}}
			if err := b.handle([]Event{sold}, at(6*time.Second)); err != nil {
				t.Fatal(err)
			}
			if rule, a := b.decide(at(6 * time.Second)); rule == "market" || a.kind == actStoreSell || b.market.active() {
				t.Fatalf("decide = %q action %d, visit %+v: want the visit over", rule, a.kind, b.market)
			}
			if !b.market.cooled.held(buyerObj, at(6*time.Second)) {
				t.Fatalf("cooled = %v, want the owner cooling down", b.market.cooled)
			}
		})
	}
}

// TestSaleUnanswered ends a sale the server refused in silence (the
// owner short of adena, weight or slots) after marketReplyTimeout, with
// no second request, and leaves the owner alone for Cooldown.
func TestSaleUnanswered(t *testing.T) {
	b := newSaleBrain(t, skin)
	runTrainerSteps(t, b, []trainerStep{
		{name: "select", at: time.Second, events: []Event{buyStore(buyerObj, 600)}, wantRule: "market", wantKind: actSelect},
		{name: "open", at: 2 * time.Second, events: []Event{MyTargetSelected{ObjectID: buyerObj}}, wantRule: "market", wantKind: actTalk},
		{name: "sell", at: 3 * time.Second, events: []Event{skinWanted(buyerObj, 7)}, wantRule: "market", wantKind: actStoreSell},
		{name: "wait for the deal", at: 3*time.Second + marketReplyTimeout - time.Millisecond, wantRule: "market"},
		{name: "given up: the shop sells the skins", at: 3*time.Second + marketReplyTimeout, wantRule: "shop", wantKind: actMove},
	})
	if until := at(3*time.Second + marketReplyTimeout + b.persona.Market.Cooldown); !b.market.cooled[buyerObj].Equal(until) {
		t.Fatalf("cooled = %v, want the owner left alone until %v", b.market.cooled, until)
	}
}

// TestSaleBoard starts a sale from the market board: a buy store in sight
// whose listing wants the skins over the buy-back is visited with the peek
// gap still running, which it leaves alone; one paying under it, or
// cooling down, is not, nor peeked while its listing is known.
func TestSaleBoard(t *testing.T) {
	tests := []struct {
		name   string
		row    marketBuyRow
		cooled bool
		want   bool
	}{
		{name: "wanted at 70 %: visited", row: marketBuyRow{item: animalSkin, count: 20, price: 7, wanted: 20}, want: true},
		{name: "wanted at 40 %: not visited", row: marketBuyRow{item: animalSkin, count: 20, price: 4, wanted: 20}},
		{name: "no longer wanted: not visited", row: marketBuyRow{item: animalSkin, count: 20, price: 7}},
		{name: "another template: not visited", row: marketBuyRow{item: thread, count: 20, price: 7, wanted: 20}},
		{name: "owner cooling down: not visited", row: marketBuyRow{item: animalSkin, count: 20, price: 7, wanted: 20}, cooled: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newSaleBrain(t, skin)
			b.persona.Shop.SellAt = 5 // the shop errand stays out of it
			r := NewStoreRegistry([]Point{{}}, nil, 5, 150)
			claim, _ := r.claim(Point{X: 600}, false)
			if !r.publish(claim, marketListing{kind: storeBuy, owner: buyerObj, name: "buyer", buy: []marketBuyRow{tc.row}}, t0) {
				t.Fatal("publish refused")
			}
			b.cfg.Market = r
			peekAt := at(time.Minute)
			b.listings.nextPeek = peekAt
			if tc.cooled {
				b.market.cooled = map[int32]time.Time{buyerObj: at(time.Hour)}
			}
			want := trainerStep{name: "store in sight", at: time.Second, events: []Event{buyStore(buyerObj, 600)}}
			if tc.want {
				want.wantRule, want.wantKind = "market", actSelect
			}
			runTrainerSteps(t, b, []trainerStep{want})
			if !b.listings.nextPeek.Equal(peekAt) {
				t.Fatalf("nextPeek = %v, want %v untouched", b.listings.nextPeek, peekAt)
			}
			// Past the peek gap, a store the board lists is not peeked.
			if !tc.want && b.startSale(at(2*time.Minute)) {
				t.Fatalf("startSale past the gap started %+v, want no peek at a listed store", b.market)
			}
		})
	}
}

// TestSaleRows checks the sale built from a buy store window: only rows
// the server filled with a junk stack of the same template and enchant,
// over the buy-back, at the listed price, counts within the row, the stack
// and what the store still wants, the int32 total capped.
func TestSaleRows(t *testing.T) {
	threads := Item{ObjectID: 107, TemplateID: thread, Count: 30, SubCategory: 5}
	tests := []struct {
		name  string
		items []BuyStoreItem
		want  []botwire.SaleRow
	}{
		{name: "row holding nothing", items: []BuyStoreItem{{TemplateID: animalSkin, ReferencePrice: 10, Price: 7, Wanted: 20}}},
		{name: "not the bot's item", items: []BuyStoreItem{{ObjectID: 999, TemplateID: animalSkin, Count: 10, ReferencePrice: 10, Price: 7, Wanted: 20}}},
		{name: "template off", items: []BuyStoreItem{{ObjectID: skin.ObjectID, TemplateID: thread, Count: 10, ReferencePrice: 1, Price: 7, Wanted: 20}}},
		{name: "enchant off", items: []BuyStoreItem{{ObjectID: threads.ObjectID, TemplateID: thread, Enchant: 1, Count: 10, ReferencePrice: 1, Price: 7, Wanted: 20}}},
		{name: "at the buy-back", items: []BuyStoreItem{{ObjectID: skin.ObjectID, TemplateID: animalSkin, Count: 10, ReferencePrice: 10, Price: 5, Wanted: 20}}},
		{
			name:  "wanted under the stack",
			items: []BuyStoreItem{{ObjectID: skin.ObjectID, TemplateID: animalSkin, Count: 4, ReferencePrice: 10, Price: 6, Wanted: 4}},
			want:  []botwire.SaleRow{{Object: skin.ObjectID, TemplateID: animalSkin, Count: 4, Price: 6}},
		},
		{
			name: "two rows of one want share it and the stack",
			items: []BuyStoreItem{
				{ObjectID: threads.ObjectID, TemplateID: thread, Count: 25, ReferencePrice: 1, Price: 2, Wanted: 25},
				{ObjectID: threads.ObjectID, TemplateID: thread, Count: 25, ReferencePrice: 1, Price: 2, Wanted: 25},
				{ObjectID: threads.ObjectID, TemplateID: thread, Count: 25, ReferencePrice: 1, Price: 3, Wanted: 25},
			},
			want: []botwire.SaleRow{
				{Object: threads.ObjectID, TemplateID: thread, Count: 25, Price: 2},
				{Object: threads.ObjectID, TemplateID: thread, Count: 5, Price: 3},
			},
		},
		{
			name: "duplicate rows count against the first row's want",
			items: []BuyStoreItem{
				{ObjectID: threads.ObjectID, TemplateID: thread, Count: 25, ReferencePrice: 1, Price: 2, Wanted: 5},
				{ObjectID: threads.ObjectID, TemplateID: thread, Count: 25, ReferencePrice: 1, Price: 2, Wanted: 10},
			},
			want: []botwire.SaleRow{{Object: threads.ObjectID, TemplateID: thread, Count: 5, Price: 2}},
		},
		{
			name:  "total capped at the int32 limit",
			items: []BuyStoreItem{{ObjectID: skin.ObjectID, TemplateID: animalSkin, Count: 10, ReferencePrice: 10, Price: math.MaxInt32 / 4, Wanted: 10}},
			want:  []botwire.SaleRow{{Object: skin.ObjectID, TemplateID: animalSkin, Count: 4, Price: math.MaxInt32 / 4}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newSaleBrain(t, skin, threads)
			if got := b.saleRows(PrivateStoreListBuy{OwnerID: buyerObj, Items: tc.items}); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("saleRows = %+v, want %+v", got, tc.want)
			}
		})
	}
}
