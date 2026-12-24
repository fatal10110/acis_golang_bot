package market

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// skin is the bot's junk stack: 10 animal skins, worth 5 to the merchant (half the
// reference price 10).
var skin = botclient.Item{ObjectID: 102, TemplateID: skinTpl, Count: 10, SubCategory: 5}

// newSaleRig is a rig with nothing to buy, selling on from one junk stack (SellAt 1),
// carrying items.
func newSaleRig(t *testing.T, items ...botclient.Item) *rig {
	t.Helper()
	return newRig(t, func(p *botclient.Persona) {
		p.Supply.Extra = nil
		p.Shop.SellAt = 1
	}, items...)
}

// skinWanted is owner's buy store window wanting 20 animal skins at price, filled with
// the bot's 10 skins (object 102), and thread it holds none of.
func skinWanted(owner, price int32) botclient.PrivateStoreListBuy {
	return botclient.PrivateStoreListBuy{OwnerID: owner, Items: []botclient.BuyStoreItem{
		{TemplateID: thread, Count: 0, ReferencePrice: 1, Price: 5, Wanted: 50},
		{ObjectID: skin.ObjectID, TemplateID: skinTpl, Count: 10, ReferencePrice: 10, Price: price, Wanted: 20},
	}}
}

// TestSaleToBuyStore peeks at a buy store in sight with an animal skin stack, worth 5 to
// the merchant: a store paying 70 % of the reference price gets the stack, with one request
// at the listed price and object id, and is left alone afterwards; one paying 40 % gets
// nothing; a stack the keep hook keeps is never sold.
func TestSaleToBuyStore(t *testing.T) {
	tests := []struct {
		name  string
		price int32
		keep  bool
		sold  []byte
	}{
		{
			name: "70 % of reference: sold to the store", price: 7,
			sold: botwire.EncodeRequestPrivateStoreSell(buyer, []botwire.SaleRow{{Object: skin.ObjectID, TemplateID: skinTpl, Count: 10, Price: 7}}),
		},
		{name: "40 % of reference: left to the merchant", price: 4},
		{name: "kept by the keep hook: never sold", price: 7, keep: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newSaleRig(t, adena(10000), skin)
			if tc.keep {
				r.p.Holds = func(_ *botclient.World, it botclient.Item) botclient.Hold {
					return botclient.Hold{Keep: it.TemplateID == skinTpl}
				}
			}
			r.store(buyer, 60, botclient.StoreTypeBuy)
			if tc.keep {
				// No junk, no peek; and a window that asks for the kept stack gets none of it.
				if _, ok := r.rule(at(time.Second)); ok || r.m.Active() {
					t.Fatal("a buy store in sight with nothing to sell: want no peek")
				}
				if rows := r.m.saleRows(skinWanted(buyer, tc.price)); len(rows) != 0 {
					t.Fatalf("saleRows = %v, want none of a kept stack", rows)
				}
				return
			}
			if a, ok := r.rule(at(time.Second)); !ok || a.Kind() != botclient.ActSelect {
				t.Fatalf("a buy store in sight: %v %v, want the peek's selection", a.Kind(), ok)
			}
			r.target(buyer, at(2*time.Second))
			if a, ok := r.rule(at(2 * time.Second)); !ok || a.Kind() != botclient.ActTalk {
				t.Fatalf("selected: %v %v, want the second click", a.Kind(), ok)
			}
			r.m.Event(skinWanted(buyer, tc.price))
			a, ok := r.rule(at(4 * time.Second))
			if tc.sold == nil {
				if ok || r.m.Active() || !r.m.cooled.Held(buyer, at(4*time.Second)) {
					t.Fatalf("nothing to sell: %v %v active %v, want the visit over and the owner cooling down", a.Kind(), ok, r.m.Active())
				}
			} else {
				if !ok || a.Kind() != botclient.ActStoreSell || !reflect.DeepEqual(a.Payload(), tc.sold) {
					t.Fatalf("list read: %v %v %x, want the sale %x", a.Kind(), ok, a.Payload(), tc.sold)
				}
				// The list again is no window the visit opened: no second request.
				r.m.Event(skinWanted(buyer, tc.price))
				if a, ok := r.rule(at(5 * time.Second)); !ok || a.Kind() != 0 {
					t.Fatalf("waiting for the deal: %v %v, want the turn held", a.Kind(), ok)
				}
				r.m.Event(botclient.InventoryUpdate{})
				if _, ok := r.rule(at(6 * time.Second)); ok || r.m.Active() || !r.m.cooled.Held(buyer, at(6*time.Second)) {
					t.Fatalf("sold: want the visit over and the owner cooling down")
				}
			}
			if want := at(time.Second + r.p.Market.PeekGap); !r.m.nextPeek.Equal(want) {
				t.Fatalf("nextPeek = %v, want %v", r.m.nextPeek, want)
			}
		})
	}
}

