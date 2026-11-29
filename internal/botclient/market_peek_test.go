package botclient

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Worn gear of the peek tests, with wornArtisan: the best of each slot
// merchant 30001 sells to a bot of Expertise D (gearShop), so no merchant
// piece beats it.
var (
	wornLeather = Item{ObjectID: 402, TemplateID: leatherShirt22, Count: 1, Equipped: true, BodySlot: partChest}
	wornGaiters = Item{ObjectID: 403, TemplateID: woodenGaiters, Count: 1, Equipped: true, BodySlot: partLegs}
	wornHelmet  = Item{ObjectID: 404, TemplateID: leatherHelmet, Count: 1, Equipped: true, BodySlot: partHead}
)

// mailPrice is what the stores of the peek tests list a Salamander Mail
// at: under 1.5 times its reference price, 429000.
const mailPrice = 500000

// newPeekBrain is newGearBrain for a bot of Expertise D wearing the best D
// gear merchant 30001 sells (the Destroyer of docs/crafter-market.md
// section 7.1, a grade lower), standing within marketArrive of a store at
// (600, 0), carrying adena and items. No merchant sells the Salamander
// Mail, a D-grade full armor that beats its shirt and gaiters.
func newPeekBrain(t *testing.T, adena int32, items ...Item) *Brain {
	t.Helper()
	carried := append([]Item{wornArtisan, wornLeather, wornGaiters, wornHelmet, adenaStack(adena)}, items...)
	b := newGearBrain(t, 1, carried...)
	b.world.Self.move = stopAt(Point{X: 520})
	return b
}

// mailList is owner's store window listing a Salamander Mail as object
// 901 at price.
func mailList(owner int32, price int32) PrivateStoreListSell {
	return PrivateStoreListSell{OwnerID: owner, BuyerAdena: 1000000, Items: []StoreItem{
		{ObjectID: 901, TemplateID: salamanderMail, Count: 1, Price: price, ReferencePrice: 429000},
	}}
}

// TestPeekBuysStoreGear walks the Destroyer-like bot through a peek: no
// merchant piece beats its gear, so it clicks the store in sight to read
// its list, caches the Salamander Mail listed under the cap, makes it its
// goal and buys it at the listed price.
func TestPeekBuysStoreGear(t *testing.T) {
	b := newPeekBrain(t, 1000000)
	if goal, _ := b.gearGoal(); len(goal) != 0 {
		t.Fatalf("gearGoal = %v before the peek, want none", goal)
	}
	runTrainerSteps(t, b, []trainerStep{
		{name: "store in sight: peek, select", at: time.Second, events: []Event{sellStore(sellerObj, 600)}, wantRule: "market", wantKind: actSelect},
		{name: "second click opens the list", at: 2 * time.Second, events: []Event{MyTargetSelected{ObjectID: sellerObj}}, wantRule: "market", wantKind: actTalk},
		{name: "wait for the list", at: 3 * time.Second, wantRule: "market"},
		{
			name: "list read: the mail bought at its listed price", at: 4 * time.Second, events: []Event{mailList(sellerObj, mailPrice)},
			wantRule: "market", wantKind: actStoreBuy,
			wantPayload: botwire.EncodeRequestPrivateStoreBuy(sellerObj, []storeRow{{Object: 901, Count: 1, Price: mailPrice}}),
		},
	})
	if got := b.marketPrice(salamanderMail); got != mailPrice {
		t.Fatalf("marketPrice = %d, want %d", got, mailPrice)
	}
	if goal, _ := b.gearGoal(); !slices.Equal(goal, []int32{salamanderMail}) {
		t.Fatalf("gearGoal = %v, want the mail", goal)
	}
	if want := at(time.Second + b.persona.Market.PeekGap); !b.listings.nextPeek.Equal(want) {
		t.Fatalf("nextPeek = %v, want %v", b.listings.nextPeek, want)
	}
}

// mithrilShirt is a C-grade light chest (aCis_datapack items 0300-0399)
// no merchant of the peek tests sells.
const mithrilShirt int32 = 397

// shirtPrice is what a store lists the Mithril Shirt at: under 1.5 times
// its reference price, 379000.
const shirtPrice = 450000

