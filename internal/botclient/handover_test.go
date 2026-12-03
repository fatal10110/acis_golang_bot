package botclient

import (
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The hand-over tests' customer: a project bot with its own object id,
// standing beside the workshop (selfID) in the board's only town.
const (
	hoCustomer int32 = 0x10000c01
	hoStranger int32 = 0x10000c02
	hoScroll   int32 = 0x10000d01 // the customer's scroll object
)

// hoPair is a customer and a workshop sharing one market board.
type hoPair struct {
	cust, ws *Brain
	r        *StoreRegistry
}

// newHandoverPair builds the pair at t0: the workshop (newManufactureBrain)
// in its town spell's sessions step with an open workshop of the sword
// recipe and the project's intermediate listed on the board, Create Item 3
// and the project recipes on its travel map; the customer carries the
// project's scroll and its 7 parts, its private warehouse known and empty,
// its project open and a town arrival behind it. Each sees the other.
func newHandoverPair(t *testing.T) hoPair {
	t.Helper()
	return newHandoverPairListing(t, []marketCraftRow{{recipe: wsSwordRcp, product: wsSword, fee: 1000}, {recipe: projMidRecipe, product: projMid, fee: 100}})
}

// newHandoverPairListing is newHandoverPair with the workshop's board
// listing of craft rows.
func newHandoverPairListing(t *testing.T, craft []marketCraftRow) hoPair {
	t.Helper()
	ws := newManufactureBrain(t)
	r := ws.cfg.Market
	m := ws.cfg.Travel
	maps.Copy(m.recipes, projRecipes)
	m.craftItems = indexCraftItems(m.recipes)
	ws.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: 3}
	ws.store.step, ws.store.kind, ws.world.Self.StoreType = storeOpen, storeManufacture, storeTypeManufacture
	claim, ok := r.claim(Point{}, true)
	if !ok || !r.publish(claim, marketListing{
		kind: storeManufacture, owner: selfID, createItem: 3, maxMP: 300,
		craft: craft,
	}, t0) {
		t.Fatal("workshop listing not published")
	}

	cust := newPrivateBrain(t, adenaStack(1000), lootStack(hoScroll, projScroll, 1), lootStack(111, projPart, 7))
	withProjects(cust)
	cust.world.Self.ObjectID = hoCustomer
	cust.cfg.Market = r
	cust.wh.private.Known = true
	openProject(cust, projRecipe, t0)
	cust.townArrival()
	if err := cust.handle([]Event{CharInfo{ObjectID: selfID, Name: "workshop", Pos: Point{X: 20}, StoreType: storeTypeManufacture}}, t0); err != nil {
		t.Fatal(err)
	}
	if err := ws.handle([]Event{CharInfo{ObjectID: hoCustomer, Name: "customer", Pos: Point{}}, CharInfo{ObjectID: hoStranger, Name: "stranger", Pos: Point{X: 40}}}, t0); err != nil {
		t.Fatal(err)
	}
	return hoPair{cust: cust, ws: ws, r: r}
}

// hoDeliver delivers evs to b at now.
func hoDeliver(t *testing.T, b *Brain, now time.Time, evs ...Event) {
	t.Helper()
	if err := b.handle(evs, now); err != nil {
		t.Fatal(err)
	}
}

// handoverState is the state of the board's only hand-over at now, false
// for none.
func (p hoPair) state(now time.Time) (handoverState, bool) {
	v, _ := p.r.snapshot(0, now)
	if len(v.handovers) != 1 {
		return 0, false
	}
	return v.handovers[0].state, true
}

// TestHandoverFlow runs a hand-over end to end (docs/crafter-market.md
// 7.4) between two brains sharing a board: the post, the claim that closes
// the workshop, the trade with the crafter confirming first and the
// customer last, the registration, the forced workshop session listing the
// recipe first, and the customer's order of it, which completes the
// project. Either brain may handle its SendTradeDone first.
func TestHandoverFlow(t *testing.T) {
	for _, tt := range []struct {
		name         string
		crafterFirst bool
	}{{name: "customer done first"}, {name: "crafter done first", crafterFirst: true}} {
		t.Run(tt.name, func(t *testing.T) { runHandoverFlow(t, tt.crafterFirst) })
	}
}

