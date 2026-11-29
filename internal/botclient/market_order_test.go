package botclient

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The workshop chain of the order tests: recipe chainLow makes the
// intermediate chainA from two chainX, chainMid makes chainB from a
// chainA and a chainY, and chainTop the Salamander Mail from a chainB and
// a chainZ. crafterObj runs a workshop at (600, 0).
const (
	crafterObj = int32(0x10000060)

	chainLow int32 = 9001
	chainMid int32 = 9002
	chainTop int32 = 9003

	chainX int32 = 7001
	chainA int32 = 7002
	chainY int32 = 7003
	chainB int32 = 7004
	chainZ int32 = 7005
)

// Carried stacks of the chain's items, by object id.
var (
	carriedX    = Item{ObjectID: 801, TemplateID: chainX, Count: 2}
	carriedY    = Item{ObjectID: 802, TemplateID: chainY, Count: 1}
	carriedZ    = Item{ObjectID: 803, TemplateID: chainZ, Count: 1}
	madeA       = Item{ObjectID: 804, TemplateID: chainA, Count: 1}
	madeB       = Item{ObjectID: 805, TemplateID: chainB, Count: 1}
	madeMail    = Item{ObjectID: 806, TemplateID: salamanderMail, Count: 1}
	allChainFee = map[int32]int32{chainLow: 100, chainMid: 100, chainTop: 1000}
)

// chainRecipes are the chain's recipes, all dwarven and at 100 %.
func chainRecipes() map[int32]datapack.Recipe {
	return map[int32]datapack.Recipe{
		chainLow: {ID: chainLow, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: chainX, Count: 2}}, Product: datapack.Ingredient{ItemID: chainA, Count: 1}},
		chainMid: {ID: chainMid, Level: 1, MPCost: 20, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: chainA, Count: 1}, {ItemID: chainY, Count: 1}}, Product: datapack.Ingredient{ItemID: chainB, Count: 1}},
		chainTop: {ID: chainTop, Level: 2, MPCost: 50, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: chainB, Count: 1}, {ItemID: chainZ, Count: 1}}, Product: datapack.Ingredient{ItemID: salamanderMail, Count: 1}},
	}
}

// newWorkshopBrain is newPeekBrain whose gear goal is the Salamander Mail no
// store offers any more (its listing gone, its price held), carrying items,
// with the chain's recipes and reference prices on its travel map and,
// unless fees is nil, crafterObj's workshop window listing fees read at t0.
func newWorkshopBrain(t *testing.T, fees map[int32]int32, items ...Item) *Brain {
	t.Helper()
	b := newPeekBrain(t, 1000000, items...)
	b.readListing(mailList(sellerObj, mailPrice), t0)
	b.endListing(sellerObj, t0)
	b.priceListings()
	m := b.cfg.Travel
	m.recipes = chainRecipes()
	m.prices = map[int32]int32{chainX: 100, chainA: 300, chainY: 200, chainB: 600, chainZ: 400, salamanderMail: 429000}
	if goal, _ := b.gearGoal(); !slices.Equal(goal, []int32{salamanderMail}) {
		t.Fatalf("gearGoal = %v, want the mail", goal)
	}
	if fees != nil {
		b.chain.seen = map[int32]seenWorkshop{crafterObj: {fees: fees, maxMP: 500, read: t0}}
	}
	return b
}

// workshopChar is crafterObj's open workshop at (600, 0).
func workshopChar() CharInfo {
	return CharInfo{ObjectID: crafterObj, Name: "crafter", Pos: Point{X: 600}, StoreType: storeTypeManufacture}
}

// workshopWindow is crafterObj's workshop window with its crafter's MP.
func workshopWindow(mp int32) RecipeShopSellList {
	return RecipeShopSellList{CrafterID: crafterObj, MP: mp, MaxMP: 500, CustomerAdena: 1000000, Offered: []WorkshopOffer{
		{RecipeID: chainLow, Cost: 100}, {RecipeID: chainMid, Cost: 100}, {RecipeID: chainTop, Cost: 1000},
	}}
}

