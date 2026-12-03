package botclient

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// boardStoreX is where the board's sell store of the trip tests stands:
// in the registry's town at the origin, out of the bot's sight.
const boardStoreX = 2500

// newBoardTripBrain is newPeekBrain standing in the town of a store
// registry whose board lists owner's sell store at (boardStoreX, 0) with
// rows; the travel map holds the Salamander Mail's reference price, which
// caps a board row.
func newBoardTripBrain(t *testing.T, owner int32, rows ...marketSellRow) *Brain {
	t.Helper()
	b := newPeekBrain(t, 1000000)
	b.cfg.Travel.prices = map[int32]int32{salamanderMail: 429000}
	r := NewStoreRegistry([]Point{{}, {X: 100000}}, nil, 5, 150)
	claim, _ := r.claim(Point{X: boardStoreX}, false)
	if !r.publish(claim, marketListing{kind: storeSell, owner: owner, name: "seller", sell: rows}, t0) {
		t.Fatal("publish refused")
	}
	b.cfg.Market = r
	return b
}

// TestMarketBoardTrip walks a customer standing in town to the sell store
// the board lists there out of its sight: the listing prices the
// Salamander Mail no merchant sells, which makes it the gear goal without a
// peek; the bot walks to the listed place, clicks the owner once in sight
// and buys the mail at the listed price.
func TestMarketBoardTrip(t *testing.T) {
	b := newBoardTripBrain(t, sellerObj, marketSellRow{item: salamanderMail, count: 1, price: mailPrice})
	runTrainerSteps(t, b, []trainerStep{
		{name: "listed out of sight: walk there", at: time.Second, wantRule: "market", wantKind: actMove, wantTo: Point{X: boardStoreX}, wantWithin: visitArrive},
	})
	if got := b.marketPrice(salamanderMail); got != mailPrice {
		t.Fatalf("marketPrice = %d, want %d from the board", got, mailPrice)
	}
	if goal, _ := b.gearGoal(); !slices.Equal(goal, []int32{salamanderMail}) {
		t.Fatalf("gearGoal = %v, want the mail the board lists", goal)
	}
	if !b.market.active() || b.market.v.at != (Point{X: boardStoreX}) {
		t.Fatalf("visit %+v, want one to the listed store", b.market.v)
	}
	runTrainerSteps(t, b, []trainerStep{
		{
			name: "owner in sight, bot in range: select", at: 20 * time.Second, events: []Event{sellStore(sellerObj, boardStoreX)},
			setup:    func(b *Brain) { b.world.Self.move = stopAt(Point{X: boardStoreX - 80}) },
			wantRule: "market", wantKind: actSelect,
		},
		{name: "second click opens the list", at: 21 * time.Second, events: []Event{MyTargetSelected{ObjectID: sellerObj}}, wantRule: "market", wantKind: actTalk},
		{name: "wait for the list", at: 22 * time.Second, wantRule: "market"},
		{
			name: "list read: the mail bought at its listed price", at: 23 * time.Second, events: []Event{mailList(sellerObj, mailPrice)},
			wantRule: "market", wantKind: actStoreBuy,
			wantPayload: botwire.EncodeRequestPrivateStoreBuy(sellerObj, []storeRow{{Object: 901, Count: 1, Price: mailPrice}}),
		},
	})
	if !b.listings.nextPeek.IsZero() {
		t.Fatalf("nextPeek = %v, want no peek", b.listings.nextPeek)
	}
}

// TestMarketBoardTripEnds ends the walk to a listed store once its listing
// is gone from the board, and once the bot stands at the listed place with
// the owner still out of sight; either way the owner cools down.
func TestMarketBoardTripEnds(t *testing.T) {
	tests := []struct {
		name  string
		setup func(b *Brain)
	}{
		{name: "listing gone", setup: func(b *Brain) { b.cfg.Market.leave(sellerObj) }},
		{name: "at the place, nobody there", setup: func(b *Brain) {
			b.world.Self.move = stopAt(Point{X: boardStoreX})
			b.appearedAt = t0
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newBoardTripBrain(t, sellerObj, marketSellRow{item: salamanderMail, count: 1, price: mailPrice})
			runTrainerSteps(t, b, []trainerStep{
				{name: "walk there", at: time.Second, wantRule: "market", wantKind: actMove},
			})
			tc.setup(b)
			if a, ok := b.ruleMarket(at(time.Minute)); ok || b.market.active() {
				t.Fatalf("ruleMarket = %+v, %v, visit %+v: want it over", a, ok, b.market.v)
			}
			if !b.market.cooled.held(sellerObj, at(time.Minute)) {
				t.Fatal("owner not cooling down")
			}
		})
	}
}