func runHandoverFlow(t *testing.T, crafterFirst bool) {
	p := newHandoverPair(t)
	cust, ws := p.cust, p.ws

	// The customer posts and holds its return leg.
	now := at(time.Second)
	if _, ok := cust.ruleHandover(now); !ok || cust.hand.id == 0 {
		t.Fatalf("customer hand-over %+v, want posted and held", cust.hand)
	}
	if st, ok := p.state(now); !ok || st != handoverPosted {
		t.Fatalf("board state %v %v, want posted", st, ok)
	}

	// The claim ends the workshop's session at once.
	now = at(2 * time.Second)
	if name, a := ws.decide(now); name != "store" || a.kind != actStoreQuit {
		t.Fatalf("workshop rule %q kind %v, want the store quit", name, a.kind)
	}
	if st, _ := p.state(now); st != handoverClaimed || ws.hand.claim == 0 || ws.hand.customer != hoCustomer {
		t.Fatalf("board %v claim %+v, want claimed by the workshop", st, ws.hand)
	}
	// The store closed and the workshop stood up: it stands ready, opens
	// none.
	ws.store = storeState{kind: storeSell, nextAt: now}
	ws.world.Self.StoreType, ws.world.Self.Sitting = 0, false
	now = at(3 * time.Second)
	ws.decide(now)
	if st, _ := p.state(now); st != handoverReady || ws.store.active() || ws.store.kind != storeSell {
		t.Fatalf("board %v store %+v, want ready with no store", st, ws.store)
	}

	// The customer sends the claim's one trade request.
	now = at(4 * time.Second)
	a, ok := cust.ruleHandover(now)
	if !ok || a.kind != actTradeRequest || !reflect.DeepEqual(a.payload, botwire.EncodeTradeRequest(selfID)) {
		t.Fatalf("customer action %+v %v, want a trade request to the workshop", a, ok)
	}
	cust.tradeSent(a, now)
	if a, ok := cust.ruleHandover(at(5 * time.Second)); !ok || a.kind != 0 {
		t.Fatalf("customer action %+v %v, want a held turn while the request waits", a, ok)
	}

	// The workshop accepts the claimed customer's request only.
	now = at(5 * time.Second)
	if ws.acceptTrade(hoStranger, now) {
		t.Fatal("workshop accepted a stranger's trade during its claim")
	}
	hoDeliver(t, ws, now, SendTradeRequest{SenderID: hoCustomer})
	if a, ok := ws.ruleTrade(now); !ok || a.kind != actAnswerTrade || !reflect.DeepEqual(a.payload, botwire.EncodeAnswerTradeRequest(true)) {
		t.Fatalf("workshop answer %+v, want an accept", a)
	}
	ws.tradeSent(answerTradeAction(true, hoCustomer), now)
	scrollRow := TradeItem{ObjectID: hoScroll, TemplateID: projScroll, Count: 1}
	hoDeliver(t, cust, now, TradeStart{PartnerID: selfID, Items: []TradeItem{scrollRow, {ObjectID: 111, TemplateID: projPart, Count: 7}}})
	hoDeliver(t, ws, now, TradeStart{PartnerID: hoCustomer})

	// The customer adds the scroll; the workshop waits for it.
	now = at(6 * time.Second)
	if a := ws.tradeStep(now); a.kind != 0 {
		t.Fatalf("workshop step %+v before the scroll, want none", a)
	}
	a = cust.tradeStep(now)
	if a.kind != actTradeAdd || !reflect.DeepEqual(a.payload, botwire.EncodeAddTradeItem(hoScroll, 1)) {
		t.Fatalf("customer step %+v, want the scroll's add", a)
	}
	cust.tradeSent(a, now)
	if a := cust.tradeStep(now); a.kind != 0 {
		t.Fatalf("customer step %+v while its add waits, want none", a)
	}
	hoDeliver(t, cust, now, TradeOwnAdd{Item: scrollRow})
	hoDeliver(t, ws, now, TradeOtherAdd{Item: scrollRow})
	if a := cust.tradeStep(now); a.kind != 0 {
		t.Fatalf("customer step %+v before the workshop's confirm, want none", a)
	}

	// The workshop confirms first, the customer last.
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
	custDone := func() {
		hoDeliver(t, cust, now, TradePressOwnOk{}, SendTradeDone{Success: true}, InventoryUpdate{Changes: []ItemChange{{State: ItemRemoved, Item: lootStack(hoScroll, projScroll, 1)}}})
	}
	wsDone := func() {
		hoDeliver(t, ws, now, TradePressOtherOk{}, SendTradeDone{Success: true}, InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: lootStack(0x2a01, projScroll, 1)}}})
	}
	if crafterFirst {
		wsDone()
		custDone()
	} else {
		custDone()
		wsDone()
	}
	if st, _ := p.state(now); st != handoverDone || !ws.hand.traded || cust.hand.handed != projRecipe {
		t.Fatalf("board %v workshop %+v customer %+v, want done", st, ws.hand, cust.hand)
	}
	if cust.projectLost() {
		t.Fatal("customer's project lost with its scroll handed over")
	}

	// The workshop registers the scroll before any session, then its next
	// session is a workshop one listing the recipe first.
	if !ws.handoverHolds(now) || ws.workshopLearn(LearnResult{}) != projScroll {
		t.Fatal("workshop not holding its sessions for the scroll's registration")
	}
	ws.world.Recipes.Dwarven = append(ws.world.Recipes.Dwarven, projRecipe)
	ws.world.Inventory = Inventory{Items: map[int32]Item{}}
	now = at(8 * time.Second)
	ws.pickSession(now)
	if ws.store.kind != storeManufacture {
		t.Fatalf("next session %v, want the forced workshop", ws.store.kind)
	}
	ws.store.craft.book = []int32{wsSwordRcp, wsHelmRcp, projRecipe}
	if rows := ws.workshopRows(); len(rows) == 0 || rows[0].RecipeID != projRecipe {
		t.Fatalf("workshop rows %+v, want the handed recipe first", rows)
	}

	// The workshop lists the chain: the customer plans its project there
	// and the product of its order completes the project.
	claim, _ := p.r.claim(Point{X: 200}, true)
	p.r.publish(claim, marketListing{
		kind: storeManufacture, owner: selfID, createItem: 3, maxMP: 300,
		craft: []marketCraftRow{{recipe: projRecipe, product: projProduct, fee: 100}, {recipe: projMidRecipe, product: projMid, fee: 100}},
	}, now)
	cust.persona.Market.MaxOrders = 5
	cust.planChain(now)
	if cust.chain.recipe != projRecipe {
		t.Fatalf("customer chain %d, want the project's recipe", cust.chain.recipe)
	}
	m := &cust.market
	m.v, m.workshop, m.step, m.next, m.outcome = npcVisit{obj: selfID}, true, marketOrdering, projRecipes[projRecipe], orderMade
	cust.orderEvent(RecipeShopItemInfo{CrafterID: selfID, RecipeID: projRecipe, MP: 200, MaxMP: 300}, now)
	if cust.cfg.projects.open.Recipe != 0 || cust.hand.id != 0 {
		t.Fatalf("project %+v hand-over %+v, want both over", cust.cfg.projects.open, cust.hand)
	}
}

