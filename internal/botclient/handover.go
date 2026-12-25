package botclient

import (
	"slices"
	"time"
)

// The recipe scroll hand-over (docs/crafter-market.md section 7.4,
// "Hand-over", D57 Q8): a customer whose recipe project is complete and
// that knows no workshop listing every step of its chain, but a board
// workshop of its town that could register the scroll, posts a hand-over
// on the market board. A workshop of that town in its town spell claims
// it, which ends its store session at once (the storeRules check), and
// stands ready out of any store, the board keeping where it stands. The
// customer walks there until the crafter is in its sight (a store place
// may be two regions from where the customer posted, out of the server's
// view), then to the crafter itself, and sends one trade
// request and adds the scroll; the crafter confirms once that one row is
// in and is the claimed scroll, the customer confirms last. The crafter
// registers the scroll (rule "recipe") and its next session is a workshop
// one listing that recipe first; the customer then orders as 7.3. Expiry
// on the board (handoverPostTTL, handoverClaimTTL) ends either side's part
// and the project waits in the warehouse again.
//
// A crafting hand-over (#1020, partyloot.go) runs the same way with item
// rows in place of the scroll: a party member posts the crafting items it
// keeps aside for a workshop (postCraftHandover), naming that workshop
// alone, and adds every row; the workshop confirms once those rows are in
// (craftTakeStep) and has nothing to register.
//
// Pacing: one trade request per claim (the server's request expiry,
// tradeRequestTimeout, bounds the wait for its answer), one add (the
// scroll; a crafting hand-over's one a row), one confirm per side; the
// claim TTL bounds every retry. The walk to the crafter is paced as every
// goTo.

// handoverWait is how long a workshop that claimed a hand-over stays out
// of any store waiting for the customer's trade (HandoverWait,
// docs/crafter-market.md section 5): past it, its store sessions go on and
// a later request meets the server's store-mode refusal.
const handoverWait = 2 * time.Minute

// handoverScrollWait bounds the wait of a workshop whose hand-over trade ended for the scroll to
// show in its bag: the server moves the scroll in the trade and tells the owner on its next
// InventoryUpdate tick (InventoryUpdateTick, 333 ms, the server's task/inventoryupdates.go),
// after SendTradeDone, so the bag lacks it for that long plus the network's latency (#1570).
// Past it the scroll counts as not coming, and the workshop goes on as if it had come and gone.
const handoverScrollWait = 3 * time.Second

// handoverRun is a brain's part in recipe hand-overs, as the customer and
// as the crafter. It is owned by the brain goroutine; the board entries
// are StoreRegistry.mu's.
type handoverRun struct {
	// post is armed by a supply trip's arrival in town (townArrival): the
	// visit may post one hand-over.
	post bool
	// id is the board id of the customer's own hand-over, 0 for none; sent
	// is when its one trade request went out, failed set once that request
	// ended without a trade. handed is the recipe whose scroll changed
	// hands: the project stays open with its scroll gone (projectLost)
	// while the board keeps the hand-over.
	id     int
	sent   time.Time
	failed bool
	handed int32
	// sale is the scroll template of the customer's sale hand-over
	// (postScrollSale), 0 for a project's, and price its price; sells is
	// set when it is a customer sale's item instead (postItemSale, DH6).
	sale, price int32
	sells       bool
	// rows are the items of the customer's crafting hand-over
	// (postCraftHandover), nil for any other.
	rows []buyRow
	// claim is the board id of the hand-over the workshop claimed, 0 for
	// none, of customer's recipe whose scroll is template scroll. readyAt
	// is when it stood ready out of any store; traded is set once the
	// scroll came in, forced once the next session was made a workshop
	// one after its registration.
	claim            int
	customer, recipe int32
	scroll           int32
	readyAt          time.Time
	traded, forced   bool
	// tradedAt is when the trade ended, held how many scrolls of the template the bag held then
	// (the trade's, put in it by a later InventoryUpdate, not among them), seen set once it
	// held more (scrollGone).
	tradedAt time.Time
	held     int32
	seen     bool
	// pays is the claimed sale's price, the adena the workshop adds; 0
	// for a project's hand-over.
	pays int32
	// takes are the claimed crafting hand-over's rows, nil for a
	// recipe's.
	takes []buyRow
	// buys is set when the claim is a customer sale's (DH6): scroll holds
	// its item, pays its price.
	buys bool
}

