package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Carried stacks of the chain's items, by object id.
var (
	carriedX = botclient.Item{ObjectID: 801, TemplateID: chainX, Count: 2}
	carriedY = botclient.Item{ObjectID: 802, TemplateID: chainY, Count: 1}
	carriedZ = botclient.Item{ObjectID: 803, TemplateID: chainZ, Count: 1}
	madeA    = botclient.Item{ObjectID: 804, TemplateID: chainA, Count: 1}
	madeB    = botclient.Item{ObjectID: 805, TemplateID: chainB, Count: 1}
	madeMail = botclient.Item{ObjectID: 806, TemplateID: shirt, Count: 1}

	allChainFee = map[int32]int32{chainLow: 100, chainMid: 100, chainTop: 1000}
)

// newChainRig is a rig whose gear goal is the shirt, which the chain's top recipe makes,
// carrying the chain's materials and 1,000,000 adena, with crafter's workshop window
// listing allChainFee read at t0, and the chain planned.
func newChainRig(t *testing.T, items ...botclient.Item) *rig {
	t.Helper()
	items = append([]botclient.Item{adena(1000000), carriedX, carriedY, carriedZ}, items...)
	r := newRig(t, func(p *botclient.Persona) { p.Supply.Extra = nil }, items...)
	r.useGear()
	r.m.chain.seen = map[int32]seenWorkshop{crafter: {fees: allChainFee, maxMP: 500, read: t0}}
	r.m.ChainTick(t0)
	if recipe, product := r.m.ChainRecipe(); recipe != chainTop || product != shirt {
		t.Fatalf("chain = %d %d, want the top recipe of the shirt", recipe, product)
	}
	return r
}

// workshopWindow is crafter's workshop window with its crafter's MP.
func workshopWindow(mp int32) botclient.RecipeShopSellList {
	return botclient.RecipeShopSellList{CrafterID: crafter, MP: mp, MaxMP: 500, CustomerAdena: 1000000, Offered: []botclient.WorkshopOffer{
		{RecipeID: chainLow, Cost: 100}, {RecipeID: chainMid, Cost: 100}, {RecipeID: chainTop, Cost: 1000},
	}}
}

// info is crafter's 0xda for recipe with its crafter's MP.
func info(recipe, mp int32) botclient.RecipeShopItemInfo {
	return botclient.RecipeShopItemInfo{CrafterID: crafter, RecipeID: recipe, MP: mp, MaxMP: 500}
}

// orderOf is the order of recipe at crafter.
func orderOf(recipe int32) []byte { return botwire.EncodeRequestRecipeShopMakeItem(crafter, recipe) }

// reply tells the world and the market the events of the server's answer at now.
func (r *rig) reply(now time.Time, evs ...botclient.Event) {
	r.t.Helper()
	for _, ev := range evs {
		r.w.Apply(ev, now)
		r.m.Order(ev, now)
		r.m.Event(ev)
	}
}

// crafted is the customer's answer of a successful order of recipe that used gone and made
// made: the message, the inventory change, the 0xda.
func crafted(recipe int32, made botclient.Item, gone ...botclient.Item) []botclient.Event {
	ch := []botclient.ItemChange{{State: botclient.ItemAdded, Item: made}}
	for _, g := range gone {
		ch = append(ch, botclient.ItemChange{State: botclient.ItemRemoved, Item: g})
	}
	return []botclient.Event{botclient.SystemMessage{ID: botclient.MsgS1CreatedS2ForS3Adena}, botclient.InventoryUpdate{Changes: ch}, info(recipe, 300)}
}