// TestHandoverExpiry checks the hand-over's ends (7.4): an unclaimed post
// goes after handoverPostTTL, a claim after handoverClaimTTL, and neither
// bot is held past them; a workshop holds its town spell's end only while
// its claim lives, and stays out of stores for handoverWait only.
func TestHandoverExpiry(t *testing.T) {
	tests := []struct {
		name  string
		claim bool
		at    time.Duration
		// custHeld and wsLive are the customer's held turn and the
		// workshop's live claim at at.
		custHeld, wsLive, wsHolds bool
	}{
		{name: "post waits", at: handoverPostTTL - time.Second, custHeld: true},
		{name: "post expired", at: handoverPostTTL + time.Second},
		{name: "claim waits", claim: true, at: handoverWait - time.Second, custHeld: true, wsLive: true, wsHolds: true},
		{name: "claim past the wait", claim: true, at: handoverWait + 2*time.Second, custHeld: true, wsLive: true},
		{name: "claim expired", claim: true, at: handoverClaimTTL + 2*time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newHandoverPair(t)
			if _, ok := p.cust.ruleHandover(at(time.Second)); !ok {
				t.Fatal("no post")
			}
			if tt.claim {
				p.ws.store = storeState{kind: storeSell}
				p.ws.world.Self.StoreType = 0
				if !p.ws.handoverHolds(at(time.Second)) {
					t.Fatal("workshop did not claim and stand ready")
				}
			}
			now := at(time.Second + tt.at)
			if _, held := p.cust.ruleHandover(now); held != tt.custHeld {
				t.Fatalf("customer held %v, want %v", held, tt.custHeld)
			}
			if live := p.ws.claimLive(now); live != tt.wsLive {
				t.Fatalf("workshop claim live %v, want %v", live, tt.wsLive)
			}
			if !tt.claim {
				return
			}
			if holds := p.ws.handoverHolds(now); holds != tt.wsHolds {
				t.Fatalf("workshop holds %v, want %v", holds, tt.wsHolds)
			}
			// Its town spell over: a live claim holds its end (no new
			// spell starts, with no spot registry, from now).
			p.ws.ws.until = now.Add(-time.Second)
			p.ws.workshopRotate(now)
			if held := p.ws.ws.until.Before(now); held != tt.wsLive {
				t.Fatalf("town spell end held %v, want %v", held, tt.wsLive)
			}
		})
	}
}

