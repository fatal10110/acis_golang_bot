package e2e

import (
	"encoding/binary"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

const (
	// towerShieldScrollPrice is the Tower Shield scroll's reference price
	// (items/2200-2299.xml, item 2223): the least the sale pays, the
	// workshop's want of it on the board pricing it (scrollSale, DH1).
	towerShieldScrollPrice int32 = 5160
	// saleWorkshopAdena pays the sale's price past the workshop tier's
	// floor (10000), as salePays asks at the claim and again at the add,
	// with the town spell's warehouse fees on top.
	saleWorkshopAdena int32 = 30000
	// saleVisit bounds the farmer's way from its spot to the sale's
	// settlement: the supply trip gap (10 minutes, supplytrip.go), the walk
	// to town, the post, the claim and the trade.
	saleVisit = 15 * time.Minute
	// scrollGone bounds the wait for the InventoryUpdate that removes the
	// registered scroll after the book: a few ticks of the server's 333 ms
	// batching and the network.
	scrollGone = 10 * time.Second
)

// saleFarmerPersona is the sale farmer's: the project farmer's
// (projectFarmerPersona) with the recipe project off, so the scroll it
// carries is a sale scroll, never a project's (saleScroll); the scroll
// sale stays on at its defaults (SellScrolls, SellGrade D). Every value is
// a persona default (D6), not a safety limit.
func saleFarmerPersona() botclient.Persona {
	p := projectFarmerPersona()
	p.Project.Enabled = false
	return p
}

// TestLiveMarketScrollSale plays the recipe scroll sale, adena for the
// scroll (#921, #903, docs/crafter-market.md section 7.4, D57). A level-15
// Human Fighter farmer, no workshop, carries a Tower Shield scroll the GM
// gave it (a C-grade product's, a sale scroll) and farms the newbie spots
// next to Talking Island. Its town visit, a supply trip gap later, finds a
// board workshop in town that buys the scroll: a Dwarven Fighter of
// Create Item level 5 (the recipe's level) knowing only the gaiters
// recipe, with adena past its floor. The farmer posts the sale at the
// workshop's want of the scroll on the board (DH1), at least its reference
// price, the workshop claims it and ends its store
// session, the farmer sends the claim's one trade request, the workshop
// adds the price in adena first, the farmer adds the scroll, the workshop
// confirms and the farmer confirms last; the server settles the trade, the
// farmer's adena rises by the price and the workshop registers the
// recipe. No merchant is sold the scroll.
func TestLiveMarketScrollSale(t *testing.T) {
	t.Parallel()
	liveMarketScrollSale(t, armPresent)
}

// liveMarketScrollSale is the scenario of TestLiveMarketScrollSale with the workshop and the
// farmer on the arm's brain (the arm's session; its persona is the scenario's own), the farmer an
// account of the group beside the arm's suffix.
func liveMarketScrollSale(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &marketTI)
	alone(t, &newbieSpots)
	ctx := scenarioCtx(t, 22*time.Minute)
	travel, items := townData(t, tg)
	spots := spotRegistry(t, tg)
	board := marketBoard(travel)
	gm := enterGM(t, ctx, tg)
	wsAcc, _ := tg.Account("mks", 1)
	farmAcc, _ := tg.Account("mks"+arm.suffix, 2)
	strip(t, ctx, tg, gm, with(items, append(slices.Clone(consumables), towerShieldScroll, towerShield)...), farmAcc, &botclient.HumanFighter,
		stripEnd{at: nearKeeper, adena: projectAdena, level: customerLevel}, falchion, boneShield, squiresShirt, squiresPants)
	capCarried(t, ctx, tg, farmAcc, &botclient.HumanFighter, map[int32]int32{adena: projectAdena, towerShieldScroll: 0})

	ws := runWorkshop(t, ctx, tg, gm, wsAcc, workshopSetup{
		travel: travel, board: board, at: nearKeeper, session: projectSession, sessionBrain: arm.session,
		level: workshopLevel, createItem: 5, adena: saleWorkshopAdena,
		recipes: []workshopRecipe{{gaitersRecipe, gaitersScroll}}, forget: []int32{towerShieldRecipe},
		trim: map[int32]int{towerShield: 0, towerShieldScroll: 0, hardGaiters: 0, gaitersTexture: 0, animalSkin: 0, animalBone: 0, gaitersScroll: 0},
	})
	if known, _ := dwarvenBook(ws); slices.Contains(known, towerShieldRecipe) {
		t.Fatalf("%s knows the Tower Shield recipe %d already (book %v): the sale needs a workshop that buys the scroll", ws.name, towerShieldRecipe, known)
	}

	f := runWatched(t, ctx, tg, farmAcc, botSetup{
		class:   &botclient.HumanFighter,
		persona: saleFarmerPersona,
		session: arm.session,
		brain: func(cfg *botclient.BrainConfig) {
			onBoard(travel, board)(cfg)
			cfg.Spots = spots
		},
	})
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(f.digest())
			t.Log(f.visits())
		}
	})
	gmTo(t, ctx, gm, f)
	gmGive(t, ctx, gm, f, towerShieldScroll, 1)
	gmTeleport(t, ctx, gm, nearKeeper)
	awaitStore(t, ctx, ws, storeModeCraft, 0, 5*time.Minute)

	// note logs the farmer's rule, spot and walk as they change, with its
	// position, and its town packets (warehouseTrace).
	var last string
	var sent, seen int
	note := func() string {
		sent, seen = warehouseTrace(t, f, sent, seen)
		st := f.bot.Status()
		now := fmt.Sprintf("rule %q spot %q walk %q", st.Rule, st.Spot, st.Walk)
		if now != last {
			last = now
			t.Logf("%s: %s at %v", f.name, now, st.Position)
		}
		return now
	}

	untilServedBy(t, ctx, ws.name+" buys "+f.name+"'s scroll and learns the Tower Shield", time.Now().Add(saleVisit), f.watch, tradeRefused(f.watch), func() string {
		start, ok := tradeSettled(f)
		switch known, _ := dwarvenBook(ws); {
		case len(sentOf(f.watch.Sent(), opcode.GameClientTradeRequest)) == 0:
			return "no trade request: " + note()
		case !ok:
			return fmt.Sprintf("trade not settled (workshop rule %q): %s", ws.bot.Status().Rule, note())
		case len(f.counts(adena, start)) < 2:
			return "no adena change since the trade: " + note()
		case !slices.Contains(known, towerShieldRecipe):
			return fmt.Sprintf("book %v, workshop carries %d scrolls, rule %q", known, ws.carries(towerShieldScroll), ws.bot.Status().Rule)
		}
		return ""
	})

	// The trade: the farmer's one request to the workshop, the workshop's
	// price row in adena, the farmer's scroll row, and the workshop's
	// confirm before the farmer's.
	for _, c := range []struct {
		who *farmer
		ops []byte
	}{
		{f, []byte{opcode.GameClientTradeRequest, opcode.GameClientAddTradeItem, opcode.GameClientTradeDone}},
		{ws, []byte{opcode.GameClientAnswerTradeRequest, opcode.GameClientAddTradeItem, opcode.GameClientTradeDone}},
	} {
		for _, op := range c.ops {
			if n := len(sentOf(c.who.watch.Sent(), op)); n != 1 {
				t.Errorf("%s sent %d packets 0x%02x, want 1", c.who.name, n, op)
			}
		}
	}
	if reqs := sentOf(f.watch.Sent(), opcode.GameClientTradeRequest); len(reqs) == 1 && reqs[0].Target != ws.id {
		t.Errorf("%s asked %d to trade, want %s %d", f.name, reqs[0].Target, ws.name, ws.id)
	}
	// The workshop wants the scroll on the board (DH1, #1054): the sale
	// goes at its want's price, its target's worth bounded by its adena
	// past the floor, at least the reference price here.
	price := int64(-1)
	if got := otherAdds(f); len(got) != 1 || got[0].TemplateID != adena || int64(got[0].Count) < int64(towerShieldScrollPrice) {
		t.Errorf("%s was offered %v, want one row of at least %d adena", f.name, got, towerShieldScrollPrice)
	} else {
		price = int64(got[0].Count)
	}
	if got := otherAdds(ws); len(got) != 1 || got[0].TemplateID != towerShieldScroll || got[0].Count != 1 {
		t.Errorf("%s was offered %v, want one Tower Shield scroll", ws.name, got)
	}
	wsAdd, fAdd := sentOf(ws.watch.Sent(), opcode.GameClientAddTradeItem), sentOf(f.watch.Sent(), opcode.GameClientAddTradeItem)
	if len(wsAdd) == 1 && len(fAdd) == 1 && !wsAdd[0].At.Before(fAdd[0].At) {
		t.Errorf("%s added its scroll at %v, before %s's price at %v", f.name, fAdd[0].At, ws.name, wsAdd[0].At)
	}
	wsOk, fOk := sentOf(ws.watch.Sent(), opcode.GameClientTradeDone), sentOf(f.watch.Sent(), opcode.GameClientTradeDone)
	if len(wsOk) == 1 && len(fOk) == 1 && !wsOk[0].At.Before(fOk[0].At) {
		t.Errorf("%s confirmed at %v, before %s at %v: the customer confirms last", f.name, fOk[0].At, ws.name, wsOk[0].At)
	}

	// The settlement: the farmer's adena rises by the price, the scroll is
	// in neither inventory (the workshop registered it).
	if start, ok := tradeSettled(f); ok {
		if run := f.counts(adena, start); len(run) < 2 || int64(run[1]-run[0]) != price {
			t.Errorf("%s's adena after the trade went %v, want a rise of the offered %d", f.name, run, price)
		}
	}
	// The server sends the book (network/recipe.go useRecipeItem, which
	// destroys the scroll) before the InventoryUpdate that removes it: the
	// update is queued and goes out on the next tick of
	// task.InventoryUpdateTick (333 ms). The wait is a few ticks plus
	// latency, and fails with the carried counts when the scroll stays.
	untilBy(t, ctx, "the scroll leaves both inventories", time.Now().Add(scrollGone), func() string {
		if f.carries(towerShieldScroll) == 0 && ws.carries(towerShieldScroll) == 0 {
			return ""
		}
		return fmt.Sprintf("scroll carried after the sale: %s %d, %s %d", f.name, f.carries(towerShieldScroll), ws.name, ws.carries(towerShieldScroll))
	})
	for _, b := range []*farmer{f, ws} {
		for _, p := range sentOf(b.watch.Sent(), botclient.OpRequestSellItem) {
			if slices.Contains(soldTemplates(p), towerShieldScroll) {
				t.Errorf("%s sold the scroll to a merchant: %v", b.name, soldTemplates(p))
			}
		}
	}
}