// workshopInfo is crafterObj's 0xda for recipe with its crafter's MP.
func workshopInfo(recipe, mp int32) RecipeShopItemInfo {
	return RecipeShopItemInfo{CrafterID: crafterObj, RecipeID: recipe, MP: mp, MaxMP: 500}
}

// orderCrafted is the customer's answer of a successful order of a recipe that
// used gone and made made: the messages, the inventory change, the 0xda.
func orderCrafted(recipe int32, made Item, gone ...Item) []Event {
	ch := []ItemChange{{State: ItemAdded, Item: made}}
	for _, g := range gone {
		ch = append(ch, ItemChange{State: ItemRemoved, Item: g})
	}
	return []Event{SystemMessage{ID: msgS1CreatedS2ForS3Adena}, InventoryUpdate{Changes: ch}, workshopInfo(recipe, 300)}
}

// orderOf is the order of recipe at crafterObj.
func orderOf(recipe int32) []byte { return botwire.EncodeRequestRecipeShopMakeItem(crafterObj, recipe) }

// workshopSteps walk a bot carrying the chain's materials into the visit:
// select, click, and the window with its crafter's MP at 3 s.
func workshopSteps(mp int32, want trainerStep) []trainerStep {
	want.name, want.at, want.events = "window read", 3*time.Second, []Event{workshopWindow(mp)}
	return []trainerStep{
		{name: "workshop in sight: select", at: time.Second, events: []Event{workshopChar()}, wantRule: "market", wantKind: actSelect},
		{name: "second click opens the window", at: 2 * time.Second, events: []Event{MyTargetSelected{ObjectID: crafterObj}}, wantRule: "market", wantKind: actTalk},
		want,
	}
}