// TestHandoverCrafterRefuses checks the crafter's board-keyed exemption:
// during its claim it trades with the claimed customer only, takes only one
// unit of the claimed scroll in one row, and cancels anything else.
func TestHandoverCrafterRefuses(t *testing.T) {
	scroll := TradeItem{ObjectID: 5, TemplateID: projScroll, Count: 1}
	tests := []struct {
		name  string
		other []TradeItem
		want  actionKind
	}{
		{name: "nothing yet", want: 0},
		{name: "the scroll", other: []TradeItem{scroll}, want: actTradeConfirm},
		{name: "two scrolls", other: []TradeItem{{ObjectID: 5, TemplateID: projScroll, Count: 2}}, want: actTradeCancel},
		{name: "another item", other: []TradeItem{{ObjectID: 6, TemplateID: projPart, Count: 1}}, want: actTradeCancel},
		{name: "the scroll and adena", other: []TradeItem{scroll, {ObjectID: 7, TemplateID: adenaID, Count: 100}}, want: actTradeCancel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newHandoverPair(t)
			p.cust.ruleHandover(at(time.Second))
			ws := p.ws
			ws.store = storeState{kind: storeSell}
			ws.world.Self.StoreType = 0
			now := at(2 * time.Second)
			ws.handoverHolds(now)
			// A persona-exempt partner is refused too while the claim lives.
			ws.persona.Trade.Exempt = func(_ *World, partner int32) bool { return partner == hoStranger }
			if ws.acceptTrade(hoStranger, now) || !ws.acceptTrade(hoCustomer, now) {
				t.Fatal("workshop must accept its claimed customer only")
			}
			hoDeliver(t, ws, now, TradeStart{PartnerID: hoCustomer})
			for _, it := range tt.other {
				hoDeliver(t, ws, now, TradeOtherAdd{Item: it})
			}
			if a := ws.tradeStep(now); a.kind != tt.want {
				t.Fatalf("workshop step %v, want %v", a.kind, tt.want)
			}
		})
	}
}

// TestProjectWithdrawSteps checks the withdrawal of a complete project
// (7.4, "Completion"): the whole chain and the scroll when they keep the
// bot out of the half-speed band, else the chain's first steps that do
// (the 6 parts of the two intermediates, then the last step's part), else
// the rows of the first step that do.
func TestProjectWithdrawSteps(t *testing.T) {
	stored := []WarehouseItem{{ObjectID: 201, TemplateID: projScroll, Count: 1}, {ObjectID: 202, TemplateID: projPart, Count: 9}}
	tests := []struct {
		name    string
		maxLoad int32
		want    []WarehouseRow
		more    bool
	}{
		{name: "whole chain", maxLoad: 200, want: []WarehouseRow{{TemplateID: projScroll, Count: 1, Object: 201}, {TemplateID: projPart, Count: 7, Object: 202}}},
		{name: "first steps", maxLoad: 140, want: []WarehouseRow{{TemplateID: projScroll, Count: 1, Object: 201}, {TemplateID: projPart, Count: 6, Object: 202}}, more: true},
		{name: "first step too heavy", maxLoad: 100, want: []WarehouseRow{{TemplateID: projScroll, Count: 1, Object: 201}}, more: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPrivateBrain(t, adenaStack(1000))
			b.cfg.Travel.weights = map[int32]int32{projPart: 10, projScroll: 30}
			withProjects(b)
			openProject(b, projRecipe, t0)
			b.wh.private.Known, b.wh.private.Contents = true, stored
			b.world.Self.MaxLoad = tt.maxLoad
			if got := b.projectWithdraw(); !reflect.DeepEqual(got, tt.want) || b.proj.more != tt.more {
				t.Fatalf("withdraw %+v more %v, want %+v more %v", got, b.proj.more, tt.want, tt.more)
			}
		})
	}
}