// TestPeekGrade reads a store list with a C-grade Mithril Shirt, a piece
// no merchant sells, under its cap: the grade filter applies to a market
// piece as to a merchant one, so an Expertise C bot wearing D gear makes
// it its goal and buys it at the listed price through the peek, while an
// Expertise D bot gets its market price but never a goal or a row.
func TestPeekGrade(t *testing.T) {
	shirtList := PrivateStoreListSell{OwnerID: sellerObj, BuyerAdena: 1000000, Items: []StoreItem{
		{ObjectID: 902, TemplateID: mithrilShirt, Count: 1, Price: shirtPrice, ReferencePrice: 379000},
	}}
	tests := []struct {
		name      string
		expertise int32
		wantBuy   bool
	}{
		{name: "Expertise D: priced, never wanted", expertise: 1},
		{name: "Expertise C: bought at the listed price", expertise: 2, wantBuy: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newPeekBrain(t, 1000000)
			if tc.expertise != 1 {
				b.world.Apply(SkillList{Skills: []KnownSkill{{ID: expertiseSkill, Level: tc.expertise, Passive: true}}}, t0)
			}
			tmpl := maps.Clone(gearTemplates)
			tmpl[mithrilShirt] = datapack.Item{ID: mithrilShirt, Type: "Armor", BodyPart: "chest", Kind: "LIGHT", Grade: 2, Price: 379000, Stats: datapack.Stats{PDef: 90}, Enchants: []string{"pDef"}}
			m := b.cfg.Travel
			m.gear, m.shopGear = indexGear(tmpl, m.cheapest)
			if goal, _ := b.gearGoal(); len(goal) != 0 {
				t.Fatalf("gearGoal = %v before the peek, want none", goal)
			}
			last := trainerStep{name: "list read: nothing bought", at: 4 * time.Second, events: []Event{shirtList}}
			if tc.wantBuy {
				last.name, last.wantRule, last.wantKind = "list read: the shirt bought at its listed price", "market", actStoreBuy
				last.wantPayload = botwire.EncodeRequestPrivateStoreBuy(sellerObj, []storeRow{{Object: 902, Count: 1, Price: shirtPrice}})
			}
			runTrainerSteps(t, b, []trainerStep{
				{name: "store in sight: peek, select", at: time.Second, events: []Event{sellStore(sellerObj, 600)}, wantRule: "market", wantKind: actSelect},
				{name: "second click opens the list", at: 2 * time.Second, events: []Event{MyTargetSelected{ObjectID: sellerObj}}, wantRule: "market", wantKind: actTalk},
				{name: "wait for the list", at: 3 * time.Second, wantRule: "market"},
				last,
			})
			if got := b.marketPrice(mithrilShirt); got != shirtPrice {
				t.Fatalf("marketPrice = %d, want %d", got, shirtPrice)
			}
			wantGoal := []int32(nil)
			if tc.wantBuy {
				wantGoal = []int32{mithrilShirt}
			}
			if goal, _ := b.gearGoal(); !slices.Equal(goal, wantGoal) {
				t.Fatalf("gearGoal = %v, want %v", goal, wantGoal)
			}
			if rows := b.marketRows(shirtList); len(rows) > 0 != tc.wantBuy {
				t.Fatalf("marketRows = %v, want rows %v", rows, tc.wantBuy)
			}
		})
	}
}