// TestMarketBoardStart checks which board listings a visit starts at: only
// a sell store in the town the bot stands in, out of sight, not its own,
// not cooling down, with a row a want buys under its cap and within the
// adena past the floor; a store in sight the board lists is visited, and
// peeked at, only when its listing has such a row.
func TestMarketBoardStart(t *testing.T) {
	mail := marketSellRow{item: salamanderMail, count: 1, price: mailPrice}
	tests := []struct {
		name   string
		owner  int32
		rows   []marketSellRow
		setup  func(b *Brain)
		want   bool
		wantAt Point
	}{
		{name: "listed in town: walked to", owner: sellerObj, rows: []marketSellRow{mail}, want: true, wantAt: Point{X: boardStoreX}},
		{name: "over the cap", owner: sellerObj, rows: []marketSellRow{{item: salamanderMail, count: 1, price: 429000*3/2 + 1}}},
		{name: "another template", owner: sellerObj, rows: []marketSellRow{{item: lesserHealingPotion, count: 5, price: 10}}},
		{name: "the bot's own store", owner: selfID, rows: []marketSellRow{mail}},
		{name: "owner cooling down", owner: sellerObj, rows: []marketSellRow{mail}, setup: func(b *Brain) {
			b.market.cooled = map[int32]time.Time{sellerObj: at(time.Hour)}
		}},
		{name: "bot out of town", owner: sellerObj, rows: []marketSellRow{mail}, setup: func(b *Brain) {
			b.world.Self.move = stopAt(Point{X: 50000})
		}},
		{name: "bot in another town", owner: sellerObj, rows: []marketSellRow{mail}, setup: func(b *Brain) {
			b.world.Self.move = stopAt(Point{X: 100500})
		}},
		{name: "in sight, listing wanted: visited where it stands", owner: sellerObj, rows: []marketSellRow{mail}, setup: func(b *Brain) {
			b.world.Apply(sellStore(sellerObj, 600), t0)
		}, want: true},
		{name: "in sight, listing unwanted: neither visited nor peeked", owner: sellerObj, rows: []marketSellRow{{item: lesserHealingPotion, count: 5, price: 10}}, setup: func(b *Brain) {
			b.world.Apply(sellStore(sellerObj, 600), t0)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newBoardTripBrain(t, tc.owner, tc.rows...)
			if tc.setup != nil {
				tc.setup(b)
			}
			now := at(time.Second)
			if got := b.startMarket(now); got != tc.want {
				t.Fatalf("startMarket = %v (visit %+v), want %v", got, b.market.v, tc.want)
			}
			if tc.want && b.market.v.at != tc.wantAt {
				t.Fatalf("visit at %v, want %v", b.market.v.at, tc.wantAt)
			}
			if !tc.want && b.startPeek(now) {
				t.Fatalf("startPeek started %+v, want no peek at a listed store", b.market.v)
			}
		})
	}
}

// TestBoardListingsCache takes the board's sell listings into the listing
// cache on a version move, ends a listing the board drops with its price
// held for ListingTTL, and never ends a board listing on the TTL alone.
func TestBoardListingsCache(t *testing.T) {
	b := newBoardTripBrain(t, sellerObj, marketSellRow{item: salamanderMail, count: 1, price: mailPrice})
	b.readBoard(t0)
	if l, ok := b.listings.listings[sellerObj]; !ok || !l.board || b.marketPrice(salamanderMail) != mailPrice {
		t.Fatalf("listings %+v, price %d: want the board's", b.listings.listings, b.marketPrice(salamanderMail))
	}
	ttl := b.persona.Market.ListingTTL
	b.listingsTick(at(ttl + time.Second))
	if _, ok := b.listings.listings[sellerObj]; !ok {
		t.Fatal("board listing ended on the TTL")
	}
	b.cfg.Market.leave(sellerObj)
	b.readBoard(at(ttl + 2*time.Second))
	if _, ok := b.listings.listings[sellerObj]; ok {
		t.Fatal("board listing kept after the board dropped it")
	}
	if got := b.marketPrice(salamanderMail); got != mailPrice {
		t.Fatalf("marketPrice = %d after the listing went, want %d held", got, mailPrice)
	}
}