// boardHandover is the board's hand-over id at now.
func (b *Brain) boardHandover(id int, now time.Time) (MarketHandover, bool) {
	for _, h := range b.readBoard(now).handovers {
		if h.id == id {
			return h, true
		}
	}
	return MarketHandover{}, false
}

// boardTown is the market board's town the bot stands in at now: within
// storeTownRadius of its point, or inside the town zone of the travel
// map's town nearest to it. A town zone reaches past that radius of its
// gatekeepers, and so do the server's restart points a Scroll of Escape
// lands on (Gludin's up to about 4600 from them, restartPointAreas.xml
// gludin_town): a trip's arrival there is in town (townArrival) and its
// scroll sale posts there (#1060).
func (b *Brain) boardTown(now time.Time) (int, bool) {
	r := b.cfg.Market
	if r == nil {
		return 0, false
	}
	at := b.world.Self.Position(now)
	if town, ok := r.Town(at); ok {
		return town, true
	}
	t := b.nearestTown(at)
	if t == nil {
		return 0, false
	}
	zones := b.cfg.Travel.zones.Towns
	if id := townAt(zones, *t); id == 0 || !inTown(zones, id, at) {
		return 0, false
	}
	return r.Town(*t)
}

// handoverTarget is the board workshops of town, by owner, that could
// register the open project's scroll and cover its chain over inventory
// inv and private warehouse stock by their Create Item and max MP and by
// listing every step but the scroll's recipe (workshopNeed): workshop
// listings of other bots in that town. The hand-over names them and only
// they may claim it (claimHandover), so the scroll goes to a crafter the
// customer can order the whole chain of. None, and the chain waits
// complete in the warehouse (7.4, "Completion" step 3, #831): the customer
// could not order it after the hand-over.
func (b *Brain) handoverTarget(town int, inv, stock map[int32]int64, now time.Time) []int32 {
	id, self := b.cfg.projects.open.Recipe, b.world.Self.ObjectID
	var crafters []int32
	for _, l := range b.readBoard(now).listings {
		if l.kind != storeManufacture || l.town != town || l.owner == self || slices.Contains(crafters, l.owner) {
			continue
		}
		if need, ok := b.workshopNeed(b.boardWorkshop(l), id, inv, stock, id); ok && covered(need.Lacks) {
			crafters = append(crafters, l.owner)
		}
	}
	return crafters
}

