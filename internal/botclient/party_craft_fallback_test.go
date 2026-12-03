package botclient

import (
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The crafting fallback's carried stacks (#1020): the member's ore and gem,
// both ingredients of the workshop fixture's recipes.
const (
	cfOre int32 = 0x30000041
	cfGem int32 = 0x30000042
)

// cfFailedGive has member b, carrying ore and gem gained in a party of
// workshop to, run out of time on its direct hand-over (rule "craftgive")
// at now, its whole owed set still carried.
func cfFailedGive(t *testing.T, b *Brain, to int32, now time.Time) {
	t.Helper()
	c := &b.ploot
	c.to, c.owed, c.until = to, map[int32]int32{wsOre: 5, wsGem: 2}, now
	if _, ok := b.ruleCraftGive(now); ok || c.to != 0 {
		t.Fatalf("craftgive still running: to %d", c.to)
	}
}

// TestCraftAsideKeeps checks that a party hand-over that does not settle
// (#1020) keeps the owed crafting items aside: no shop visit sells them and
// no half-speed stash deposits them, which both took them before; one that
// ends with nothing left keeps nothing; the keep ends past craftAsideWait
// or craftAsidePosts posts, but never while its board hand-over is live.
func TestCraftAsideKeeps(t *testing.T) {
	newMember := func(t *testing.T) *Brain {
		b, _ := newTestBrain(t, lootPersona())
		b.cfg.Ground = NewGroundClaims()
		b.cfg.Travel = &TravelMap{recipes: wsRecipes, weights: map[int32]int32{wsOre: 10, wsGem: 10}}
		b.world.Apply(ItemList{Items: []Item{lootStack(cfOre, wsOre, 5), lootStack(cfGem, wsGem, 2)}}, t0)
		return b
	}
	sold := func(b *Brain) (junk, stash map[int32]bool) {
		junk, stash = map[int32]bool{}, map[int32]bool{}
		for _, it := range b.junk() {
			junk[it.TemplateID] = true
		}
		w := b.worn()
		for _, it := range b.world.Inventory.Items {
			stash[it.TemplateID] = b.stashes(it, &w)
		}
		return junk, stash
	}

	b := newMember(t)
	if junk, stash := sold(b); !junk[wsOre] || !junk[wsGem] || !stash[wsOre] || !stash[wsGem] {
		t.Fatalf("control: junk %v stash %v, want both items sold and stashed with no keep", junk, stash)
	}
	cfFailedGive(t, b, pcID, at(time.Minute))
	if c := &b.ploot; c.asideTo != pcID || !maps.Equal(c.aside, map[int32]int32{wsOre: 5, wsGem: 2}) {
		t.Fatalf("aside %v for %d, want the owed items for the workshop", c.aside, c.asideTo)
	}
	if junk, stash := sold(b); junk[wsOre] || junk[wsGem] || stash[wsOre] || stash[wsGem] {
		t.Fatalf("junk %v stash %v, want the kept items neither sold nor stashed", junk, stash)
	}

	// The keep holds within craftAsideWait, ends past it.
	b.keeperTick(at(time.Minute + craftAsideWait - time.Second))
	if b.ploot.asideTo == 0 {
		t.Fatal("keep ended within craftAsideWait")
	}
	b.keeperTick(at(time.Minute + craftAsideWait))
	if b.ploot.asideTo != 0 {
		t.Fatal("keep still held past craftAsideWait")
	}
	if junk, _ := sold(b); !junk[wsOre] {
		t.Fatal("items still kept after the keep ended")
	}

	// A live board hand-over holds the keep past its wait; spent posts end
	// it once that hand-over is over.
	b = newMember(t)
	cfFailedGive(t, b, pcID, t0)
	b.ploot.posts, b.hand.rows = craftAsidePosts, []buyRow{{Item: wsOre, Count: 5}}
	b.keeperTick(at(craftAsideWait))
	if b.ploot.asideTo == 0 {
		t.Fatal("keep ended while its board hand-over was live")
	}
	b.hand.rows = nil
	b.keeperTick(at(time.Second))
	if b.ploot.asideTo != 0 {
		t.Fatal("keep still held with its posts spent")
	}

	// Nothing left to hand keeps nothing aside.
	b = newMember(t)
	c := &b.ploot
	c.to, c.owed, c.until = pcID, map[int32]int32{wsShield: 1}, at(time.Minute)
	if _, ok := b.ruleCraftGive(t0); ok || c.to != 0 || c.asideTo != 0 {
		t.Fatalf("nothing to hand: to %d aside %v, want over with no keep", c.to, c.aside)
	}
}

// TestCraftAsideBoardHandover runs the later hand-over (#1020) between a
// member whose party hand-over failed and its workshop, sharing one board:
// on its next town visit the member posts its kept items, price 0, naming
// that workshop alone; the workshop claims it in its town spell, which ends
// its session, and stands ready; the member sends one trade request and
// adds both rows, the workshop confirms once both are in and the member
// last. The settled trade ends the keep and holds the workshop no longer.
func TestCraftAsideBoardHandover(t *testing.T) {
	ws := newManufactureBrain(t)
	r := ws.cfg.Market
	ws.store.step, ws.store.kind, ws.world.Self.StoreType = storeOpen, storeManufacture, storeTypeManufacture
	claim, ok := r.claim(Point{}, true)
	if !ok || !r.publish(claim, marketListing{kind: storeManufacture, owner: selfID, createItem: 1, maxMP: 300, craft: []marketCraftRow{{recipe: wsSwordRcp, product: wsSword, fee: 1000}}}, t0) {
		t.Fatal("workshop listing not published")
	}

	cust := newPrivateBrain(t, lootStack(cfOre, wsOre, 5), lootStack(cfGem, wsGem, 2))
	cust.world.Self.ObjectID = hoCustomer
	cust.cfg.Market, cust.cfg.Ground = r, NewGroundClaims()
	cfFailedGive(t, cust, selfID, t0)
	if !cust.keeps(wsOre) || !cust.keeps(wsGem) {
		t.Fatal("failed hand-over's items not kept")
	}
	hoDeliver(t, cust, t0, CharInfo{ObjectID: selfID, Name: "workshop", Pos: Point{X: 20}, StoreType: storeTypeManufacture})
	hoDeliver(t, ws, t0, CharInfo{ObjectID: hoCustomer, Name: "customer", Pos: Point{}})
	state := func(now time.Time) handoverState {
		v, _ := r.snapshot(0, now)
		if len(v.handovers) != 1 {
			t.Fatalf("board hand-overs %+v, want one", v.handovers)
		}
		return v.handovers[0].state
	}

	// No town visit, no post.
	now := at(time.Second)
	if _, ok := cust.ruleHandover(now); ok || cust.hand.id != 0 {
		t.Fatalf("hand-over %+v before a town visit, want none", cust.hand)
	}
	cust.townArrival()
	if _, ok := cust.ruleHandover(now); !ok || cust.hand.id == 0 || cust.ploot.posts != 1 {
		t.Fatalf("hand-over %+v posts %d, want posted and held", cust.hand, cust.ploot.posts)
	}
	v, _ := r.snapshot(0, now)
	if e := v.handovers[0]; e.price != 0 || e.recipe != 0 || !reflect.DeepEqual(e.crafters, []int32{selfID}) ||
		!reflect.DeepEqual(e.rows, []buyRow{{Item: wsOre, Count: 5}, {Item: wsGem, Count: 2}}) {
		t.Fatalf("post %+v, want both rows at price 0 for the workshop alone", e)
	}

	// The workshop claims it, quits its store and stands ready.
	now = at(2 * time.Second)
	if name, a := ws.decide(now); name != "store" || a.kind != actStoreQuit {
		t.Fatalf("workshop rule %q kind %v, want the store quit", name, a.kind)
	}
	if st := state(now); st != handoverClaimed || len(ws.hand.takes) != 2 {
		t.Fatalf("board %v claim %+v, want claimed with both rows", st, ws.hand)
	}
	ws.store = storeState{kind: storeSell, nextAt: now}
	ws.world.Self.StoreType, ws.world.Self.Sitting = 0, false
	now = at(3 * time.Second)
	ws.decide(now)
	if st := state(now); st != handoverReady {
		t.Fatalf("board %v, want ready", st)
	}

	// One trade request, accepted.
	now = at(4 * time.Second)
	a, ok := cust.ruleHandover(now)
	if !ok || !reflect.DeepEqual(a.payload, botwire.EncodeTradeRequest(selfID)) {
		t.Fatalf("customer action %+v %v, want a trade request to the workshop", a, ok)
	}
	cust.tradeSent(a, now)
	hoDeliver(t, ws, now, SendTradeRequest{SenderID: hoCustomer})
	if a, ok := ws.ruleTrade(now); !ok || !reflect.DeepEqual(a.payload, botwire.EncodeAnswerTradeRequest(true)) {
		t.Fatalf("workshop answer %+v, want an accept", a)
	}
	ws.tradeSent(answerTradeAction(true, hoCustomer), now)
	ore, gem := TradeItem{ObjectID: cfOre, TemplateID: wsOre, Count: 5}, TradeItem{ObjectID: cfGem, TemplateID: wsGem, Count: 2}
	hoDeliver(t, cust, now, TradeStart{PartnerID: selfID, Items: []TradeItem{ore, gem}})
	hoDeliver(t, ws, now, TradeStart{PartnerID: hoCustomer})

	// The member adds a row an add; the workshop waits for both.
	now = at(5 * time.Second)
	for _, row := range []TradeItem{ore, gem} {
		a := cust.tradeStep(now)
		if !reflect.DeepEqual(a.payload, botwire.EncodeAddTradeItem(row.ObjectID, row.Count)) {
			t.Fatalf("customer step %+v, want the add of %+v", a, row)
		}
		cust.tradeSent(a, now)
		if a := cust.tradeStep(now); a.kind != 0 {
			t.Fatalf("customer step %+v while its add waits, want none", a)
		}
		if a := ws.tradeStep(now); a.kind != 0 {
			t.Fatalf("workshop step %+v before every row, want none", a)
		}
		hoDeliver(t, cust, now, TradeOwnAdd{Item: row})
		hoDeliver(t, ws, now, TradeOtherAdd{Item: row})
	}
	if a := cust.tradeStep(now); a.kind != 0 {
		t.Fatalf("customer step %+v before the workshop's confirm, want none", a)
	}
	if a := ws.tradeStep(now); a.kind != actTradeConfirm {
		t.Fatalf("workshop step %+v, want its confirm", a)
	}
	ws.tradeSent(tradeConfirmAction(), now)
	hoDeliver(t, ws, now, TradePressOwnOk{})
	hoDeliver(t, cust, now, TradePressOtherOk{})
	if a := cust.tradeStep(now); a.kind != actTradeConfirm {
		t.Fatalf("customer step %+v, want its confirm", a)
	}
	cust.tradeSent(tradeConfirmAction(), now)

	now = at(6 * time.Second)
	gone := []ItemChange{{State: ItemRemoved, Item: lootStack(cfOre, wsOre, 5)}, {State: ItemRemoved, Item: lootStack(cfGem, wsGem, 2)}}
	hoDeliver(t, cust, now, TradePressOwnOk{}, SendTradeDone{Success: true}, InventoryUpdate{Changes: gone})
	came := []ItemChange{{State: ItemAdded, Item: lootStack(0x2a01, wsOre, 5)}, {State: ItemAdded, Item: lootStack(0x2a02, wsGem, 2)}}
	hoDeliver(t, ws, now, TradePressOtherOk{}, SendTradeDone{Success: true}, InventoryUpdate{Changes: came})
	if st := state(now); st != handoverDone || !ws.hand.traded {
		t.Fatalf("board %v workshop %+v, want done", st, ws.hand)
	}
	if ws.carried(wsOre) != 5 || ws.carried(wsGem) != 2 {
		t.Fatalf("workshop carries ore %d gem %d, want the handed rows", ws.carried(wsOre), ws.carried(wsGem))
	}
	if c := &cust.ploot; c.asideTo != 0 || c.aside != nil || cust.hand.id != 0 || cust.keeps(wsOre) {
		t.Fatalf("customer keep %v for %d, hand-over %+v, want both over", c.aside, c.asideTo, cust.hand)
	}
	if ws.handoverHolds(now) {
		t.Fatal("workshop held for a registration after a crafting hand-over")
	}
}

// TestCraftTakeStep checks the workshop's side of a claimed crafting
// hand-over's trade (#1020): it waits while rows are missing, confirms once
// every row is in, and cancels on an item or a count the claim does not
// name, or on an offer of its own.
func TestCraftTakeStep(t *testing.T) {
	ore := TradeItem{ObjectID: cfOre, TemplateID: wsOre, Count: 5}
	tests := []struct {
		name  string
		other []TradeItem
		own   []TradeItem
		want  actionKind
	}{
		{name: "a row missing", other: []TradeItem{ore}, want: 0},
		{name: "every row in", other: []TradeItem{ore, {ObjectID: cfGem, TemplateID: wsGem, Count: 2}}, want: actTradeConfirm},
		{name: "a count past the row", other: []TradeItem{{ObjectID: cfOre, TemplateID: wsOre, Count: 6}}, want: actTradeCancel},
		{name: "an item not named", other: []TradeItem{ore, {ObjectID: 9, TemplateID: adenaID, Count: 10}}, want: actTradeCancel},
		{name: "an offer of its own", other: []TradeItem{ore}, own: []TradeItem{{ObjectID: 9, TemplateID: adenaID, Count: 10}}, want: actTradeCancel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ws := newManufactureBrain(t)
			ws.hand.takes = []buyRow{{Item: wsOre, Count: 5}, {Item: wsGem, Count: 2}}
			hoDeliver(t, ws, t0, CharInfo{ObjectID: hoCustomer, Name: "customer", Pos: Point{}})
			ws.world.Trade = Trade{PartnerID: hoCustomer, At: t0, Other: tt.other, Own: tt.own}
			if a := ws.craftTakeStep(t0); a.kind != tt.want {
				t.Fatalf("step %+v, want kind %v", a, tt.want)
			}
		})
	}
}

