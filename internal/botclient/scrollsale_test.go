package botclient

import (
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The scroll sale tests (#903) sell the Artisan's Sword's scroll, a
// level 4 recipe whose product the tests grade C, at its reference price;
// the Falchion's product they grade D.
const (
	saleScrollObj int32 = 0x10000d02 // the customer's Artisan's Sword scroll
	salePrice     int32 = 45800
	saleWsAdena   int32 = 1000000
)

// withSale gives b the project fixture's recipes, the scroll's reference
// price and the swords' crystal grades.
func withSale(b *Brain) *Brain {
	withProjects(b)
	m := b.cfg.Travel
	m.prices = maps.Clone(projPrices)
	m.prices[artisanScroll], m.prices[falchScroll] = salePrice, 9000
	m.crystals = map[int32]crystalYield{artisansSword: {grade: 2}, falchion: {grade: 1}}
	m.grades = map[int32]int{artisansSword: 2, falchion: 1}
	return b
}

// newSaleCustomer is a project bot without a project that carries the
// Artisan's Sword's scroll, on board r, a town arrival behind it.
func newSaleCustomer(t *testing.T, r *StoreRegistry) *Brain {
	t.Helper()
	cust := withSale(newPrivateBrain(t, adenaStack(1000), lootStack(saleScrollObj, artisanScroll, 1)))
	cust.world.Self.ObjectID = hoCustomer
	cust.cfg.Market = r
	cust.townArrival()
	return cust
}

// newSalePair is a workshop (newManufactureBrain) at Create Item level,
// with saleWsAdena, its open workshop listed on the board as l (owner and
// kind set here), and a customer of newSaleCustomer; each sees the other.
func newSalePair(t *testing.T, level int32, l marketListing) hoPair {
	t.Helper()
	ws := newManufactureBrain(t)
	r := ws.cfg.Market
	m := ws.cfg.Travel
	maps.Copy(m.recipes, projRecipes)
	m.craftItems = indexCraftItems(m.recipes)
	ws.member.scrolls = nil
	ws.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: level}
	ws.world.Inventory.Items[100] = adenaStack(saleWsAdena)
	ws.store.step, ws.store.kind, ws.world.Self.StoreType = storeOpen, storeManufacture, storeTypeManufacture
	claim, ok := r.claim(Point{}, true)
	l.kind, l.owner = storeManufacture, selfID
	if !ok || !r.publish(claim, l, t0) {
		t.Fatal("workshop listing not published")
	}
	cust := newSaleCustomer(t, r)
	hoDeliver(t, cust, t0, CharInfo{ObjectID: selfID, Name: "workshop", Pos: Point{X: 20}, StoreType: storeTypeManufacture})
	hoDeliver(t, ws, t0, CharInfo{ObjectID: hoCustomer, Name: "customer", Pos: Point{}}, CharInfo{ObjectID: hoStranger, Name: "stranger", Pos: Point{X: 40}})
	return hoPair{cust: cust, ws: ws, r: r}
}

// saleListing is the workshop's listing of the sale tests: Create Item 3
// and the sword's row.
var saleListing = marketListing{createItem: 3, maxMP: 300, craft: []marketCraftRow{{recipe: wsSwordRcp, product: wsSword, fee: 1000}}}

// TestSaleScrollKept checks which recipe scroll a bot keeps from merchants
// for a sale (saleScroll): a scroll of a D-grade product or above (the
// default SellGrade, #1003) with a reference price, the option on, the bot
// no workshop, the scroll not its open project's. A kept one is never
// junk; a D-grade one under a C-grade SellGrade is.
func TestSaleScrollKept(t *testing.T) {
	tests := []struct {
		name   string
		scroll int32
		edit   func(b *Brain)
		want   bool
	}{
		{name: "C-grade product", scroll: artisanScroll, want: true},
		{name: "D-grade product", scroll: falchScroll, want: true},
		{name: "D-grade product, sale from C", scroll: falchScroll, edit: func(b *Brain) { b.persona.Project.SellGrade = 2 }},
		{name: "option off", scroll: artisanScroll, edit: func(b *Brain) { b.persona.Project.SellScrolls = false }},
		{name: "projects off", scroll: artisanScroll, edit: func(b *Brain) { b.persona.Project.Enabled = false }, want: true},
		{name: "the open project's scroll", scroll: artisanScroll, edit: func(b *Brain) { openProject(b, artisanRecipe, t0) }},
		{name: "a workshop", scroll: artisanScroll, edit: func(b *Brain) { b.persona.Workshop.TownMax = 1 }},
		{name: "a clan member under a crafter", scroll: artisanScroll, edit: func(b *Brain) {
			b.world.Clan.ID, b.persona.ClanMember = memberClan, true
			b.cfg.CraftBoard = NewCraftBoard()
			b.cfg.CraftBoard.Publish(memberClan, CrafterEntry{Bot: memberCrafty, Name: "crafter"})
		}},
		{name: "no reference price", scroll: artisanScroll, edit: func(b *Brain) { delete(b.cfg.Travel.prices, artisanScroll) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := withSale(newPrivateBrain(t, adenaStack(1000), lootStack(saleScrollObj, tt.scroll, 1)))
			b.persona.Shop.SellAt = 1
			if tt.edit != nil {
				tt.edit(b)
			}
			if got := b.saleScroll(tt.scroll); got != tt.want {
				t.Fatalf("saleScroll %v, want %v", got, tt.want)
			}
			_, junk := b.junk()[saleScrollObj]
			b.cfg.Travel.weights = map[int32]int32{tt.scroll: 30}
			w := b.worn()
			if b.stashes(b.world.Inventory.Items[saleScrollObj], &w) && tt.want {
				t.Fatal("the weight stash takes a scroll kept for a sale")
			}
			if b.projectKeeps(tt.scroll) {
				return
			}
			if junk == tt.want {
				t.Fatalf("junk %v with the scroll kept %v", junk, tt.want)
			}
		})
	}
}

// TestScrollSalePost checks the sale's post: only where a workshop listing
// of the town names a Create Item level at most one below the scroll's
// recipe and lists no row of it, those owners named, at the scroll's
// reference price; nothing else posts or holds the customer.
func TestScrollSalePost(t *testing.T) {
	tests := []struct {
		name    string
		listing marketListing
		want    bool
	}{
		{name: "craft one level below", listing: saleListing, want: true},
		{name: "craft at the level", listing: marketListing{createItem: 4}, want: true},
		{name: "craft two levels below", listing: marketListing{createItem: 2}},
		{name: "a store with no craft level", listing: marketListing{}},
		{name: "the recipe listed", listing: marketListing{createItem: 4, craft: []marketCraftRow{{recipe: artisanRecipe, product: artisansSword, fee: 100}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newSalePair(t, 3, tt.listing)
			cust := p.cust
			_, held := cust.ruleHandover(at(time.Second))
			if held != tt.want || (cust.hand.id != 0) != tt.want {
				t.Fatalf("held %v hand-over %+v, want posted %v", held, cust.hand, tt.want)
			}
			if !tt.want {
				return
			}
			v, _ := p.r.snapshot(0, at(time.Second))
			want := marketHandover{id: cust.hand.id, customer: hoCustomer, recipe: artisanRecipe, price: salePrice, crafters: []int32{selfID}, state: handoverPosted, expires: at(time.Second).Add(handoverPostTTL)}
			if len(v.handovers) != 1 || !reflect.DeepEqual(v.handovers[0], want) || cust.hand.sale != artisanScroll || cust.hand.price != salePrice {
				t.Fatalf("board %+v customer %+v, want %+v", v.handovers, cust.hand, want)
			}
		})
	}
}

// TestScrollSaleClaim checks the workshop's claim of a sale post: a scroll
// it can register now or at its next craft level, not carried, refused or
// in the book, a place on its page, and the adena past its workshop tier's
// floor paying the price.
func TestScrollSaleClaim(t *testing.T) {
	tests := []struct {
		name  string
		level int32
		edit  func(b *Brain)
		want  bool
	}{
		{name: "craft at the level", level: 4, want: true},
		{name: "craft one level below", level: 3, want: true},
		{name: "craft two levels below", level: 2},
		{name: "in the book", level: 4, edit: func(b *Brain) { b.world.Recipes.Dwarven = append(b.world.Recipes.Dwarven, artisanRecipe) }},
		{name: "book full", level: 4, edit: func(b *Brain) { b.world.Self.StorageLimits.DwarfRecipe = 2 }},
		{name: "carried already", level: 4, edit: func(b *Brain) { b.world.Inventory.Items[0x2a02] = lootStack(0x2a02, artisanScroll, 1) }},
		{name: "refused", level: 4, edit: func(b *Brain) { b.ws.refused = map[int32]bool{artisanScroll: true} }},
		{name: "adena short", level: 4, edit: func(b *Brain) { b.world.Inventory.Items[100] = adenaStack(salePrice) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newSalePair(t, tt.level, saleListing)
			if _, ok := p.cust.ruleHandover(at(time.Second)); !ok {
				t.Fatal("no post")
			}
			if tt.edit != nil {
				tt.edit(p.ws)
			}
			if got := p.ws.handoverClaim(at(2 * time.Second)); got != tt.want || tt.want && p.ws.hand.pays != salePrice {
				t.Fatalf("claimed %v hand %+v, want %v at %d", got, p.ws.hand, tt.want, salePrice)
			}
		})
	}
}

// TestScrollSaleFlow runs a sale end to end between two brains sharing a
// board: the post, the claim that closes the workshop, the crafter's adena
// added first, the customer's scroll, the crafter's confirm and the
// customer's last; the customer's hand-over then ends, and the workshop,
// its craft a level below the recipe, keeps the scroll with no
// registration to wait for.
func TestScrollSaleFlow(t *testing.T) {
	p := newSalePair(t, 3, saleListing)
	cust, ws := p.cust, p.ws

	now := at(time.Second)
	if _, ok := cust.ruleHandover(now); !ok || cust.hand.id == 0 {
		t.Fatalf("customer hand-over %+v, want posted and held", cust.hand)
	}
	now = at(2 * time.Second)
	if name, a := ws.decide(now); name != "store" || a.kind != actStoreQuit {
		t.Fatalf("workshop rule %q kind %v, want the store quit", name, a.kind)
	}
	ws.store = storeState{kind: storeSell, nextAt: now}
	ws.world.Self.StoreType, ws.world.Self.Sitting = 0, false
	now = at(3 * time.Second)
	ws.decide(now)
	if st, _ := p.state(now); st != handoverReady {
		t.Fatalf("board %v, want ready", st)
	}

	now = at(4 * time.Second)
	a, ok := cust.ruleHandover(now)
	if !ok || a.kind != actTradeRequest || !reflect.DeepEqual(a.payload, botwire.EncodeTradeRequest(selfID)) {
		t.Fatalf("customer action %+v %v, want a trade request to the workshop", a, ok)
	}
	cust.tradeSent(a, now)
	now = at(5 * time.Second)
	hoDeliver(t, ws, now, SendTradeRequest{SenderID: hoCustomer})
	if a, ok := ws.ruleTrade(now); !ok || a.kind != actAnswerTrade {
		t.Fatalf("workshop answer %+v, want an accept", a)
	}
	ws.tradeSent(answerTradeAction(true, hoCustomer), now)
	scrollRow := TradeItem{ObjectID: saleScrollObj, TemplateID: artisanScroll, Count: 1}
	adenaRow := TradeItem{ObjectID: 100, TemplateID: adenaID, Count: salePrice}
	hoDeliver(t, cust, now, TradeStart{PartnerID: selfID, Items: []TradeItem{{ObjectID: 100, TemplateID: adenaID, Count: 1000}, scrollRow}})
	hoDeliver(t, ws, now, TradeStart{PartnerID: hoCustomer, Items: []TradeItem{{ObjectID: 100, TemplateID: adenaID, Count: saleWsAdena}}})

	// The workshop adds the price first; the customer waits for it (#1015).
	now = at(6 * time.Second)
	if a := cust.tradeStep(now); a.kind != 0 {
		t.Fatalf("customer step %+v before the price, want none", a)
	}
	a = ws.tradeStep(now)
	if a.kind != actTradeAdd || !reflect.DeepEqual(a.payload, botwire.EncodeAddTradeItem(100, salePrice)) {
		t.Fatalf("workshop step %+v, want the price's add", a)
	}
	ws.tradeSent(a, now)
	if a := ws.tradeStep(now); a.kind != 0 {
		t.Fatalf("workshop step %+v while its add waits, want none", a)
	}
	hoDeliver(t, ws, now, TradeOwnAdd{Item: adenaRow})
	hoDeliver(t, cust, now, TradeOtherAdd{Item: adenaRow})
	if a := ws.tradeStep(now); a.kind != 0 {
		t.Fatalf("workshop step %+v before the scroll, want none", a)
	}

	// The customer adds the scroll, the workshop confirms, the customer
	// last.
	a = cust.tradeStep(now)
	if a.kind != actTradeAdd || !reflect.DeepEqual(a.payload, botwire.EncodeAddTradeItem(saleScrollObj, 1)) {
		t.Fatalf("customer step %+v, want the scroll's add", a)
	}
	cust.tradeSent(a, now)
	hoDeliver(t, cust, now, TradeOwnAdd{Item: scrollRow})
	hoDeliver(t, ws, now, TradeOtherAdd{Item: scrollRow})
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

	now = at(7 * time.Second)
	hoDeliver(t, cust, now, TradePressOwnOk{}, SendTradeDone{Success: true}, InventoryUpdate{Changes: []ItemChange{
		{State: ItemRemoved, Item: lootStack(saleScrollObj, artisanScroll, 1)}, {State: ItemModified, Item: adenaStack(1000 + salePrice)},
	}})
	hoDeliver(t, ws, now, TradePressOtherOk{}, SendTradeDone{Success: true}, InventoryUpdate{Changes: []ItemChange{
		{State: ItemAdded, Item: lootStack(0x2a01, artisanScroll, 1)}, {State: ItemModified, Item: adenaStack(saleWsAdena - salePrice)},
	}})
	if st, _ := p.state(now); st != handoverDone || !ws.hand.traded || cust.hand.id != 0 || cust.hand.sale != 0 {
		t.Fatalf("board %v workshop %+v customer %+v, want done and the customer's hand-over over", st, ws.hand, cust.hand)
	}
	if _, held := cust.ruleHandover(now); held {
		t.Fatal("customer held after its sale")
	}
	if ws.handoverHolds(now) || !ws.hand.forced {
		t.Fatalf("workshop %+v holds, want the scroll kept with no registration to wait for", ws.hand)
	}
}

// TestScrollSaleTradeRefuses checks the sale trade's guards: the crafter
// offers only the price in one adena row and takes only one unit of the
// scroll; the customer takes only one adena row of at least the price.
// Anything else cancels.
func TestScrollSaleTradeRefuses(t *testing.T) {
	scroll := TradeItem{ObjectID: 5, TemplateID: artisanScroll, Count: 1}
	pay := TradeItem{ObjectID: 100, TemplateID: adenaID, Count: salePrice}
	tests := []struct {
		name       string
		crafter    bool
		own, other []TradeItem
		offerable  []TradeItem
		otherOk    bool
		edit       func(b *Brain)
		want       actionKind
	}{
		{name: "crafter: adds the price", crafter: true, offerable: []TradeItem{{ObjectID: 100, TemplateID: adenaID, Count: saleWsAdena}}, want: actTradeAdd},
		{name: "crafter: no adena row to add", crafter: true, offerable: []TradeItem{{ObjectID: 100, TemplateID: adenaID, Count: salePrice - 1}}, want: actTradeCancel},
		{
			name: "crafter: adena under its floor since the claim", crafter: true, offerable: []TradeItem{{ObjectID: 100, TemplateID: adenaID, Count: saleWsAdena}},
			edit: func(b *Brain) { b.world.Inventory.Items[100] = adenaStack(salePrice) }, want: actTradeCancel,
		},
		{name: "crafter: the scroll in", crafter: true, own: []TradeItem{pay}, other: []TradeItem{scroll}, want: actTradeConfirm},
		{name: "crafter: two scrolls", crafter: true, own: []TradeItem{pay}, other: []TradeItem{{ObjectID: 5, TemplateID: artisanScroll, Count: 2}}, want: actTradeCancel},
		{name: "crafter: another item", crafter: true, own: []TradeItem{pay}, other: []TradeItem{{ObjectID: 6, TemplateID: projPart, Count: 1}}, want: actTradeCancel},
		{name: "crafter: its add short", crafter: true, own: []TradeItem{{ObjectID: 100, TemplateID: adenaID, Count: 100}}, other: []TradeItem{scroll}, want: actTradeCancel},
		{name: "customer: paid", other: []TradeItem{pay}, own: []TradeItem{scroll}, otherOk: true, want: actTradeConfirm},
		{name: "customer: paid more", other: []TradeItem{{ObjectID: 100, TemplateID: adenaID, Count: salePrice + 1}}, own: []TradeItem{scroll}, otherOk: true, want: actTradeConfirm},
		{name: "customer: paid less", other: []TradeItem{{ObjectID: 100, TemplateID: adenaID, Count: salePrice - 1}}, own: []TradeItem{scroll}, want: actTradeCancel},
		{name: "customer: an item for adena", other: []TradeItem{{ObjectID: 6, TemplateID: projPart, Count: 1}}, own: []TradeItem{scroll}, want: actTradeCancel},
		{name: "customer: adena and an item", other: []TradeItem{pay, {ObjectID: 6, TemplateID: projPart, Count: 1}}, own: []TradeItem{scroll}, want: actTradeCancel},
		{name: "customer: paid, not confirmed", other: []TradeItem{pay}, own: []TradeItem{scroll}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newSalePair(t, 4, saleListing)
			now := at(time.Second)
			p.cust.ruleHandover(now)
			b := p.cust
			if tt.crafter {
				b = p.ws
				b.store = storeState{kind: storeSell}
				b.world.Self.StoreType = 0
				if !b.handoverHolds(now) || b.hand.customer != hoCustomer {
					t.Fatalf("workshop hand %+v, want its claim of the sale", b.hand)
				}
			} else {
				p.ws.store = storeState{kind: storeSell}
				p.ws.world.Self.StoreType = 0
				p.ws.handoverHolds(now)
				b.hand.sent = now
			}
			b.world.Trade = Trade{PartnerID: hoCustomer, Offerable: tt.offerable, Own: tt.own, Other: tt.other, OtherOk: tt.otherOk, At: now, added: len(tt.own)}
			if !tt.crafter {
				b.world.Trade.PartnerID = selfID
			}
			if tt.edit != nil {
				tt.edit(b)
			}
			if a := b.handoverStep(tt.crafter, now); a.kind != tt.want {
				t.Fatalf("step %v, want %v", a.kind, tt.want)
			}
		})
	}
}

// TestScrollSalePostSkipsUntaken checks that a carried sale scroll no
// workshop of the town may buy keeps no other from its sale: the Falchion's
// scroll, a lower template the workshop's listing already lists, is passed
// over and the Artisan's Sword's posted.
func TestScrollSalePostSkipsUntaken(t *testing.T) {
	listed := marketListing{createItem: 3, craft: []marketCraftRow{{recipe: falchRecipe, product: falchion, fee: 100}}}
	p := newSalePair(t, 3, listed)
	cust := p.cust
	cust.world.Inventory.Items[0x10000d03] = lootStack(0x10000d03, falchScroll, 1)
	if got := cust.saleScrolls(); !reflect.DeepEqual(got, []int32{falchScroll, artisanScroll}) {
		t.Fatalf("sale scrolls %v, want both, lowest first", got)
	}
	if _, held := cust.ruleHandover(at(time.Second)); !held || cust.hand.sale != artisanScroll {
		t.Fatalf("held %v hand-over %+v, want the Artisan's Sword's scroll posted", held, cust.hand)
	}
}

// TestScrollSaleCustomerDrops checks that the customer's sale ends once
// its scroll is gone, whatever took it: no hold on a post it cannot honor.
func TestScrollSaleCustomerDrops(t *testing.T) {
	p := newSalePair(t, 3, saleListing)
	cust := p.cust
	if _, held := cust.ruleHandover(at(time.Second)); !held || cust.hand.id == 0 {
		t.Fatalf("hand-over %+v, want posted and held", cust.hand)
	}
	delete(cust.world.Inventory.Items, saleScrollObj)
	if _, held := cust.ruleHandover(at(2 * time.Second)); held || cust.hand.id != 0 || cust.hand.sale != 0 {
		t.Fatalf("held %v hand-over %+v, want the sale over", held, cust.hand)
	}
}

// TestScrollSaleRegisters checks the workshop's part after a sale of a
// scroll its craft reaches now: it holds out of any store until the
// registration ends, as after a project hand-over, then forces a workshop
// session.
func TestScrollSaleRegisters(t *testing.T) {
	p := newSalePair(t, 4, saleListing)
	ws := p.ws
	now := at(time.Second)
	if _, ok := p.cust.ruleHandover(now); !ok {
		t.Fatal("no post")
	}
	ws.store = storeState{kind: storeSell}
	ws.world.Self.StoreType = 0
	if !ws.handoverHolds(now) || ws.hand.pays != salePrice {
		t.Fatalf("workshop hand %+v, want its claim of the sale", ws.hand)
	}
	ws.hand.traded = true
	ws.world.Inventory.Items[0x2a01] = lootStack(0x2a01, artisanScroll, 1)
	if !ws.handoverHolds(now) || ws.hand.forced {
		t.Fatalf("workshop hand %+v, want held for the registration", ws.hand)
	}
	ws.world.Recipes.Dwarven = append(ws.world.Recipes.Dwarven, artisanRecipe)
	if ws.handoverHolds(now) || !ws.hand.forced || !ws.ws.sessions.workshop {
		t.Fatalf("workshop hand %+v sessions %+v, want the registration over and a workshop session forced", ws.hand, ws.ws.sessions)
	}
}