// ruleHandover is the customer's part of a hand-over, rule "handover"
// after the town errands and ahead of the supply trip and the return to a
// spot. It posts the visit's hand-over (postProjectHandover), then holds
// the turn, and so the return leg, while its post waits unclaimed and while
// it is claimed (the board's TTLs bound both). Once the crafter stands
// ready it walks to it and sends the claim's one trade request; the trade
// is rule 2's (handoverStep). After the scroll changed hands it holds while
// the project is open, so the workshop orders (rule "market") run in town.
//
// A customer's claim of a customer sale (ruleItemBuy, DH6) goes first; the
// visit's post may be a customer sale of an item the bot holds
// (postItemSale), which it runs as a scroll sale.
func (b *Brain) ruleHandover(now time.Time) (Action, bool) {
	if a, ok := b.ruleItemBuy(now); ok {
		return a, true
	}
	h := &b.hand
	if _, ok := b.boardTown(now); !ok {
		h.post = false
	}
	if h.id == 0 && !b.postCraftHandover(now) && !b.postProjectHandover(now) && !b.postScrollSale(now) && !b.postItemSale(now) {
		return Action{}, false
	}
	e, ok := b.boardHandover(h.id, now)
	if !ok && !h.failed && h.handed == 0 {
		// The board dropped it with no trade. A failed request is recorded
		// already, and a handed scroll's entry ends this way.
		step := stepPost
		if !h.sent.IsZero() {
			step = stepRequest
		}
		b.giveUp(h.customerErrand(), step, reasonTimeout, now)
	}
	if !ok || e.customer != b.world.Self.ObjectID || !b.handoverStands(e) {
		b.dropHandover("expired")
		return Action{}, false
	}
	switch e.state {
	case HandoverPosted, HandoverClaimed, HandoverDone:
		return Action{}, true
	}
	switch {
	case h.failed:
		return Action{}, false
	case b.world.Trade.Open():
		return Action{}, true
	case !h.sent.IsZero():
		if now.Sub(h.sent) < tradeRequestTimeout {
			return Action{}, true
		}
		b.handoverFailed(stepRequest, reasonUnanswered, now)
		return Action{}, false
	}
	o := b.world.Objects[e.crafter]
	if o == nil || o.Kind != KindPlayer {
		// Not in sight yet: it walks to where the crafter stands ready
		// (#921); the claim's TTL bounds the wait.
		if a, st := b.goTo(e.at, inviteArrive, walkPlace, now); st == walkWalking {
			return a, true
		}
		return Action{}, true
	}
	a, st := b.goTo(o.Position(now), inviteArrive, walkPlace, now)
	switch st {
	case walkWalking:
		return a, true
	case walkArrived:
		return tradeRequestAction(e.crafter), true
	}
	b.handoverFailed(stepWalk, reasonUnreachable, now)
	return Action{}, false
}

// customerErrand is what the customer's hand-over is recorded as when it
// gives up.
func (h *handoverRun) customerErrand() errandID {
	switch {
	case h.rows != nil:
		return errandCraftHandover
	case h.sells:
		return errandItemSale
	case h.sale != 0:
		return errandScrollSale
	}
	return errandHandover
}

// claimErrand is what the claimed hand-over is recorded as when it gives up.
func (h *handoverRun) claimErrand() errandID {
	switch {
	case h.takes != nil:
		return errandCraftHandover
	case h.buys:
		return errandItemSale
	case h.pays > 0:
		return errandScrollSale
	}
	return errandHandover
}

// handoverFailed ends the customer's one trade request without a trade,
// recording the give-up the first time.
func (b *Brain) handoverFailed(step errandStep, why giveUpReason, now time.Time) {
	if h := &b.hand; !h.failed {
		b.giveUp(h.customerErrand(), step, why, now)
		h.failed = true
	}
}

// handoverStands reports whether the customer's hand-over e still stands
// on its side: a crafting hand-over's rows are still carried and kept
// aside for its workshop (craftAsideStands), a sale's scroll or item is
// still carried, a project's recipe is still the open project's.
func (b *Brain) handoverStands(e MarketHandover) bool {
	switch h := &b.hand; {
	case h.rows != nil:
		return b.craftAsideStands(e)
	case h.sale != 0:
		return b.carried(h.sale) > 0
	}
	return b.projectsOn() && b.cfg.projects.open.Recipe == e.recipe
}

// postProjectHandover posts the open project's hand-over once per town
// visit (handoverRun.post) and reports whether it did: the bot in a town
// of the board, no clan crafter taking the project, the scroll carried,
// the stock covering the chain, no known workshop listing every step
// (projectOrderable) and a board workshop of the town that could register
// the scroll and lists every other step (handoverTarget), which the post
// names as its only claimants.
func (b *Brain) postProjectHandover(now time.Time) bool {
	h := &b.hand
	if !h.post || !b.projectsOn() || b.cfg.projects.open.Recipe == 0 || b.memberActive() {
		return false
	}
	scroll := b.projectScroll()
	if b.carried(scroll) <= 0 || !b.projectComplete() {
		return false
	}
	town, ok := b.boardTown(now)
	if !ok {
		return false
	}
	inv, stock := b.chainStock()
	if b.projectOrderable(inv, stock, now) {
		return false
	}
	crafters := b.handoverTarget(town, inv, stock, now)
	if len(crafters) == 0 {
		return false
	}
	recipe := b.cfg.projects.open.Recipe
	h.post, h.id, h.sent, h.failed, h.handed = false, b.cfg.Market.PostHandover(b.world.Self.ObjectID, recipe, town, crafters, 0, now), time.Time{}, false, 0
	h.sale, h.price = 0, 0
	b.cfg.log.Info("recipe hand-over posted", "recipe", recipe, "town", town, "crafters", len(crafters))
	return true
}