// TestPostCraftHandoverGate checks when a member posts what it keeps aside
// (#1020): on a town visit where the kept-for workshop has a listing in
// that town, within craftAsideWait and craftAsidePosts; never with no
// listing, a listing in another town, its posts spent or its wait past.
func TestPostCraftHandoverGate(t *testing.T) {
	far := Point{X: 100000}
	tests := []struct {
		name    string
		listing *Point // where the workshop's listing stands; nil for none
		edit    func(b *Brain)
		want    bool
	}{
		{name: "listed in its town", listing: &Point{}, want: true},
		{name: "no listing", listing: nil},
		{name: "listed in another town", listing: &far},
		{name: "posts spent", listing: &Point{}, edit: func(b *Brain) { b.ploot.posts = craftAsidePosts }},
		{name: "wait past", listing: &Point{}, edit: func(b *Brain) { b.ploot.asideUntil = at(time.Second) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewStoreRegistry([]Point{{}, far}, nil, 4, 0)
			if tt.listing != nil {
				claim, ok := r.claim(*tt.listing, true)
				if !ok || !r.publish(claim, marketListing{kind: storeManufacture, owner: selfID, createItem: 1}, t0) {
					t.Fatal("workshop listing not published")
				}
			}
			cust := newPrivateBrain(t, lootStack(cfOre, wsOre, 5), lootStack(cfGem, wsGem, 2))
			cust.world.Self.ObjectID = hoCustomer
			cust.cfg.Market, cust.cfg.Ground = r, NewGroundClaims()
			cfFailedGive(t, cust, selfID, t0)
			if tt.edit != nil {
				tt.edit(cust)
			}
			posts := cust.ploot.posts
			cust.townArrival()
			now := at(time.Second)
			_, ok := cust.ruleHandover(now)
			v, _ := r.snapshot(0, now)
			if posted := len(v.handovers) == 1; ok != tt.want || posted != tt.want || (cust.hand.id != 0) != tt.want {
				t.Fatalf("rule ok %v board %+v hand-over %+v, want posted %v", ok, v.handovers, cust.hand, tt.want)
			}
			if want := posts + map[bool]int{true: 1}[tt.want]; cust.ploot.posts != want {
				t.Fatalf("posts %d, want %d", cust.ploot.posts, want)
			}
		})
	}
}

