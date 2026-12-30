package e2e

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

const (
	// countLack is the Coarse Bone Powder the gaiters' recipe takes
	// (recipes.xml, recipe 67: 1929-3), and so the units a workshop with
	// none of it wants and a customer sale to it hands over (#1595).
	countLack int32 = 3
	// countStack is what the GM gives the farmer: more than the want, so
	// the sale is cut to the want, not to the stack.
	countStack int32 = 5
	// countWantShown bounds the wait for the workshop's want of countLack
	// units on the board: its town spell reads the private warehouse, then
	// publishes its wants again, at most once a minute.
	countWantShown = 4 * time.Minute
	// countVisit bounds the farmer's way from where it was stripped to the
	// sale's settlement: the walk to a newbie spot, the supply trip there
	// (its first, so no trip gap), the walk to town, the post, the claim
	// and the trade.
	countVisit = 8 * time.Minute
)

// TestLiveMarketCountSaleNewBrain plays one customer sale of several units
// of a wanted material (#1697, #1595), both bots on the new brain: the
// present brain's claim takes one unit. A Dwarven Fighter workshop knows
// only the gaiters recipe and has none of the Coarse Bone Powder it takes
// three of, so once it has read its private warehouse the board shows its
// want of three. A level-15 Human Fighter farmer of the newbie spots next
// to Talking Island, given five, takes a supply trip to town, posts the
// sale at the want's price a unit, the workshop claims three, and one trade
// hands them over: the workshop adds three times the price in adena, the
// farmer adds three of its five in one row, the workshop confirms and the
// farmer confirms last. The farmer's adena rises and the workshop's falls
// by the price of three, and three of the powder move. No merchant and no
// store is sold any of it.
func TestLiveMarketCountSaleNewBrain(t *testing.T) {
	t.Parallel()
	arm := armWorkshopNewBrain
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &marketTI)
	alone(t, &newbieSpots)
	ctx := scenarioCtx(t, 11*time.Minute)
	travel, items := townData(t, tg)
	spots := spotRegistry(t, tg)
	board := marketBoard(travel)
	gm := enterGM(t, ctx, tg)
	wsAcc, _ := tg.Account("mkc", 1)
	farmAcc, _ := tg.Account("mkc"+arm.suffix, 2)
	strip(t, ctx, tg, gm, with(items, append(slices.Clone(consumables), gaitersTexture)...), farmAcc, &botclient.HumanFighter,
		stripEnd{at: nearKeeper, adena: projectAdena, level: customerLevel}, falchion, boneShield, squiresShirt, squiresPants)
	// Its skins and bones too: the workshop wants them as well, and a sale
	// of them would go ahead of the powder's (a found-only material's sale
	// is a visit's last, market saleOffers).
	capCarried(t, ctx, tg, farmAcc, &botclient.HumanFighter, map[int32]int32{adena: projectAdena, gaitersTexture: 0, animalSkin: 0, animalBone: 0})

	ws := runWorkshop(t, ctx, tg, gm, wsAcc, workshopSetup{
		travel: travel, board: board, at: nearKeeper, session: projectSession, sessionBrain: arm.session,
		level: workshopLevel, createItem: 1, adena: saleWorkshopAdena,
		recipes: []workshopRecipe{{gaitersRecipe, gaitersScroll}},
		trim:    map[int32]int{hardGaiters: 0, gaitersTexture: 0, animalSkin: 0, animalBone: 0, gaitersScroll: 0},
	})

	// The want before the seller: it is one unit until the workshop has
	// read its warehouse, which also lowers it by what an earlier run may
	// have stored there.
	var price int64
	untilBy(t, ctx, fmt.Sprintf("%s wants %d of item %d on the board, in its town", ws.name, countLack, gaitersTexture), time.Now().Add(countWantShown), func() string {
		v, _ := board.Snapshot(0, time.Now())
		listed := slices.ContainsFunc(v.Listings(), func(l botclient.MarketListing) bool { return l.Owner() == ws.id }) ||
			slices.ContainsFunc(v.Roster(), func(e botclient.RosterEntry) bool { return e.Owner() == ws.id })
		var wants []string
		for _, w := range v.Wants() {
			if w.Owner() != ws.id {
				continue
			}
			wants = append(wants, fmt.Sprintf("%d x%d at %d", w.Item(), w.Units(), w.Price()))
			if w.Item() == gaitersTexture && w.Units() == countLack && listed {
				price = w.Price()
				return ""
			}
		}
		return fmt.Sprintf("wants %s, in town %t, rule %q", strings.Join(wants, ", "), listed, ws.bot.Status().Rule)
	})
	t.Logf("%s wants %d of %d at %d a unit", ws.name, countLack, gaitersTexture, price)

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
	gmGive(t, ctx, gm, f, gaitersTexture, countStack)
	gmTeleport(t, ctx, gm, nearKeeper)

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

	// The first trade that hands the workshop any powder, whatever its
	// count: the assertions below judge that one trade, so a count held to
	// one fails them at once, not after several sales of one.
	var mine, theirs settledTrade
	untilServedBy(t, ctx, f.name+" hands "+ws.name+" its powder by trade", time.Now().Add(countVisit), f.watch, tradeRefused(f.watch), func() string {
		var ok bool
		mine, theirs, ok = itemTrade(f, ws, gaitersTexture)
		switch {
		case !ok:
			return fmt.Sprintf("no trade of the powder settled (workshop rule %q, %s carries %d of %d): %s", ws.bot.Status().Rule, f.name, f.carries(gaitersTexture), gaitersTexture, note())
		case len(f.counts(adena, mine.start)) < 2 || len(f.counts(gaitersTexture, mine.start)) < 2:
			return "no inventory change since the trade: " + note()
		case len(ws.counts(adena, theirs.start)) < 2 || len(ws.counts(gaitersTexture, theirs.start)) < 2:
			return fmt.Sprintf("no inventory change of %s since the trade", ws.name)
		}
		return ""
	})

	// The trade: the farmer's one request to the workshop, and one add and
	// one confirm from each side, between the end of the trade before it
	// and its own.
	for _, c := range []struct {
		who   *farmer
		trade settledTrade
		ops   []byte
	}{
		{f, mine, []byte{opcode.GameClientTradeRequest, opcode.GameClientAddTradeItem, opcode.GameClientTradeDone}},
		{ws, theirs, []byte{opcode.GameClientAnswerTradeRequest, opcode.GameClientAddTradeItem, opcode.GameClientTradeDone}},
	} {
		for _, op := range c.ops {
			if n := len(c.trade.sent(c.who, op)); n != 1 {
				t.Errorf("%s sent %d packets 0x%02x in the trade, want 1", c.who.name, n, op)
			}
		}
	}
	if reqs := mine.sent(f, opcode.GameClientTradeRequest); len(reqs) == 1 && reqs[0].Target != ws.id {
		t.Errorf("%s asked %d to trade, want %s %d", f.name, reqs[0].Target, ws.name, ws.id)
	}
	total := int64(countLack) * price
	if got := mine.rows; len(got) != 1 || got[0].TemplateID != adena || int64(got[0].Count) != total {
		t.Errorf("%s was offered %v, want one row of %d adena (%d units at %d)", f.name, got, total, countLack, price)
	}
	if got := theirs.rows; len(got) != 1 || got[0].TemplateID != gaitersTexture || got[0].Count != countLack {
		t.Errorf("%s was offered %v, want one row of %d of item %d", ws.name, got, countLack, gaitersTexture)
	}
	wsAdd, fAdd := theirs.sent(ws, opcode.GameClientAddTradeItem), mine.sent(f, opcode.GameClientAddTradeItem)
	if len(wsAdd) == 1 && len(fAdd) == 1 && !wsAdd[0].At.Before(fAdd[0].At) {
		t.Errorf("%s added its powder at %v, before %s's price at %v", f.name, fAdd[0].At, ws.name, wsAdd[0].At)
	}
	wsOk, fOk := theirs.sent(ws, opcode.GameClientTradeDone), mine.sent(f, opcode.GameClientTradeDone)
	if len(wsOk) == 1 && len(fOk) == 1 && !wsOk[0].At.Before(fOk[0].At) {
		t.Errorf("%s confirmed at %v, before %s at %v: the customer confirms last", f.name, fOk[0].At, ws.name, wsOk[0].At)
	}

	// The settlement, the first change of each count since the trade opened:
	// the farmer gains the price of the units and loses them, the workshop
	// pays it and gains them.
	for _, c := range []struct {
		who         *farmer
		from        int
		adena, item int64
	}{
		{f, mine.start, total, -int64(countLack)},
		{ws, theirs.start, -total, int64(countLack)},
	} {
		if run := c.who.counts(adena, c.from); int64(run[1]-run[0]) != c.adena {
			t.Errorf("%s's adena after the trade went %v, want a change of %+d", c.who.name, run, c.adena)
		}
		if run := c.who.counts(gaitersTexture, c.from); int64(run[1]-run[0]) != c.item {
			t.Errorf("%s's count of item %d after the trade went %v, want a change of %+d", c.who.name, gaitersTexture, run, c.item)
		}
	}
	if run := f.counts(gaitersTexture, mine.start); run[0] <= countLack {
		t.Errorf("%s held %d of item %d at the trade, want more than the %d wanted", f.name, run[0], gaitersTexture, countLack)
	}
	for _, b := range []*farmer{f, ws} {
		for _, p := range sentOf(b.watch.Sent(), botclient.OpRequestSellItem) {
			if slices.Contains(soldTemplates(p), gaitersTexture) {
				t.Errorf("%s sold the powder to a merchant: %v", b.name, soldTemplates(p))
			}
		}
	}
	if n := len(sentOf(f.watch.Sent(), botclient.OpRequestPrivateStoreSell)); n != 0 {
		t.Errorf("%s sold to a buy store %d times, want none", f.name, n)
	}
}