// dropHandover forgets the customer's hand-over for why.
func (b *Brain) dropHandover(why string) {
	h := &b.hand
	if h.id != 0 {
		b.cfg.log.Info("recipe hand-over over", "id", h.id, "why", why)
	}
	if h.sale != 0 {
		// The sale settled or failed: a found want claim on its scroll or
		// item ends (DH1, DH6).
		b.wantSaleOver(h.sale)
	}
	h.id, h.sent, h.failed, h.handed, h.sale, h.price, h.rows, h.sells = 0, time.Time{}, false, 0, 0, 0, nil, false
}

// handoverHanded reports whether the open project's scroll went to a
// workshop by a hand-over the board still keeps: projectLost holds off.
func (b *Brain) handoverHanded() bool {
	h := &b.hand
	return h.handed != 0 && b.cfg.projects != nil && h.handed == b.cfg.projects.open.Recipe
}

// claimLive reports whether the workshop holds a live claim at now,
// forgetting one the board dropped (expired, or its customer left).
func (b *Brain) claimLive(now time.Time) bool {
	c := &b.hand
	if c.claim == 0 {
		return false
	}
	if e, ok := b.boardHandover(c.claim, now); ok && e.crafter == b.world.Self.ObjectID {
		return true
	}
	b.cfg.log.Info("recipe hand-over claim over", "id", c.claim, "traded", c.traded)
	if !c.traded {
		b.giveUp(c.claimErrand(), stepClaim, reasonTimeout, now)
	}
	b.forgetClaim()
	return false
}

// forgetClaim forgets the bot's claim of a hand-over.
func (b *Brain) forgetClaim() {
	c := &b.hand
	c.claim, c.customer, c.recipe, c.scroll, c.readyAt, c.traded, c.forced, c.pays, c.takes, c.buys = 0, 0, 0, 0, time.Time{}, false, false, 0, nil, false
	c.tradedAt, c.held, c.seen = time.Time{}, 0, false
}

// claimed records the bot's claim of posted hand-over e: a customer sale's
// item is the template it takes, a recipe's its scroll.
func (b *Brain) claimed(e MarketHandover) {
	c := &b.hand
	c.claim, c.customer, c.recipe = e.id, e.customer, e.recipe
	c.scroll, c.buys = e.item, e.item != 0
	if !c.buys {
		c.scroll = b.cfg.Travel.recipes[e.recipe].ScrollID
	}
	c.readyAt, c.traded, c.forced, c.pays, c.takes = time.Time{}, false, false, e.price, e.rows
	c.tradedAt, c.held, c.seen = time.Time{}, 0, false
	b.cfg.log.Info("recipe hand-over claimed", "id", e.id, "recipe", e.recipe, "item", e.item, "customer", e.customer, "price", e.price, "rows", len(e.rows))
}

// handoverClaim reports whether the workshop holds a live claim at now,
// claiming first, when it holds none, the oldest post of its town that
// names it (its listing covers the customer's chain, handoverTarget) and
// it could register the scroll of (learnable), only in its town spell's
// sessions step, a shot recipe's sale first (handoverOrder). A sale post (a
// price) it claims when it buys the scroll (buysScroll) and the adena past
// its workshop tier's floor pays the price.
func (b *Brain) handoverClaim(now time.Time) bool {
	if b.claimLive(now) {
		return true
	}
	if !b.workshops() || !b.ws.town || b.ws.step != wsSessions || b.cfg.Travel.recipes == nil {
		return false
	}
	town, ok := b.boardTown(now)
	if !ok {
		return false
	}
	self := b.world.Self.ObjectID
	for _, e := range b.handoverOrder(b.readBoard(now).handovers) {
		if e.state != HandoverPosted || e.town != town || e.customer == self || !slices.Contains(e.crafters, self) || !b.takesHandover(e) {
			continue
		}
		if b.cfg.Market.ClaimHandover(e.id, self, town, now) {
			b.claimed(e)
			return true
		}
	}
	return false
}