// TestCraftSetAside checks how a failed hand-over adds to the keep
// (#1020): one toward the same workshop sums the counts and restarts the
// posts and the wait; one toward another workshop releases the earlier
// keep, whose items go back to the member's own policy.
func TestCraftSetAside(t *testing.T) {
	const other int32 = 0x20000003
	b, _ := newTestBrain(t, lootPersona())
	b.cfg.Ground = NewGroundClaims()
	b.cfg.Travel = &TravelMap{recipes: wsRecipes, weights: map[int32]int32{wsOre: 10, wsGem: 10}}
	b.world.Apply(ItemList{Items: []Item{lootStack(cfOre, wsOre, 5), lootStack(cfGem, wsGem, 2)}}, t0)
	junk := func() map[int32]bool {
		m := map[int32]bool{}
		for _, it := range b.junk() {
			m[it.TemplateID] = true
		}
		return m
	}

	cfFailedGive(t, b, pcID, t0)
	c := &b.ploot
	c.posts = 1
	b.craftSetAside(pcID, map[int32]int32{wsOre: 1}, at(time.Minute))
	if c.asideTo != pcID || !maps.Equal(c.aside, map[int32]int32{wsOre: 6, wsGem: 2}) || c.posts != 0 || !c.asideUntil.Equal(at(time.Minute+craftAsideWait)) {
		t.Fatalf("same workshop: aside %v for %d posts %d until %v, want summed, posts and wait restarted", c.aside, c.asideTo, c.posts, c.asideUntil)
	}

	b.craftSetAside(other, map[int32]int32{wsGem: 2}, at(2*time.Minute))
	if c.asideTo != other || !maps.Equal(c.aside, map[int32]int32{wsGem: 2}) {
		t.Fatalf("other workshop: aside %v for %d, want only its items", c.aside, c.asideTo)
	}
	if j := junk(); !j[wsOre] || j[wsGem] {
		t.Fatalf("junk %v, want the released ore sold and the kept gem not", j)
	}
}