// TestPeekGap peeks at a second store only PeekGap after the first peek,
// though its owner was never visited.
func TestPeekGap(t *testing.T) {
	const second = sellerObj + 1
	b := newPeekBrain(t, 1000000)
	nothing := PrivateStoreListSell{OwnerID: sellerObj, BuyerAdena: 1000000, Items: []StoreItem{
		{ObjectID: 901, TemplateID: greaterPotion, Count: 5, Price: 300, ReferencePrice: 300},
	}}
	gap := b.persona.Market.PeekGap
	runTrainerSteps(t, b, []trainerStep{
		{name: "peek: select", at: time.Second, events: []Event{sellStore(sellerObj, 600)}, wantRule: "market", wantKind: actSelect},
		{name: "click", at: 2 * time.Second, events: []Event{MyTargetSelected{ObjectID: sellerObj}}, wantRule: "market", wantKind: actTalk},
	})
	if err := b.handle([]Event{nothing, sellStore(second, 600)}, at(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	if rule, _ := b.decide(at(3 * time.Second)); rule == "market" || b.market.active() {
		t.Fatalf("decide = %q, visit %+v: want the peek over, nothing to buy", rule, b.market)
	}
	for _, tc := range []struct {
		name string
		at   time.Duration
		want bool
	}{
		{name: "second store before PeekGap", at: time.Second + gap - time.Millisecond},
		{name: "second store at PeekGap", at: time.Second + gap, want: true},
	} {
		if got := b.startPeek(at(tc.at)); got != tc.want || got && b.market.v.obj != second {
			t.Fatalf("%s: startPeek = %v at %+v, want %v at the second store", tc.name, got, b.market.v, tc.want)
		}
	}
}

// TestPeekStart checks when a peek starts.
func TestPeekStart(t *testing.T) {
	tests := []struct {
		name  string
		adena int32
		items []Item
		setup func(b *Brain)
		want  bool
	}{
		{name: "store in sight", want: true},
		{name: "no Expertise", setup: func(b *Brain) { b.world.Apply(SkillList{}, t0) }},
		{name: "a merchant piece beats the worn one", setup: func(b *Brain) {
			b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemRemoved, Item: wornHelmet}}}, t0)
		}},
		{name: "no adena past the reserve", adena: 1000},
		{name: "within PeekGap", setup: func(b *Brain) { b.listings.nextPeek = at(time.Second + time.Millisecond) }},
		{name: "owner cooling down", setup: func(b *Brain) { b.market.cooled = map[int32]time.Time{sellerObj: at(time.Minute)} }},
		{name: "package store", setup: func(b *Brain) {
			info := sellStore(sellerObj, 600)
			info.StoreType = storeTypePackageSell
			b.world.Apply(info, t0)
		}},
		{name: "shop visit under way", setup: func(b *Brain) { b.shop.v = npcVisit{npcID: gearMerchant, at: Point{X: 5000}} }},
		{name: "PeekGap 0", setup: func(b *Brain) { b.persona.Market.PeekGap = 0 }},
		{name: "ListingTTL 0", setup: func(b *Brain) { b.persona.Market.ListingTTL = 0 }},
		{name: "store buying off", setup: func(b *Brain) { b.persona.Market.MaxOverReference = 0 }},
		{name: "gear buying off", setup: func(b *Brain) { b.persona.Gear.Buy = false }},
		{name: "no travel map", setup: func(b *Brain) { b.cfg.Travel = nil }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			adena := tc.adena
			if adena == 0 {
				adena = 1000000
			}
			b := newPeekBrain(t, adena, tc.items...)
			b.world.Apply(sellStore(sellerObj, 600), t0)
			if tc.setup != nil {
				tc.setup(b)
			}
			reg := metered(b)
			if got := b.startPeek(at(time.Second)); got != tc.want {
				t.Fatalf("startPeek = %v, want %v", got, tc.want)
			}
			if peeks := reg.Collect(at(time.Second)).MarketPeeks; peeks != map[bool]uint64{false: 0, true: 1}[tc.want] {
				t.Fatalf("market peeks %d, want one per started peek", peeks)
			}
		})
	}
}

// TestListingPrice checks the market price a read list gives: the
// cheapest row within the price cap of the live listings; none over the
// cap, from a package store, or with no listing.
func TestListingPrice(t *testing.T) {
	const second = sellerObj + 1
	tests := []struct {
		name  string
		lists []PrivateStoreListSell
		want  int64
	}{
		{name: "no listing"},
		{name: "under the cap", lists: []PrivateStoreListSell{mailList(sellerObj, mailPrice)}, want: mailPrice},
		{name: "at the cap", lists: []PrivateStoreListSell{mailList(sellerObj, 643500)}, want: 643500},
		{name: "over the cap: never wanted", lists: []PrivateStoreListSell{mailList(sellerObj, 643501)}},
		{name: "the cheaper store", lists: []PrivateStoreListSell{mailList(sellerObj, mailPrice), mailList(second, mailPrice-1)}, want: mailPrice - 1},
		{name: "a later read replaces the owner's", lists: []PrivateStoreListSell{mailList(sellerObj, mailPrice-1), mailList(sellerObj, mailPrice)}, want: mailPrice},
		{name: "package store", lists: []PrivateStoreListSell{func() PrivateStoreListSell {
			l := mailList(sellerObj, mailPrice)
			l.Packaged = true
			return l
		}()}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newPeekBrain(t, 1000000)
			for _, l := range tc.lists {
				b.readListing(l, t0)
			}
			if got := b.marketPrice(salamanderMail); got != tc.want {
				t.Fatalf("marketPrice = %d, want %d", got, tc.want)
			}
			wantGoal := []int32(nil)
			if tc.want > 0 {
				wantGoal = []int32{salamanderMail}
			}
			if goal, _ := b.gearGoal(); !slices.Equal(goal, wantGoal) {
				t.Fatalf("gearGoal = %v, want %v", goal, wantGoal)
			}
		})
	}
}