// TestWorkshopOrders walks a customer through its orders at a workshop: a
// three-step chain bottom-up with the order gate, an MP wait then resume,
// an MP wait that times out, MissingS2S1 once and twice, a silent answer,
// a payment refused, a fight, NotEnoughMP, a craft's inventory update after
// its answer or never, a failed roll, a reply that never comes and
// MaxOrders.
func TestWorkshopOrders(t *testing.T) {
	firstOrder := trainerStep{wantRule: "market", wantKind: actOrder, wantPayload: orderOf(chainLow)}
	tests := []struct {
		name      string
		maxOrders int
		mp        int32
		first     trainerStep
		steps     []trainerStep
		// final are the events of the last step, at finalAt; check
		// checks the brain after its decision.
		final   []Event
		finalAt time.Duration
		check   func(t *testing.T, b *Brain)
	}{
		{
			name: "three steps bottom-up, the gate respected", mp: 300, first: firstOrder,
			steps: []trainerStep{
				{name: "answer in: craftGap plus jitter not over", at: 3200 * time.Millisecond, events: orderCrafted(chainLow, madeA, carriedX), wantRule: "market"},
				{name: "still inside the gate", at: 3600 * time.Millisecond, wantRule: "market"},
				{name: "second step", at: 4 * time.Second, wantRule: "market", wantKind: actOrder, wantPayload: orderOf(chainMid)},
				{name: "no order before the answer", at: 4900 * time.Millisecond, wantRule: "market"},
				{name: "answer in: settle", at: 5 * time.Second, events: orderCrafted(chainMid, madeB, madeA, carriedY), wantRule: "market"},
				{name: "top step", at: 6 * time.Second, wantRule: "market", wantKind: actOrder, wantPayload: orderOf(chainTop)},
			},
			final: orderCrafted(chainTop, madeMail, madeB, carriedZ), finalAt: 7 * time.Second,
			check: func(t *testing.T, b *Brain) {
				// The gear rule wears the mail first; nothing is left to order.
				if b.market.orders != 3 {
					t.Fatalf("orders = %d, want 3", b.market.orders)
				}
				if _, ok := b.orderStep(knownWorkshop{owner: crafterObj, fees: allChainFee, level: projectCraftLevel, maxMP: 500}); ok {
					t.Fatal("orderStep: want nothing left to order")
				}
			},
		},
		{
			name: "MP wait then resume", mp: 5,
			first: trainerStep{wantRule: "market", wantKind: actMakeInfo, wantPayload: botwire.EncodeRequestRecipeShopMakeInfo(crafterObj, chainLow)},
			steps: []trainerStep{
				{name: "MP still short: wait", at: 4 * time.Second, events: []Event{workshopInfo(chainLow, 5)}, wantRule: "market"},
				{name: "one 0xb5 per 10 s", at: 12 * time.Second, wantRule: "market"},
				{name: "next 0xb5", at: 13 * time.Second, wantRule: "market", wantKind: actMakeInfo},
				{name: "MP back: order", at: 14 * time.Second, events: []Event{workshopInfo(chainLow, 300)}, wantRule: "market", wantKind: actOrder, wantPayload: orderOf(chainLow)},
			},
			check: func(t *testing.T, b *Brain) {
				if !b.market.active() || b.market.orders != 1 || !b.market.mpUntil.IsZero() {
					t.Fatalf("visit %+v, want it ordering with no MP wait", b.market)
				}
			},
		},
		{
			name: "MP wait times out: leave and cool down", mp: 5,
			first:   trainerStep{wantRule: "market", wantKind: actMakeInfo},
			finalAt: 3*time.Second + 3*time.Minute,
			check: func(t *testing.T, b *Brain) {
				want := at(3*time.Second + 3*time.Minute + b.persona.Market.Cooldown)
				if b.market.active() || !b.market.cooled[crafterObj].Equal(want) {
					t.Fatalf("visit %+v, want it over and the crafter cooled until %v", b.market, want)
				}
			},
		},
		{
			// The server refuses with MissingS2S1 before it destroys
			// anything (craft.MakeFor), so no inventory update comes.
			name: "MissingS2S1 plans again, a second one ends the visit", mp: 300, first: firstOrder,
			steps: []trainerStep{
				{name: "refused, plan again", at: 3200 * time.Millisecond, events: []Event{SystemMessage{ID: msgMissingS2S1ToCreate}, workshopInfo(chainLow, 300)}, wantRule: "market"},
				{name: "same step ordered again", at: 4 * time.Second, wantRule: "market", wantKind: actOrder, wantPayload: orderOf(chainLow)},
			},
			final:   []Event{SystemMessage{ID: msgMissingS2S1ToCreate}, workshopInfo(chainLow, 300)},
			finalAt: 4200 * time.Millisecond,
			check: func(t *testing.T, b *Brain) {
				if b.market.active() || !b.market.cooled[crafterObj].Equal(at(4200*time.Millisecond+b.persona.Market.Cooldown)) {
					t.Fatalf("visit %+v, want it over after the second refusal, the crafter cooled", b.market)
				}
			},
		},
		{
			name: "MissingS2S1 with the materials gone ends the visit", mp: 300, first: firstOrder,
			final:   []Event{SystemMessage{ID: msgMissingS2S1ToCreate}, InventoryUpdate{Changes: []ItemChange{{State: ItemRemoved, Item: carriedX}}}, workshopInfo(chainLow, 300)},
			finalAt: 3200 * time.Millisecond,
			check: func(t *testing.T, b *Brain) {
				if want := []datapack.Ingredient{{ItemID: chainX, Count: 2}}; !slices.Equal(b.chain.lacks, want) {
					t.Fatalf("lacks = %v, want %v", b.chain.lacks, want)
				}
				if b.market.active() {
					t.Fatalf("visit %+v, want it over with no step to order", b.market)
				}
			},
		},
		{
			name: "silent 0xda ends the visit", mp: 300, first: firstOrder,
			final: []Event{workshopInfo(chainLow, 300)}, finalAt: 3200 * time.Millisecond,
			check: visitCooled(3200 * time.Millisecond),
		},
		{
			name: "NotEnoughAdena ends the visit", mp: 300, first: firstOrder,
			final: []Event{SystemMessage{ID: msgNotEnoughAdena}, workshopInfo(chainLow, 300)}, finalAt: 3200 * time.Millisecond,
			check: visitCooled(3200 * time.Millisecond),
		},
		{
			name: "combat refusal with no 0xda ends the visit", mp: 300, first: firstOrder,
			final: []Event{SystemMessage{ID: msgCantOperateStoreDuringCombat}}, finalAt: 3200 * time.Millisecond,
			check: visitCooled(3200 * time.Millisecond),
		},
		{
			name: "NotEnoughMP waits for MP", mp: 300, first: firstOrder,
			steps: []trainerStep{
				{name: "refused for MP", at: 3200 * time.Millisecond, events: []Event{SystemMessage{ID: msgNotEnoughMP}, workshopInfo(chainLow, 5)}, wantRule: "market"},
				{name: "MP short: 0xb5", at: 4 * time.Second, wantRule: "market", wantKind: actMakeInfo, wantPayload: botwire.EncodeRequestRecipeShopMakeInfo(crafterObj, chainLow)},
			},
			check: func(t *testing.T, b *Brain) {
				if !b.market.active() || !b.market.mpUntil.Equal(at(4*time.Second+b.persona.Market.MPWait)) {
					t.Fatalf("visit %+v, want it waiting for MP", b.market)
				}
			},
		},
		{
			name: "inventory update after the 0xda: the next step waits for it", mp: 300, first: firstOrder,
			steps: []trainerStep{
				{name: "made, inventory not in", at: 3200 * time.Millisecond, events: []Event{SystemMessage{ID: msgS1CreatedS2ForS3Adena}, workshopInfo(chainLow, 300)}, wantRule: "market"},
				{name: "gate over, still waiting", at: 4 * time.Second, wantRule: "market"},
				{name: "inventory in: second step", at: 4100 * time.Millisecond, events: []Event{InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: madeA}, {State: ItemRemoved, Item: carriedX}}}}, wantRule: "market", wantKind: actOrder, wantPayload: orderOf(chainMid)},
			},
			check: func(t *testing.T, b *Brain) {
				if !b.market.active() || b.market.orders != 2 {
					t.Fatalf("visit %+v, want two orders", b.market)
				}
			},
		},
		{
			name: "no inventory update after a roll ends the visit", mp: 300, first: firstOrder,
			steps: []trainerStep{
				{name: "made, inventory not in", at: 3200 * time.Millisecond, events: []Event{SystemMessage{ID: msgS1CreatedS2ForS3Adena}, workshopInfo(chainLow, 300)}, wantRule: "market"},
				{name: "still waiting", at: 8100 * time.Millisecond, wantRule: "market"},
			},
			finalAt: 8200 * time.Millisecond,
			check:   visitCooled(8200 * time.Millisecond),
		},
		{
			name: "failed roll counted and planned again", mp: 300, first: firstOrder,
			final:   []Event{SystemMessage{ID: msgS1FailedToCreateS2ForS3Adena}, InventoryUpdate{Changes: []ItemChange{{State: ItemRemoved, Item: carriedX}}}, workshopInfo(chainLow, 290)},
			finalAt: 3200 * time.Millisecond,
			check: func(t *testing.T, b *Brain) {
				want := []datapack.Ingredient{{ItemID: chainX, Count: 2}}
				if b.chain.failed != 1 || !slices.Equal(b.chain.lacks, want) || b.market.active() {
					t.Fatalf("chain %+v visit %+v, want one failure, the lost chainX lacking, the visit over", b.chain, b.market)
				}
			},
		},
		{
			name: "no answer in 5 s ends the visit", mp: 300, first: firstOrder,
			steps: []trainerStep{
				{name: "waiting for the answer", at: 7900 * time.Millisecond, wantRule: "market"},
			},
			finalAt: 8 * time.Second,
			check: func(t *testing.T, b *Brain) {
				if b.market.active() || !b.market.cooled[crafterObj].Equal(at(8*time.Second+b.persona.Market.Cooldown)) {
					t.Fatalf("visit %+v, want it over and the crafter cooled", b.market)
				}
			},
		},
		{
			name: "MaxOrders stops a visit", maxOrders: 2, mp: 300, first: firstOrder,
			steps: []trainerStep{
				{name: "first answer", at: 3200 * time.Millisecond, events: orderCrafted(chainLow, madeA, carriedX), wantRule: "market"},
				{name: "second step", at: 4 * time.Second, wantRule: "market", wantKind: actOrder, wantPayload: orderOf(chainMid)},
			},
			final: orderCrafted(chainMid, madeB, madeA, carriedY), finalAt: 5 * time.Second,
			check: func(t *testing.T, b *Brain) {
				if b.market.active() || !b.market.cooled.held(crafterObj, at(5*time.Second)) {
					t.Fatalf("visit %+v, want it over after two orders, the crafter cooled", b.market)
				}
				if _, ok := b.orderStep(knownWorkshop{owner: crafterObj, fees: allChainFee, level: projectCraftLevel, maxMP: 500}); !ok {
					t.Fatal("orderStep: want the top step still to order")
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newWorkshopBrain(t, allChainFee, carriedX, carriedY, carriedZ)
			if tc.maxOrders > 0 {
				b.persona.Market.MaxOrders = tc.maxOrders
			}
			runTrainerSteps(t, b, append(workshopSteps(tc.mp, tc.first), tc.steps...))
			if b.chain.recipe != chainTop {
				t.Fatalf("chain recipe = %d, want %d", b.chain.recipe, chainTop)
			}
			if tc.finalAt > 0 {
				now := at(tc.finalAt)
				if err := b.handle(tc.final, now); err != nil {
					t.Fatal(err)
				}
				if rule, a := b.decide(now); rule == "market" && (a.kind == actOrder || a.kind == actMakeInfo) {
					t.Fatalf("decide = %q %d, want no order", rule, a.kind)
				}
			}
			tc.check(t, b)
		})
	}
}