// TestCraftHandStep checks the member's side of a crafting hand-over's
// trade (#1020): it adds its rows one at a time, cancels on any offer of
// the workshop's, and confirms only after the workshop did, within range.
func TestCraftHandStep(t *testing.T) {
	ore, gem := TradeItem{ObjectID: cfOre, TemplateID: wsOre, Count: 5}, TradeItem{ObjectID: cfGem, TemplateID: wsGem, Count: 2}
	adena := TradeItem{ObjectID: 9, TemplateID: adenaID, Count: 10}
	tests := []struct {
		name    string
		own     []TradeItem
		other   []TradeItem
		otherOk bool
		far     bool
		want    Action
	}{
		{name: "first row", want: addTradeItemAction(ore)},
		{name: "next row", own: []TradeItem{ore}, want: addTradeItemAction(gem)},
		{name: "every row in, no workshop confirm", own: []TradeItem{ore, gem}},
		{name: "workshop confirmed", own: []TradeItem{ore, gem}, otherOk: true, want: tradeConfirmAction()},
		{name: "workshop confirmed out of range", own: []TradeItem{ore, gem}, otherOk: true, far: true},
		{name: "a workshop offer", own: []TradeItem{ore, gem}, other: []TradeItem{adena}, want: tradeCancelAction()},
		{name: "a workshop offer before any row", other: []TradeItem{adena}, want: tradeCancelAction()},
		{name: "a workshop offer it confirmed", own: []TradeItem{ore, gem}, other: []TradeItem{adena}, otherOk: true, want: tradeCancelAction()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cust := newPrivateBrain(t, lootStack(cfOre, wsOre, 5), lootStack(cfGem, wsGem, 2))
			cust.world.Self.ObjectID = hoCustomer
			pos := Point{X: 20}
			if tt.far {
				pos.X = 5000
			}
			hoDeliver(t, cust, t0, CharInfo{ObjectID: selfID, Name: "workshop", Pos: pos})
			cust.hand.rows = []buyRow{{Item: wsOre, Count: 5}, {Item: wsGem, Count: 2}}
			cust.world.Trade = Trade{PartnerID: selfID, At: t0, Offerable: []TradeItem{ore, gem}, Own: tt.own, Other: tt.other, OtherOk: tt.otherOk, added: len(tt.own)}
			if a := cust.craftHandStep(t0); a.kind != tt.want.kind || !reflect.DeepEqual(a.payload, tt.want.payload) {
				t.Fatalf("step %+v, want %+v", a, tt.want)
			}
		})
	}
}