// atWorkshop walks the rig into the visit: the workshop in sight, the selection, the click
// and the window with its crafter's MP at 3 s.
func atWorkshop(t *testing.T, r *rig, mp int32) {
	t.Helper()
	r.w.Apply(botclient.CharInfo{ObjectID: crafter, Name: "crafter", Pos: Point{X: 60}, StoreType: botclient.StoreTypeManufacture}, t0)
	if a, ok := r.rule(at(time.Second)); !ok || a.Kind() != botclient.ActSelect {
		t.Fatalf("workshop in sight: %v %v, want the selection", a.Kind(), ok)
	}
	r.target(crafter, at(2*time.Second))
	if a, ok := r.rule(at(2 * time.Second)); !ok || a.Kind() != botclient.ActTalk {
		t.Fatalf("selected: %v %v, want the second click", a.Kind(), ok)
	}
	r.reply(at(3*time.Second), workshopWindow(mp))
}

// wantOrder expects the next frame at now to be the order of recipe.
func wantOrder(t *testing.T, r *rig, now time.Duration, recipe int32) {
	t.Helper()
	a, ok := r.rule(at(now))
	if !ok || a.Kind() != botclient.ActOrder || string(a.Payload()) != string(orderOf(recipe)) {
		t.Fatalf("at %v: %v %v %x, want the order of %d", now, a.Kind(), ok, a.Payload(), recipe)
	}
}

// wantHeld expects the turn held at now with the visit running.
func wantHeld(t *testing.T, r *rig, now time.Duration) {
	t.Helper()
	if a, ok := r.rule(at(now)); !ok || a.Kind() != 0 || !r.m.Active() {
		t.Fatalf("at %v: %v %v active %v, want the turn held", now, a.Kind(), ok, r.m.Active())
	}
}

// wantOver expects the visit over after the rule at now, the crafter cooling down and the
// give-ups as given.
func wantOver(t *testing.T, r *rig, now time.Duration, gave ...string) {
	t.Helper()
	if _, ok := r.rule(at(now)); ok || r.m.Active() {
		t.Fatalf("at %v: visit running %v, want it over", now, r.m.Active())
	}
	if !r.m.cooled.Held(crafter, at(now)) {
		t.Fatal("the crafter is not cooling down")
	}
	if got := r.gaveUp(); !slices.Equal(got, gave) {
		t.Fatalf("give-ups %v, want %v", got, gave)
	}
}

// TestWorkshopOrders walks a customer through three steps bottom-up, each only after the
// last one's answer, its settle and the order gate (CraftGap plus a jitter), and ends the
// visit once nothing is left to order.
func TestWorkshopOrders(t *testing.T) {
	r := newChainRig(t)
	atWorkshop(t, r, 300)
	wantOrder(t, r, 3*time.Second, chainLow)
	wantHeld(t, r, 3100*time.Millisecond) // the answer is awaited
	r.reply(at(3200*time.Millisecond), crafted(chainLow, madeA, carriedX)...)
	wantHeld(t, r, 3500*time.Millisecond) // inside the gate: CraftGap and the jitter
	wantOrder(t, r, 3700*time.Millisecond, chainMid)
	r.reply(at(4*time.Second), crafted(chainMid, madeB, madeA, carriedY)...)
	wantHeld(t, r, 4300*time.Millisecond)
	wantOrder(t, r, 4500*time.Millisecond, chainTop)
	r.reply(at(5*time.Second), crafted(chainTop, madeMail, madeB, carriedZ)...)
	if r.m.v.orders != 3 {
		t.Fatalf("orders = %d, want 3", r.m.v.orders)
	}
	wantOver(t, r, 5500*time.Millisecond)
}