// TestStoreOnlyGoal keeps a goal only stores sell off the merchant paths:
// it starts no supply trip (gearPaid) and never enters the shop's rows
// (buyRows), while a merchant upgrade in another slot still does both.
func TestStoreOnlyGoal(t *testing.T) {
	window := BuyList{Money: 1000000, Items: []ShopItem{
		{TemplateID: salamanderMail, Price: 429000},
		{TemplateID: leatherHelmet, Price: 10200},
	}}
	tests := []struct {
		name     string
		helmet   bool // wears the helmet: no merchant upgrade
		wantPaid bool
		wantShop []int32
		wantRows []buyRow
	}{
		{name: "store-only goal", helmet: true},
		{
			name: "a merchant upgrade in another slot", wantPaid: true,
			wantShop: []int32{leatherHelmet}, wantRows: []buyRow{{Item: leatherHelmet, Count: 1}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newPeekBrain(t, 1000000)
			if !tc.helmet {
				b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemRemoved, Item: wornHelmet}}}, t0)
			}
			b.readListing(mailList(sellerObj, mailPrice), t0)
			if goal, _ := b.gearGoal(); !slices.Equal(goal, []int32{salamanderMail}) {
				t.Fatalf("gearGoal = %v, want the mail", goal)
			}
			if got := b.gearPaid(); got != tc.wantPaid {
				t.Fatalf("gearPaid = %v, want %v", got, tc.wantPaid)
			}
			if got := b.shopGoal(); !slices.Equal(got, tc.wantShop) {
				t.Fatalf("shopGoal = %v, want %v", got, tc.wantShop)
			}
			if got := b.buyRows(window); !slices.Equal(got, tc.wantRows) {
				t.Fatalf("buyRows = %v, want %v", got, tc.wantRows)
			}
		})
	}
}

// TestListingHold holds a goal a listing made for ListingTTL after the
// listing is gone, the store closing or the list growing stale, so a store
// opening and closing does not flip it; then the goal goes.
func TestListingHold(t *testing.T) {
	type step struct {
		at     time.Duration
		events []Event
		want   bool // the mail is the goal
	}
	ttl := defaultMarketPolicy().ListingTTL
	closed := sellStore(sellerObj, 600)
	closed.StoreType = 0
	tests := []struct {
		name  string
		steps []step
	}{
		{name: "the store closes", steps: []step{
			{at: time.Minute, events: []Event{closed}, want: true},
			{at: time.Minute + ttl - time.Millisecond, want: true},
			{at: time.Minute + ttl},
		}},
		{name: "the store closes and opens again", steps: []step{
			{at: time.Minute, events: []Event{closed}, want: true},
			{at: 2 * time.Minute, events: []Event{sellStore(sellerObj, 600)}, want: true},
			{at: time.Minute + ttl},
		}},
		{name: "the list grows stale out of sight", steps: []step{
			{at: time.Minute, events: []Event{DeleteObject{ObjectID: sellerObj}}, want: true},
			{at: ttl, want: true},
			{at: 2*ttl - time.Millisecond, want: true},
			{at: 2 * ttl},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newPeekBrain(t, 1000000)
			b.world.Apply(sellStore(sellerObj, 600), t0)
			b.readListing(mailList(sellerObj, mailPrice), t0)
			for _, st := range tc.steps {
				now := at(st.at)
				for _, ev := range st.events {
					b.world.Apply(ev, now)
				}
				b.listingsTick(now)
				goal, _ := b.gearGoal()
				if got := slices.Equal(goal, []int32{salamanderMail}); got != st.want {
					t.Fatalf("at %v: gearGoal = %v, want the mail %v", st.at, goal, st.want)
				}
			}
		})
	}
}