// settledTrade is one successful trade a bot read.
type settledTrade struct {
	// start is the index of its TradeStart among the bot's events.
	start int
	// after, opened and done are when the bot read the end of the trade
	// before it (zero for the first), its TradeStart and its end.
	after, opened, done time.Time
	// rows are what the partner added.
	rows []botclient.TradeItem
}

// sent are f's packets of op between the end of the trade before tr and
// tr's own.
func (tr settledTrade) sent(f *farmer, op byte) []Sent {
	return slices.DeleteFunc(sentOf(f.watch.Sent(), op), func(s Sent) bool {
		return !s.At.After(tr.after) || !s.At.Before(tr.done)
	})
}

// settledTrades are f's successful trades, in order.
func settledTrades(f *farmer) []settledTrade {
	var out []settledTrade
	var tr settledTrade
	for i, e := range f.watch.Seen(0) {
		switch v := e.Event.(type) {
		case botclient.TradeStart:
			tr.start, tr.opened, tr.rows = i, e.At, nil
		case botclient.TradeOtherAdd:
			tr.rows = append(tr.rows, v.Item)
		case botclient.SendTradeDone:
			tr.done = e.At
			if v.Success {
				out = append(out, tr)
			}
			tr = settledTrade{after: e.At}
		}
	}
	return out
}

// itemTrade is the first successful trade that handed buyer any of item,
// as the seller and the buyer each read it, and whether both have.
func itemTrade(seller, buyer *farmer, item int32) (sold, bought settledTrade, ok bool) {
	theirs := settledTrades(buyer)
	i := slices.IndexFunc(theirs, func(tr settledTrade) bool {
		return slices.ContainsFunc(tr.rows, func(r botclient.TradeItem) bool { return r.TemplateID == item })
	})
	if i < 0 {
		return sold, bought, false
	}
	mine := settledTrades(seller)
	j := slices.IndexFunc(mine, func(tr settledTrade) bool { return tr.done.After(theirs[i].opened) })
	if j < 0 {
		return sold, bought, false
	}
	return mine[j], theirs[i], true
}