// takesHandover reports whether the workshop would claim posted hand-over
// e: a crafting one's when it takes its rows (takesCraft), a project's when
// it can register the scroll now (learnable), a sale's when it buys the
// scroll (buysScroll) and the adena past its workshop tier's floor pays the
// price, a customer sale's when it wants the item at that price (buysItem,
// DH6).
func (b *Brain) takesHandover(e MarketHandover) bool {
	if e.item != 0 {
		return b.buysItem(e)
	}
	if len(e.rows) > 0 {
		return b.takesCraft(e.rows)
	}
	if e.price <= 0 {
		return b.learnable(e.recipe)
	}
	return b.buysScroll(b.cfg.Travel.recipes[e.recipe].ScrollID) && b.salePays(e.price)
}

// salePays reports whether the claimer's adena past its floor pays price,
// a workshop's tier's, a customer's gear tier's (DH6, as its demand pieces'
// pays): the claim's test, and again before the trade's add, so the floor
// holds whatever the claimer spent since its claim.
func (b *Brain) salePays(price int32) bool {
	t := tierWorkshop
	if !b.workshops() {
		t = tierGear
	}
	return int64(b.carried(adenaID))-b.floor(t) >= int64(price)
}

// ruleHandoverStore is the hand-over check of storeRules: a claim the
// workshop holds, or makes now, ends its store session at once
// (endSession) until it stood ready for handoverWait; rule "store" then
// quits and stands. A session started past the wait (handoverHolds let it)
// is left alone. It never takes the turn.
func (b *Brain) ruleHandoverStore(now time.Time) (Action, bool) {
	if b.store.step != storeStand && b.handoverClaim(now) && !b.hand.traded &&
		(b.hand.readyAt.IsZero() || now.Sub(b.hand.readyAt) < handoverWait) {
		b.endSession()
	}
	return Action{}, false
}

// handoverHolds reports whether the workshop's claim keeps it out of any
// store at now: while a store session still closes; standing out of one,
// marked ready on the board, for handoverWait or while the claimed
// customer's trade is open; once the scroll came in, until its
// registration ends (the book has the recipe, the scroll is gone or its
// learning was refused), which makes the next session a workshop one. A
// crafting hand-over's rows have no registration to wait for.
func (b *Brain) handoverHolds(now time.Time) bool {
	c := &b.hand
	if !b.handoverClaim(now) {
		return false
	}
	if c.traded {
		if c.forced || c.takes != nil {
			return false
		}
		if b.world.Recipes.Has(c.recipe) || b.scrollGone(now) || b.ws.refused[c.scroll] {
			c.forced = true
			b.ws.sessions.forceWorkshop()
			return false
		}
		if c.pays > 0 && !slices.ContainsFunc(b.recipeScrolls()[c.scroll], b.learnable) {
			// A bought scroll one craft level up: kept until the craft
			// reaches it (spareScroll), no registration to wait for.
			c.forced = true
			return false
		}
		return true
	}
	if b.store.active() || b.world.Self.StoreType != 0 {
		return true
	}
	if c.readyAt.IsZero() {
		if !b.cfg.Market.ReadyHandover(c.claim, b.world.Self.ObjectID, b.world.Self.Position(now), now) {
			return false
		}
		c.readyAt = now
	}
	if t := &b.world.Trade; t.Open() && t.PartnerID == c.customer {
		return true
	}
	return now.Sub(c.readyAt) < handoverWait
}