// TestSaleUnanswered ends a sale the server refused in silence (the owner short of adena,
// weight or slots) after ReplyWait, with no second request, and leaves the owner alone for
// Cooldown.
func TestSaleUnanswered(t *testing.T) {
	r := newSaleRig(t, adena(10000), skin)
	r.store(buyer, 60, botclient.StoreTypeBuy)
	r.rule(at(time.Second))
	r.target(buyer, at(2*time.Second))
	r.rule(at(2 * time.Second))
	r.m.Event(skinWanted(buyer, 7))
	if a, ok := r.rule(at(3 * time.Second)); !ok || a.Kind() != botclient.ActStoreSell {
		t.Fatalf("sell: %v %v", a.Kind(), ok)
	}
	if a, ok := r.rule(at(3*time.Second + ReplyWait - time.Millisecond)); !ok || a.Kind() != 0 {
		t.Fatalf("waiting for the deal: %v %v, want the turn held", a.Kind(), ok)
	}
	if _, ok := r.rule(at(3*time.Second + ReplyWait)); ok || r.m.Active() {
		t.Fatal("given up: want the visit over")
	}
	if until := at(3*time.Second + ReplyWait + r.p.Market.Cooldown); !r.m.cooled[buyer].Equal(until) {
		t.Fatalf("cooled = %v, want the owner left alone until %v", r.m.cooled, until)
	}
	if got := r.gaveUp(); len(got) != 1 || got[0] != "step=request reason=unanswered" {
		t.Fatalf("give-ups %v, want one unanswered request", got)
	}
}

// TestSaleBoard starts a sale from the market board: a buy store in sight whose listing
// wants the skins over the buy-back is visited with the peek gap still running, which it
// leaves alone; one paying under it, or cooling down, is not, nor peeked while its listing
// is known.
func TestSaleBoard(t *testing.T) {
	tests := []struct {
		name    string
		listing botclient.MarketListing
		cooled  bool
		want    bool
	}{
		{name: "wanted at 70 %: visited", listing: buyListing(buyer, skinTpl, 20, 7, 20), want: true},
		{name: "wanted at 40 %: not visited", listing: buyListing(buyer, skinTpl, 20, 4, 20)},
		{name: "no longer wanted: not visited", listing: buyListing(buyer, skinTpl, 20, 7, 0)},
		{name: "another template: not visited", listing: buyListing(buyer, thread, 20, 7, 20)},
		{name: "owner cooling down: not visited", listing: buyListing(buyer, skinTpl, 20, 7, 20), cooled: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newSaleRig(t, adena(10000), skin)
			r.p.Shop.SellAt = 5 // the shop errand stays out of it
			r.publish(60, false, tc.listing)
			peekAt := at(time.Minute)
			r.m.nextPeek = peekAt
			if tc.cooled {
				r.m.cooled[buyer] = at(time.Hour)
			}
			r.store(buyer, 60, botclient.StoreTypeBuy)
			if a, ok := r.rule(at(time.Second)); ok != tc.want || tc.want && a.Kind() != botclient.ActSelect {
				t.Fatalf("a listed buy store in sight: %v %v, want a visit %v", a.Kind(), ok, tc.want)
			}
			if !r.m.nextPeek.Equal(peekAt) {
				t.Fatalf("nextPeek = %v, want %v untouched", r.m.nextPeek, peekAt)
			}
			// Past the peek gap, a store the board lists is not peeked.
			if !tc.want && r.m.startSale(at(2*time.Minute)) {
				t.Fatal("startSale past the gap started a peek at a listed store")
			}
		})
	}
}