// TestWorkshopMP waits beside the workshop for the crafter's MP, asking once per
// makeInfoGap, and resumes once it is back; one that does not come in MPWait ends the
// visit.
func TestWorkshopMP(t *testing.T) {
	t.Run("resume", func(t *testing.T) {
		r := newChainRig(t)
		atWorkshop(t, r, 5)
		a, ok := r.rule(at(3 * time.Second))
		if !ok || a.Kind() != botclient.ActMakeInfo || string(a.Payload()) != string(botwire.EncodeRequestRecipeShopMakeInfo(crafter, chainLow)) {
			t.Fatalf("MP short: %v %v, want the 0xb5", a.Kind(), ok)
		}
		r.reply(at(4*time.Second), info(chainLow, 5))
		wantHeld(t, r, 12*time.Second) // one 0xb5 per 10 s
		if a, ok := r.rule(at(13 * time.Second)); !ok || a.Kind() != botclient.ActMakeInfo {
			t.Fatalf("next: %v %v, want the 0xb5", a.Kind(), ok)
		}
		r.reply(at(14*time.Second), info(chainLow, 300))
		wantOrder(t, r, 14*time.Second, chainLow)
		if r.m.v.orders != 1 || !r.m.v.mpUntil.IsZero() {
			t.Fatalf("visit %+v, want it ordering with no MP wait", r.m.v)
		}
	})
	t.Run("times out", func(t *testing.T) {
		r := newChainRig(t)
		atWorkshop(t, r, 5)
		r.rule(at(3 * time.Second))
		wantOver(t, r, 3*time.Second+r.p.Market.MPWait, "step=list reason=timeout")
	})
	t.Run("a refusal for MP waits for it", func(t *testing.T) {
		r := newChainRig(t)
		atWorkshop(t, r, 300)
		wantOrder(t, r, 3*time.Second, chainLow)
		r.reply(at(3200*time.Millisecond), botclient.SystemMessage{ID: botclient.MsgNotEnoughMP}, info(chainLow, 5))
		if a, ok := r.rule(at(4 * time.Second)); !ok || a.Kind() != botclient.ActMakeInfo {
			t.Fatalf("MP short: %v %v, want the 0xb5", a.Kind(), ok)
		}
		if !r.m.v.mpUntil.Equal(at(4*time.Second + r.p.Market.MPWait)) {
			t.Fatalf("mpUntil = %v, want MPWait on", r.m.v.mpUntil)
		}
	})
}

// TestWorkshopRefused ends the visit on a silent 0xda, a payment refused, a fight, an
// order that never gets an answer and the orders' cap; MissingS2S1 once plans again and a
// second time for the same step ends it.
func TestWorkshopRefused(t *testing.T) {
	t.Run("silent 0xda", func(t *testing.T) {
		r := newChainRig(t)
		atWorkshop(t, r, 300)
		wantOrder(t, r, 3*time.Second, chainLow)
		r.reply(at(3200*time.Millisecond), info(chainLow, 300))
		wantOver(t, r, 3200*time.Millisecond, "step=request reason=unanswered")
	})
	t.Run("not enough adena", func(t *testing.T) {
		r := newChainRig(t)
		atWorkshop(t, r, 300)
		wantOrder(t, r, 3*time.Second, chainLow)
		r.reply(at(3200*time.Millisecond), botclient.SystemMessage{ID: botclient.MsgNotEnoughAdena}, info(chainLow, 300))
		wantOver(t, r, 3200*time.Millisecond, "step=request reason=unaffordable")
	})
	t.Run("combat refusal with no 0xda", func(t *testing.T) {
		r := newChainRig(t)
		atWorkshop(t, r, 300)
		wantOrder(t, r, 3*time.Second, chainLow)
		r.reply(at(3200*time.Millisecond), botclient.SystemMessage{ID: botclient.MsgCantOperateStoreDuringCombat})
		wantOver(t, r, 3200*time.Millisecond, "step=request reason=refused")
	})
	t.Run("no answer", func(t *testing.T) {
		r := newChainRig(t)
		atWorkshop(t, r, 300)
		wantOrder(t, r, 3*time.Second, chainLow)
		wantHeld(t, r, 3*time.Second+ReplyWait-time.Millisecond)
		wantOver(t, r, 3*time.Second+ReplyWait, "step=request reason=unanswered")
	})
	t.Run("MissingS2S1 plans again, a second one ends the visit", func(t *testing.T) {
		r := newChainRig(t)
		atWorkshop(t, r, 300)
		wantOrder(t, r, 3*time.Second, chainLow)
		r.reply(at(3200*time.Millisecond), botclient.SystemMessage{ID: botclient.MsgMissingS2S1ToCreate}, info(chainLow, 300))
		wantHeld(t, r, 3300*time.Millisecond)
		wantOrder(t, r, 4*time.Second, chainLow)
		r.reply(at(4200*time.Millisecond), botclient.SystemMessage{ID: botclient.MsgMissingS2S1ToCreate}, info(chainLow, 300))
		wantOver(t, r, 4200*time.Millisecond, "step=request reason=refused")
	})
	t.Run("MaxOrders", func(t *testing.T) {
		r := newChainRig(t)
		r.p.Market.MaxOrders = 1
		atWorkshop(t, r, 300)
		wantOrder(t, r, 3*time.Second, chainLow)
		r.reply(at(3200*time.Millisecond), crafted(chainLow, madeA, carriedX)...)
		wantOver(t, r, 4*time.Second)
	})
}