// scrollGone reports whether the scroll the workshop took is gone from its bag at now: used
// once it had been seen in it. The trade's end comes before the InventoryUpdate that puts the
// scroll in the bag (handoverScrollWait), so an empty bag counts only once the scroll was seen
// there or the bound passed. The bag held held scrolls of the template before the trade: seen is
// more than that, and the scroll is gone with the bag back to it; a bag that holds one of its own
// stays held until the book has the recipe, as when the scroll is not seen.
func (b *Brain) scrollGone(now time.Time) bool {
	c := &b.hand
	n := b.carried(c.scroll)
	c.seen = c.seen || n > c.held
	return c.seen && n <= c.held || n <= 0 && now.Sub(c.tradedAt) >= handoverScrollWait
}

// handoverPartner reports whether partner is the customer of the claim
// the workshop stands ready for: the board-keyed exemption of acceptTrade.
func (b *Brain) handoverPartner(partner int32, now time.Time) bool {
	c := &b.hand
	return partner != 0 && partner == c.customer && !c.traded && !c.readyAt.IsZero() && b.claimLive(now)
}

// handoverTrade reports which side of a hand-over the open trade is:
// crafter true for the workshop's trade with its claimed customer, false
// for the customer's with the crafter of its ready hand-over; ok false for
// any other trade.
func (b *Brain) handoverTrade(now time.Time) (crafter, ok bool) {
	t, h := &b.world.Trade, &b.hand
	if !t.Open() {
		return false, false
	}
	if h.claim != 0 && t.PartnerID == h.customer && !h.traded {
		return true, true
	}
	if h.id != 0 && h.handed == 0 && !h.sent.IsZero() {
		// The crafter's brain may handle its SendTradeDone first and mark
		// the board done before this one's arrives.
		if e, live := b.boardHandover(h.id, now); live && (e.state == HandoverReady || e.state == HandoverDone) && e.crafter == t.PartnerID {
			return false, true
		}
	}
	return false, false
}

// handoverStep is the bot's next move in a hand-over trade (7.4). The
// customer adds its one scroll, takes nothing, and confirms only after the
// crafter did; the crafter offers nothing, takes only one unit of the
// claimed scroll in one row, and confirms once that row is in. In a sale
// (#903) the crafter offers the price in one adena row, added first and
// only from adena past its floor (salePays), and
// the customer takes only that row, of at least its price. A crafting
// hand-over's sides are craftHandStep and craftTakeStep. Anything else, a
// timeout or a fight cancels the trade.
func (b *Brain) handoverStep(crafter bool, now time.Time) Action {
	t, p := &b.world.Trade, &b.persona.Trade
	if (p.Timeout > 0 && now.Sub(t.At) >= p.Timeout) || b.world.Self.InCombat {
		return tradeCancelAction()
	}
	if crafter && b.hand.takes != nil {
		return b.craftTakeStep(now)
	}
	if !crafter && b.hand.rows != nil {
		return b.craftHandStep(now)
	}
	if crafter {
		scroll, pays := b.hand.scroll, b.hand.pays
		if len(t.Other) > 1 || len(t.Other) == 1 && (t.Other[0].TemplateID != scroll || t.Other[0].Count != 1) {
			return tradeCancelAction()
		}
		switch {
		case pays <= 0 && len(t.Own) > 0, pays > 0 && len(t.Own) > 0 && !salePaid(t.Own, pays):
			return tradeCancelAction()
		case pays > 0 && t.added == 0:
			if !b.salePays(pays) {
				return tradeCancelAction()
			}
			for _, row := range t.Offerable {
				if row.TemplateID == adenaID && row.Count >= pays {
					return addTradeItemAction(TradeItem{ObjectID: row.ObjectID, TemplateID: adenaID, Count: pays})
				}
			}
			return tradeCancelAction()
		}
		if t.OwnOk || t.confirmed || len(t.Other) == 0 || pays > 0 && len(t.Own) == 0 || !b.inTradeRange(t.PartnerID, now) {
			return Action{}
		}
		return tradeConfirmAction()
	}
	scroll, price := b.projectScroll(), int32(0)
	if h := &b.hand; h.sale != 0 {
		scroll, price = h.sale, h.price
	}
	if len(t.Own) > 1 || price <= 0 && len(t.Other) > 0 || price > 0 && len(t.Other) > 0 && !salePaid(t.Other, price) {
		return tradeCancelAction()
	}
	if t.OwnOk || t.confirmed {
		return Action{}
	}
	if t.added == 0 {
		if t.OtherOk {
			return tradeCancelAction()
		}
		if price > 0 && len(t.Other) == 0 {
			return Action{} // a sale: the crafter's price row comes first
		}
		for _, row := range t.Offerable {
			if row.TemplateID == scroll && row.Count > 0 {
				return addTradeItemAction(TradeItem{ObjectID: row.ObjectID, TemplateID: scroll, Count: 1, SubCategory: row.SubCategory})
			}
		}
		return tradeCancelAction()
	}
	if len(t.Own) == 0 || !t.OtherOk || price > 0 && len(t.Other) == 0 || !b.inTradeRange(t.PartnerID, now) {
		return Action{}
	}
	return tradeConfirmAction()
}