// TestWorkshopWants plans a workshop's own buys: the learned sword's
// missing ore against what it stores, the helm's scroll (its recipe not
// learned) at most at the target's value; nothing before the warehouse was
// looked at. A store window then sells it the ore at most at its reference
// price and the scroll at most at that value, never MaxOverReference.
func TestWorkshopWants(t *testing.T) {
	newBrain := func(known bool) *Brain {
		b := newWorkshopBrain(t, time.Hour, time.Hour, adenaStack(1000000))
		b.world.Recipes.Dwarven = []int32{wsSwordRcp}
		b.wh.private = WarehouseStatus{Known: known, Contents: []WarehouseItem{{ObjectID: 700, TemplateID: wsOre, Count: 1}}}
		return b
	}
	unlooked := newBrain(false)
	unlooked.planWorkshopWants(t0)
	if got := unlooked.workshopWants(); len(got) != 0 {
		t.Fatalf("workshopWants = %+v before the look, want none", got)
	}
	b := newBrain(true)
	b.planWorkshopWants(t0)
	want := []want{
		{buyRow: buyRow{Item: wsOre, Count: 1}, tier: tierWorkshop},
		{buyRow: buyRow{Item: wsHelmScroll, Count: 1}, tier: tierWorkshop, most: 3000},
	}
	if got := b.workshopWants(); !slices.Equal(got, want) {
		t.Fatalf("workshopWants = %+v, want %+v", got, want)
	}
	// Planned again only after workshopBuysGap.
	b.wh.private.Contents = nil
	if b.planWorkshopWants(at(time.Second)); b.ws.buys.lacks[0].Count != 1 {
		t.Fatalf("lacks %+v planned again within the gap", b.ws.buys.lacks)
	}
	tests := []struct {
		name  string
		items []StoreItem
		want  []storeRow
	}{
		{
			name: "ore at its reference price, scroll at the target's value",
			items: []StoreItem{
				{ObjectID: 1, TemplateID: wsOre, Count: 5, Price: 10, ReferencePrice: 10},
				{ObjectID: 2, TemplateID: wsHelmScroll, Count: 1, Price: 3000},
			},
			want: []storeRow{{Object: 1, Count: 1, Price: 10}, {Object: 2, Count: 1, Price: 3000}},
		},
		{
			name: "over either: nothing",
			items: []StoreItem{
				{ObjectID: 1, TemplateID: wsOre, Count: 5, Price: 11, ReferencePrice: 10},
				{ObjectID: 2, TemplateID: wsHelmScroll, Count: 1, Price: 3001, ReferencePrice: 2500},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := b.marketRows(PrivateStoreListSell{OwnerID: sellerObj, BuyerAdena: 1000000, Items: tc.items})
			if !slices.Equal(got, tc.want) {
				t.Fatalf("marketRows = %+v, want %+v", got, tc.want)
			}
		})
	}
	// The ore bought: wanted no more.
	b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: Item{ObjectID: 960, TemplateID: wsOre, Count: 1, SubCategory: 5}}}}, t0)
	if got := b.workshopWants(); !slices.Equal(got, want[1:]) {
		t.Fatalf("workshopWants = %+v after the ore came, want %+v", got, want[1:])
	}

	// Room for one recipe on the dwarven page, two unlearned dwarven
	// targets (helm, shield): one scroll, the better target's.
	room := newBrain(true)
	room.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: 5}
	room.world.Self.StorageLimits.DwarfRecipe = 2
	room.planWorkshopWants(t0)
	if got := room.ws.buys.scrolls; len(got) != 1 || got[0].Item != wsShieldScroll {
		t.Fatalf("scrolls = %+v with room for one, want the shield's %d alone", got, wsShieldScroll)
	}
}

// TestDemandReachesWorkshop publishes a customer's gear goal, the mail the
// board prices, to the board's demand with the most it pays, once per
// demandGap and only on a change; a workshop sharing the board then ranks
// the mail first among its targets; the customer's stop takes it off.
func TestDemandReachesWorkshop(t *testing.T) {
	c := newBoardTripBrain(t, sellerObj, marketSellRow{item: salamanderMail, count: 1, price: mailPrice})
	r := c.cfg.Market
	c.readBoard(t0)
	c.publishDemand(t0)
	want := []marketDemand{{customer: selfID, demandPiece: demandPiece{item: salamanderMail, most: 429000 * 3 / 2, pays: 429000 * 3 / 2, units: 1}}}
	if v := boardView(t, r, t0); !slices.Equal(v.demand, want) {
		t.Fatalf("demand = %+v, want %+v", v.demand, want)
	}
	plans, version := c.gear.plans, r.boardVersion(t0)
	c.publishDemand(at(demandGap - time.Second))
	if c.gear.plans != plans {
		t.Fatal("demand computed again within demandGap")
	}
	c.publishDemand(at(demandGap))
	if r.boardVersion(t0) != version {
		t.Fatal("an unchanged demand moved the board")
	}

	w := newWorkshopBrain(t, time.Hour, time.Hour)
	m := w.cfg.Travel
	m.recipes = maps.Clone(m.recipes)
	m.recipes[wsMailRcp] = datapack.Recipe{
		ID: wsMailRcp, ScrollID: wsMailRcp + 10, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 1}}, Product: datapack.Ingredient{ItemID: salamanderMail, Count: 1},
	}
	m.gear[salamanderMail] = gearItem{}
	m.prices[salamanderMail] = 4000
	w.world.Recipes.Dwarven = append(w.world.Recipes.Dwarven, wsMailRcp)
	w.cfg.Market = r
	first := func() int32 {
		w.readBoard(t0)
		return craftplan.Targets(w.workshopInput(nil, nil), w.workshopGear())[0].Product
	}
	w.cfg.Market = nil
	if got := first(); got != wsSword {
		t.Fatalf("first target %d without demand, want the sword %d", got, wsSword)
	}
	w.cfg.Market = r
	if got := first(); got != salamanderMail {
		t.Fatalf("first target %d with the customer's demand, want the mail %d", got, salamanderMail)
	}
	c.leaveMarket()
	if v := boardView(t, r, t0); len(v.demand) != 0 || c.demand.sent != nil {
		t.Fatalf("demand %+v, sent %+v after the stop, want none", v.demand, c.demand.sent)
	}
}

// wsMailRcp is a recipe of the Salamander Mail added to the workshop
// fixture by TestDemandReachesWorkshop.
const wsMailRcp int32 = 9124