// TestWorkshopInventory picks the next step on a fresh inventory: after a roll the order
// waits for the craft's inventory update, which none within ReplyWait ends the visit; a
// failed roll is counted and plans again.
func TestWorkshopInventory(t *testing.T) {
	t.Run("update after the answer", func(t *testing.T) {
		r := newChainRig(t)
		atWorkshop(t, r, 300)
		wantOrder(t, r, 3*time.Second, chainLow)
		r.reply(at(3200*time.Millisecond), botclient.SystemMessage{ID: botclient.MsgS1CreatedS2ForS3Adena}, info(chainLow, 300))
		wantHeld(t, r, 4*time.Second) // the gate is over, the update is not in
		r.reply(at(4100*time.Millisecond), botclient.InventoryUpdate{Changes: []botclient.ItemChange{
			{State: botclient.ItemAdded, Item: madeA}, {State: botclient.ItemRemoved, Item: carriedX},
		}})
		wantOrder(t, r, 4100*time.Millisecond, chainMid)
	})
	t.Run("no update ends the visit", func(t *testing.T) {
		r := newChainRig(t)
		atWorkshop(t, r, 300)
		wantOrder(t, r, 3*time.Second, chainLow)
		r.reply(at(3200*time.Millisecond), botclient.SystemMessage{ID: botclient.MsgS1CreatedS2ForS3Adena}, info(chainLow, 300))
		wantHeld(t, r, 3200*time.Millisecond+ReplyWait-time.Millisecond)
		wantOver(t, r, 3200*time.Millisecond+ReplyWait, "step=request reason=unanswered")
	})
	t.Run("a failed roll", func(t *testing.T) {
		r := newChainRig(t)
		atWorkshop(t, r, 300)
		wantOrder(t, r, 3*time.Second, chainLow)
		r.reply(at(3200*time.Millisecond), botclient.SystemMessage{ID: botclient.MsgS1FailedToCreateS2ForS3Adena},
			botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: carriedX}}}, info(chainLow, 300))
		if r.m.chain.failed != 1 || !r.m.chain.nextPlan.Equal(at(3200*time.Millisecond)) {
			t.Fatalf("failed %d next plan %v, want the failure counted and the plan due", r.m.chain.failed, r.m.chain.nextPlan)
		}
	})
}