// handoverEvent moves a hand-over on with ev, before the world applies
// it: a settled hand-over trade marks the hand-over done on the board (the
// customer's project keeps its scroll gone, handoverHanded; the crafter
// registers it next), and a refusal of the customer's trade request ends
// its hand-over's wait.
func (b *Brain) handoverEvent(ev Event, now time.Time) {
	h := &b.hand
	switch e := ev.(type) {
	case SendTradeDone:
		crafter, ok := b.handoverTrade(now)
		if !ok {
			if h.id != 0 && !h.sent.IsZero() && h.handed == 0 {
				if !e.Success {
					b.handoverFailed(stepRequest, reasonUnsettled, now)
				}
				h.failed = true
			}
			return
		}
		if !e.Success {
			if !crafter {
				b.handoverFailed(stepRequest, reasonUnsettled, now)
			}
			return
		}
		self := b.world.Self.ObjectID
		if crafter {
			h.traded, h.tradedAt, h.held, h.seen = true, now, b.carried(h.scroll), false
			b.cfg.Market.DoneHandover(h.claim, self, now)
			if h.buys {
				b.cfg.log.Info("demand: item bought", "id", h.claim, "item", h.scroll, "holder", h.customer, "price", h.pays)
				b.forgetClaim()
				return
			}
			b.cfg.log.Info("recipe hand-over scroll received", "id", h.claim, "recipe", h.recipe, "paid", h.pays, "rows", len(h.takes))
			return
		}
		if h.rows != nil {
			b.cfg.Market.DoneHandover(h.id, self, now)
			b.craftAsideDone(h.rows)
			b.cfg.log.Info("crafting hand-over handed", "id", h.id, "rows", len(h.rows))
			b.dropHandover("handed")
			return
		}
		if h.sells {
			b.cfg.Market.DoneHandover(h.id, self, now)
			b.cfg.log.Info("demand: item sold", "id", h.id, "item", h.sale, "customer", b.world.Trade.PartnerID, "price", h.price)
			b.dropHandover("sold")
			return
		}
		if h.sale != 0 {
			b.cfg.Market.DoneHandover(h.id, self, now)
			b.cfg.log.Info("recipe scroll sold", "id", h.id, "scroll", h.sale, "price", h.price)
			b.dropHandover("sold")
			return
		}
		h.handed = b.cfg.projects.open.Recipe
		b.cfg.Market.DoneHandover(h.id, self, now)
		b.cfg.log.Info("recipe hand-over scroll handed", "id", h.id, "recipe", h.handed)
	case SystemMessage:
		if h.id != 0 && !h.sent.IsZero() && !b.world.Trade.Open() && h.handed == 0 && tradeRequestRefusals[e.ID] {
			b.handoverFailed(stepRequest, reasonRefused, now)
		}
	}
}

// handoverSent records the customer's trade request to partner at now.
func (b *Brain) handoverSent(partner int32, now time.Time) {
	h := &b.hand
	if h.id == 0 || !h.sent.IsZero() {
		return
	}
	if e, ok := b.boardHandover(h.id, now); ok && e.crafter == partner {
		h.sent = now
	}
}