// TestSaleRows checks the sale built from a buy store window: only rows the server filled
// with a junk stack of the same template and enchant, over the buy-back, at the listed
// price, counts within the row, the stack and what the store still wants, the int32 total
// capped.
func TestSaleRows(t *testing.T) {
	threads := botclient.Item{ObjectID: 107, TemplateID: thread, Count: 30, SubCategory: 5}
	tests := []struct {
		name  string
		items []botclient.BuyStoreItem
		want  []botwire.SaleRow
	}{
		{name: "row holding nothing", items: []botclient.BuyStoreItem{{TemplateID: skinTpl, ReferencePrice: 10, Price: 7, Wanted: 20}}},
		{name: "not the bot's item", items: []botclient.BuyStoreItem{{ObjectID: 999, TemplateID: skinTpl, Count: 10, ReferencePrice: 10, Price: 7, Wanted: 20}}},
		{name: "template off", items: []botclient.BuyStoreItem{{ObjectID: skin.ObjectID, TemplateID: thread, Count: 10, ReferencePrice: 1, Price: 7, Wanted: 20}}},
		{name: "enchant off", items: []botclient.BuyStoreItem{{ObjectID: threads.ObjectID, TemplateID: thread, Enchant: 1, Count: 10, ReferencePrice: 1, Price: 7, Wanted: 20}}},
		{name: "at the buy-back", items: []botclient.BuyStoreItem{{ObjectID: skin.ObjectID, TemplateID: skinTpl, Count: 10, ReferencePrice: 10, Price: 5, Wanted: 20}}},
		{
			name:  "wanted under the stack",
			items: []botclient.BuyStoreItem{{ObjectID: skin.ObjectID, TemplateID: skinTpl, Count: 4, ReferencePrice: 10, Price: 6, Wanted: 4}},
			want:  []botwire.SaleRow{{Object: skin.ObjectID, TemplateID: skinTpl, Count: 4, Price: 6}},
		},
		{
			name: "two rows of one want share it and the stack",
			items: []botclient.BuyStoreItem{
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
			items: []botclient.BuyStoreItem{
				{ObjectID: threads.ObjectID, TemplateID: thread, Count: 25, ReferencePrice: 1, Price: 2, Wanted: 5},
				{ObjectID: threads.ObjectID, TemplateID: thread, Count: 25, ReferencePrice: 1, Price: 2, Wanted: 10},
			},
			want: []botwire.SaleRow{{Object: threads.ObjectID, TemplateID: thread, Count: 5, Price: 2}},
		},
		{
			name:  "total capped at the int32 limit",
			items: []botclient.BuyStoreItem{{ObjectID: skin.ObjectID, TemplateID: skinTpl, Count: 10, ReferencePrice: 10, Price: math.MaxInt32 / 4, Wanted: 10}},
			want:  []botwire.SaleRow{{Object: skin.ObjectID, TemplateID: skinTpl, Count: 4, Price: math.MaxInt32 / 4}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newSaleRig(t, skin, threads)
			if got := r.m.saleRows(botclient.PrivateStoreListBuy{OwnerID: buyer, Items: tc.items}); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("saleRows = %+v, want %+v", got, tc.want)
			}
		})
	}
}