// tradeRefused fails a trade step of the customer the server answered
// with a refusal (network/trade.go): the partner denied or busy, already
// trading, in a store or out of reach, the customer not allowed to trade,
// or the settlement short of slots or weight. Any other refusal is
// silent.
func tradeRefused(w *Watch) RefusalCheck {
	return RefusalCheck{
		From: len(w.Sent()),
		Packet: func(s Sent) bool {
			return s.Op == opcode.GameClientTradeRequest || s.Op == opcode.GameClientAddTradeItem || s.Op == opcode.GameClientTradeDone
		},
		// S1DeniedTradeRequest 119, AlreadyTrading 142, TargetIncorrect 144,
		// TargetNotFound 145, S1IsBusyTryLater 153, PrivateStoreUnderWay
		// 340, NotAuthorizedToDoThat 794, CannotTradeDiscardDropInShopMode
		// 1065, SlotsFull 129, WeightLimitExceeded 422.
		Messages: []int32{119, 142, 144, msgTargetNotFound, 153, 340, msgNotAuthorized, 1065, msgSlotsFull, msgWeightLimitExceeded},
	}
}

// tradeSettled is the index of the TradeStart that opened f's first
// successful trade (SendTradeDone with success), and whether f read one:
// the trade's inventory updates follow the done (the server's
// inventory-update tick), and nothing else moves f's adena while the
// window is open.
func tradeSettled(f *farmer) (int, bool) {
	start := 0
	for i, e := range f.watch.Seen(0) {
		switch v := e.Event.(type) {
		case botclient.TradeStart:
			start = i
		case botclient.SendTradeDone:
			if v.Success {
				return start, true
			}
		}
	}
	return 0, false
}

// otherAdds are the rows f's trade partners added (TradeOtherAdd), in
// order.
func otherAdds(f *farmer) []botclient.TradeItem {
	var rows []botclient.TradeItem
	for _, e := range f.watch.Seen(0) {
		if a, ok := e.Event.(botclient.TradeOtherAdd); ok {
			rows = append(rows, a.Item)
		}
	}
	return rows
}

// soldTemplates is the item templates a RequestSellItem names: list id,
// row count, then per row object id, item id and count (soldObjects).
func soldTemplates(p Sent) []int32 {
	b := p.Payload
	if len(b) < 9 {
		return nil
	}
	n := int(int32(binary.LittleEndian.Uint32(b[5:9])))
	var ids []int32
	for i := range n {
		off := 9 + 12*i + 4
		if off+4 > len(b) {
			break
		}
		ids = append(ids, int32(binary.LittleEndian.Uint32(b[off:off+4])))
	}
	return ids
}