// visitCooled checks that the workshop visit is over and its crafter cooled
// from d.
func visitCooled(d time.Duration) func(t *testing.T, b *Brain) {
	return func(t *testing.T, b *Brain) {
		t.Helper()
		if b.market.active() || !b.market.cooled[crafterObj].Equal(at(d+b.persona.Market.Cooldown)) {
			t.Fatalf("visit %+v, want it over and the crafter cooled from %v", b.market, d)
		}
	}
}

// TestWorkshopCapable plans the chain only at a workshop that lists every
// step and the top recipe within its Create Item: a seen player workshop
// missing a step, or the top, is not capable, nor is a board workshop whose
// Create Item is under the top recipe's level.
func TestWorkshopCapable(t *testing.T) {
	without := func(id int32) map[int32]int32 {
		fees := map[int32]int32{}
		for r, f := range allChainFee {
			if r != id {
				fees[r] = f
			}
		}
		return fees
	}
	board := func(createItem int32) marketView {
		l := marketListing{kind: storeManufacture, owner: crafterObj, createItem: createItem, maxMP: 500}
		for _, r := range []int32{chainLow, chainMid, chainTop} {
			l.craft = append(l.craft, marketCraftRow{recipe: r, product: chainRecipes()[r].Product.ItemID, fee: allChainFee[r]})
		}
		return marketView{version: 1, listings: []marketListing{l}}
	}
	tests := []struct {
		name  string
		fees  map[int32]int32
		board marketView
		want  bool
	}{
		{name: "player workshop listing every step", fees: allChainFee, want: true},
		{name: "player workshop missing the middle step", fees: without(chainMid)},
		{name: "player workshop missing the top", fees: without(chainTop)},
		{name: "board workshop at Create Item 2", board: board(2), want: true},
		{name: "board workshop at Create Item 1", board: board(1)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newWorkshopBrain(t, tc.fees, carriedX, carriedY, carriedZ)
			b.board = tc.board
			b.world.Apply(workshopChar(), t0)
			rule, a := b.decide(at(time.Second))
			if got := b.chain.recipe == chainTop; got != tc.want {
				t.Fatalf("chain recipe = %d, want capable %v", b.chain.recipe, tc.want)
			}
			if got := rule == "market" && a.kind == actSelect; got != tc.want {
				t.Fatalf("decide = %q %d, want a visit %v", rule, a.kind, tc.want)
			}
		})
	}
}