// TestProjectToClanSteps checks the member path by steps: a clan deposit
// short of the chain with steps left makes the next withdrawal due and
// posts nothing; the deposit that brings what moved to the whole chain
// posts the order and ends the project.
func TestProjectToClanSteps(t *testing.T) {
	b := newProjectMemberBrain(t)
	scroll := b.cfg.Travel.recipes[ironRecipe].ScrollID
	b.member.project, b.proj.more = ironRecipe, true
	b.projectToClan(map[int32]int64{scroll: 1, ironOre: 1})
	if !b.proj.due || b.cfg.projects.open.Recipe != ironRecipe || b.projectLost() {
		t.Fatalf("due %v project %+v, want the next step due and the project open", b.proj.due, b.cfg.projects.open)
	}
	b.proj.more = false
	b.projectToClan(map[int32]int64{ironOre: 1})
	if b.cfg.projects.open.Recipe != 0 || len(b.cfg.CraftBoard.Orders(b.world.Clan.ID, t0)) != 1 {
		t.Fatalf("project %+v orders %+v, want the order posted and the project ended", b.cfg.projects.open, b.cfg.CraftBoard.Orders(b.world.Clan.ID, t0))
	}
}

// TestProjectCompletionRoute checks the visit's request for a complete
// project outside the clan (7.4, "Completion"): with a board workshop of
// the town that could register the scroll it withdraws the stored parts;
// with none it waits complete in the warehouse, the carried scroll going
// back there.
func TestProjectCompletionRoute(t *testing.T) {
	tests := []struct {
		name     string
		workshop bool
		want     WarehouseRequest
	}{
		{name: "hand-over target", workshop: true, want: WarehouseRequest{Withdraw: []WarehouseRow{{TemplateID: projPart, Count: 7, Object: 202}}}},
		{name: "no workshop", want: WarehouseRequest{Deposit: []WarehouseRow{{TemplateID: projScroll, Count: 1, Object: hoScroll}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newHandoverPair(t)
			cust := p.cust
			if !tt.workshop {
				cust.cfg.Market = NewStoreRegistry([]Point{{}}, nil, 5, 150)
			}
			cust.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemRemoved, Item: lootStack(111, projPart, 7)}}}, t0)
			cust.wh.private.Contents = []WarehouseItem{{ObjectID: 202, TemplateID: projPart, Count: 7}}
			cust.persona.Warehouse.Reach = privReach
			cust.queueProject(at(time.Hour))
			if !cust.wh.running || cust.wh.from != sourceProject {
				t.Fatal("no project request")
			}
			got, want := cust.wh.req, privateReq(tt.want)
			got.Anchor = Point{}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("request %+v, want %+v", got, want)
			}
		})
	}
}

// TestHandoverStoreCheck checks ruleHandoverStore (7.4/5): a claim ends the
// workshop's store session until it stood ready for handoverWait, and a
// session started past the wait is left alone.
func TestHandoverStoreCheck(t *testing.T) {
	tests := []struct {
		name     string
		at       time.Duration
		wantQuit bool
	}{
		{name: "within the wait", at: handoverWait - time.Second, wantQuit: true},
		{name: "past the wait", at: handoverWait + time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newHandoverPair(t)
			p.cust.ruleHandover(at(time.Second))
			ws := p.ws
			ws.store = storeState{kind: storeSell}
			ws.world.Self.StoreType = 0
			if !ws.handoverHolds(at(time.Second)) {
				t.Fatal("workshop did not claim and stand ready")
			}
			ws.store = storeState{kind: storeSell, step: storeAskManage}
			if _, ok := ws.ruleHandoverStore(at(time.Second + tt.at)); ok {
				t.Fatal("hand-over store check took the turn")
			}
			if quit := ws.store.step == storeQuit; quit != tt.wantQuit {
				t.Fatalf("store step %v, want quit %v", ws.store.step, tt.wantQuit)
			}
		})
	}
}