// TestStartOrder checks which workshops a visit starts at: one in sight that lists the
// chain's recipe and whose step the bot carries the materials and fee of.
func TestStartOrder(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		want  bool
	}{
		{name: "workshop in sight", want: true},
		{name: "owner cooling down", setup: func(r *rig) { r.m.cooled[crafter] = at(time.Hour) }},
		{name: "the check gap is running", setup: func(r *rig) { r.m.chain.nextCheck = at(time.Minute) }},
		{name: "the fee is out of reach", setup: func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1050), carriedX, carriedY, carriedZ}}, t0)
		}},
		{name: "no materials", setup: func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000000)}}, t0)
		}},
		{name: "the workshop does not list the recipe", setup: func(r *rig) {
			r.m.chain.seen[crafter] = seenWorkshop{fees: map[int32]int32{chainLow: 100}, maxMP: 500, read: t0}
		}},
		{name: "a fight", setup: func(r *rig) { r.w.Self.InCombat = true }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newChainRig(t)
			r.w.Apply(botclient.CharInfo{ObjectID: crafter, Name: "crafter", Pos: Point{X: 600}, StoreType: botclient.StoreTypeManufacture}, t0)
			if tc.setup != nil {
				tc.setup(r)
			}
			if _, got := r.rule(at(time.Second)); got != tc.want {
				t.Fatalf("a visit matched = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestWorkshopPeek reads the window of a workshop in sight no listing or click names, once
// per PeekGap, when a gear goal piece no store offers is a recipe's product; the window is
// then a seen workshop.
func TestWorkshopPeek(t *testing.T) {
	r := newChainRig(t)
	delete(r.m.chain.seen, crafter)
	r.m.ChainTick(at(time.Minute))
	r.w.Apply(botclient.CharInfo{ObjectID: crafter, Name: "crafter", Pos: Point{X: 60}, StoreType: botclient.StoreTypeManufacture}, t0)
	if a, ok := r.rule(at(time.Second)); !ok || a.Kind() != botclient.ActSelect || !r.m.v.workshop {
		t.Fatalf("an unknown workshop in sight: %v %v, want a peek", a.Kind(), ok)
	}
	if !r.m.nextPeek.Equal(at(time.Second + r.p.Market.PeekGap)) {
		t.Fatalf("nextPeek = %v, want one PeekGap on", r.m.nextPeek)
	}
	r.target(crafter, at(2*time.Second))
	r.rule(at(2 * time.Second))
	r.reply(at(3*time.Second), workshopWindow(300))
	if w, ok := r.m.workshopOf(crafter, at(3*time.Second)); !ok || !w.Lists(chainTop) || w.MaxMP != 500 {
		t.Fatalf("the window was not read as a seen workshop: %v %v", w, ok)
	}
	// A store offering the shirt within its cap makes the peek pointless.
	r2 := newChainRig(t)
	delete(r2.m.chain.seen, crafter)
	r2.m.Listing(listOf(seller, 0, botclient.StoreItem{ObjectID: 9, TemplateID: shirt, Count: 1, Price: 2000, ReferencePrice: 2430}), t0)
	if r2.m.wantsCraft(at(time.Second)) {
		t.Fatal("wantsCraft with a store offering the piece")
	}
}

// TestChainKeepsAndLacks plans the chain of the shirt with the base materials the bot
// lacks: the keeps are every material of its steps, the lacks those it neither carries nor
// stores, split by whether a spawned merchant sells them.
func TestChainKeepsAndLacks(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Supply.Extra = nil }, adena(1000000), carriedX)
	r.useGear()
	r.m.chain.seen = map[int32]seenWorkshop{crafter: {fees: allChainFee, maxMP: 500, read: t0}}
	r.m.ChainTick(t0)
	for _, id := range []int32{chainX, chainA, chainY, chainB, chainZ} {
		if !r.m.ChainKeeps(id) {
			t.Errorf("the chain does not keep %d", id)
		}
	}
	if r.m.ChainKeeps(adenaID) || r.m.ChainKeeps(skinTpl) {
		t.Error("the chain keeps adena or a stranger")
	}
	lacks := r.m.ChainLacks(false)
	if want := []int32{chainY, chainZ}; len(lacks) != 2 || lacks[0].Item != want[0] || lacks[1].Item != want[1] {
		t.Fatalf("ChainLacks = %v, want the Y and the Z", lacks)
	}
	if got := r.m.ChainLacks(true); len(got) != 0 {
		t.Fatalf("ChainLacks(sold) = %v, want none", got)
	}
	// What came since nets out.
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: carriedY}}}, t0)
	if got := r.m.ChainLacks(false); len(got) != 1 || got[0].Item != chainZ {
		t.Fatalf("ChainLacks = %v, want the Z only", got)
	}
	if got := r.m.Wants(); len(got) != 0 {
		t.Fatalf("Wants = %v, want none: no merchant sells the chain's materials", got)
	}
}