// TestChainMaterials keeps the chain's materials and buys its lacking base
// materials in the chain tier: the one a spawned merchant sells in the
// shop errand, the other in the market errand at most at its reference
// price.
func TestChainMaterials(t *testing.T) {
	b := newWorkshopBrain(t, allChainFee, carriedX)
	b.cfg.Travel.spawnedSold = map[int32]bool{chainZ: true}
	b.chainTick(at(time.Second))
	if b.chain.recipe != chainTop {
		t.Fatalf("chain recipe = %d, want %d", b.chain.recipe, chainTop)
	}
	for _, id := range []int32{chainX, chainA, chainY, chainB, chainZ} {
		if !b.keeps(id) {
			t.Errorf("keeps(%d) = false, want the chain's material kept", id)
		}
	}
	if b.keeps(salamanderMail) {
		t.Error("keeps(mail) = true, want the product left to the gear rule")
	}
	if got, want := b.chainLacks(true), []buyRow{{Item: chainZ, Count: 1}}; !slices.Equal(got, want) {
		t.Errorf("merchant lacks = %v, want %v", got, want)
	}
	if !slices.Contains(b.wants(false), want{buyRow: buyRow{Item: chainZ, Count: 1}, tier: tierChain}) {
		t.Errorf("wants = %v, want chainZ in the chain tier", b.wants(false))
	}
	if !slices.Contains(b.marketWants(), want{buyRow: buyRow{Item: chainY, Count: 1}, tier: tierChain}) {
		t.Errorf("marketWants = %v, want chainY in the chain tier", b.marketWants())
	}
	list := func(price int32) PrivateStoreListSell {
		return PrivateStoreListSell{OwnerID: sellerObj, BuyerAdena: 1000000, Items: []StoreItem{{ObjectID: 910, TemplateID: chainY, Count: 3, Price: price, ReferencePrice: 200}}}
	}
	if rows := b.marketRows(list(201)); len(rows) != 0 {
		t.Errorf("marketRows over the reference price = %v, want none", rows)
	}
	if rows, want := b.marketRows(list(200)), []storeRow{{Object: 910, Count: 1, Price: 200}}; !slices.Equal(rows, want) {
		t.Errorf("marketRows at the reference price = %v, want %v", rows, want)
	}
	// A bought chainY nets out of the lacks until the next plan.
	b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: carriedY}}}, at(2*time.Second))
	if got := b.chainLacks(false); len(got) != 0 {
		t.Errorf("market lacks after buying = %v, want none", got)
	}
}

// TestWorkshopPeek peeks at a workshop in sight no click or board listing
// names, for a gear goal piece a recipe makes and no store offers: the
// window it reads makes the workshop known, the chain is planned at it and
// the visit orders its first step. The peek restarts the peek gap.
func TestWorkshopPeek(t *testing.T) {
	b := newWorkshopBrain(t, nil, carriedX, carriedY, carriedZ)
	runTrainerSteps(t, b, workshopSteps(300, trainerStep{wantRule: "market", wantKind: actOrder, wantPayload: orderOf(chainLow)}))
	if b.chain.recipe != chainTop {
		t.Fatalf("chain recipe = %d, want %d", b.chain.recipe, chainTop)
	}
	if want := at(time.Second + b.persona.Market.PeekGap); !b.listings.nextPeek.Equal(want) {
		t.Fatalf("nextPeek = %v, want %v", b.listings.nextPeek, want)
	}
}
