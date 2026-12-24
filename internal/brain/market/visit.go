package market

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// step is the answer a store visit waits for.
type step uint8

const (
	stepIdle step = iota
	// stepAsked waits for the list the second click opens.
	stepAsked
	// stepBuying waits for the deal's InventoryUpdate: a purchase from a sell store, or a
	// sale to a buy store.
	stepBuying
	// stepOrdering waits for the 0xda that ends a workshop order (Order).
	stepOrdering
)

// visit is the bot's errand at another player's sell store, or at a buy store it sells
// junk to (buyer, startSale), rule "market". Or the bot's orders at a workshop (workshop,
// startOrder, docs/crafter-market.md 7.3). The brain's goroutine owns it. obj is the
// owner's object id, 0 for no visit; v keeps the legs toward it (the visitor's WalkTo and
// CloseIn); at is where a board listing stands, zero for a store in sight.
//
// Two click counters, as the present brain has: v's own (the visitor's CloseIn spends one
// on a walk to a talk point that failed) and clicks (the selections and talks the market
// sent), which the rule bounds by visitClicks.
type visit struct {
	v    errand.Visit
	obj  int32
	at   Point
	step step
	// buyer is set for a visit to a buy store, workshop for one to a workshop.
	buyer, workshop bool
	// waitUntil is when the answer step waits for is given up on.
	waitUntil time.Time
	// list is the sell store window the server opened and the bot has not answered, sale
	// the buy store one.
	list *botclient.PrivateStoreListSell
	sale *botclient.PrivateStoreListBuy
	// clicks counts the visit's selections and window clicks.
	clicks int
	// A workshop visit's state (orderAction): listed once its window came; mp is its
	// crafter's MP the last 0xd9 or 0xda showed; orders counts the orders sent; next is
	// the step to order, picked while picked holds; outcome is what the order in flight's
	// messages told; missing is the last step refused with MissingS2S1; invSeen holds once
	// an inventory update came since the last order; nextOrder is the least time of the
	// next order, mpUntil the end of the MP wait (zero while none runs), nextInfo the least
	// time of the next 0xb5 and invUntil the end of the wait for a craft's inventory update
	// (zero while none runs).
	listed, picked, invSeen                bool
	mp                                     int32
	orders                                 int
	next                                   datapack.Recipe
	outcome                                orderOutcome
	missing                                int32
	nextOrder, mpUntil, nextInfo, invUntil time.Time
}

// await sets when the answer step waits for is given up on, and has the errand's visit
// show it in flight (Visit.InFlight) until then: a list, a deal or an order awaited is a
// step in flight for the party (townStep), as the present brain's market.waitUntil is.
func (v *visit) await(until time.Time) {
	v.waitUntil = until
	v.v.Await(until)
}

// errandStep is the give-up step of the visit where it stands.
func (v *visit) errandStep() errand.Step {
	switch {
	case v.step == stepAsked:
		return errand.StepList
	case v.step == stepBuying, v.step == stepOrdering:
		return errand.StepRequest
	case v.list != nil, v.sale != nil, v.listed:
		return errand.StepList
	}
	return errand.StepTalk
}

// active reports whether a visit runs.
func (v *visit) active() bool { return v.obj != 0 }

// begin starts a visit at owner obj, standing at at when it is a board listing out of
// sight (the zero point for a store in sight).
func (m *Market) begin(obj int32, at Point) {
	m.v.v, m.v.obj, m.v.at = errand.NewVisitOf(obj, at, obj), obj, at
}

// Active reports whether a visit runs (inspect's market hook, the valuables' hold). Off:
// false.
func (m *Market) Active() bool { return m != nil && m.v.active() }

// Visiting is the object id of the owner the visit is at, 0 for no visit (the party's
// read of the visit). Off: 0.
func (m *Market) Visiting() int32 {
	if m == nil {
		return 0
	}
	return m.v.obj
}

// End ends the visit and leaves its owner alone for cooldown; owners whose cool-down is
// over are forgotten. Off: nothing.
func (m *Market) End(now time.Time, cooldown time.Duration) {
	if m == nil || m.cooled == nil {
		return
	}
	m.end(now, cooldown)
}

func (m *Market) end(now time.Time, cooldown time.Duration) {
	m.cooled.Prune(now)
	m.cooled.Set(m.v.obj, now.Add(cooldown))
	m.v = visit{}
}

// Sent records a packet of the visit that went out at now (the present marketVisit.sent;
// the hook "marketSent"). Off: nothing.
func (m *Market) Sent(a Action, now time.Time) {
	if !m.on() || !m.v.active() || a.Object() != m.v.obj {
		return
	}
	v := &m.v
	switch a.Kind() {
	case botclient.ActSelect:
		v.clicks++
	case botclient.ActTalk:
		v.clicks++
		v.step = stepAsked
		v.await(now.Add(ReplyWait))
	case botclient.ActStoreBuy, botclient.ActStoreSell:
		v.step, v.list, v.sale = stepBuying, nil, nil
		v.await(now.Add(ReplyWait))
	case botclient.ActOrder:
		v.orders++
		v.step, v.outcome, v.invSeen = stepOrdering, orderSilent, false
		v.await(now.Add(ReplyWait))
	case botclient.ActMakeInfo:
		v.nextInfo = now.Add(makeInfoGap)
	}
}

// Rule is rule "market", a rule 9 errand: with supplies to refill or a gear goal, the bot
// walks to within Arrive of a sell store in sight, selects its owner, clicks it again to
// open the store's list and buys the wanted rows it lists at or under their price cap
// (marketCap), within the budget (marketRows). Legs and clicks pass the frame pacer, a
// visit spending at most visitClicks clicks; RequestPrivateStoreBuy has no flood protector
// on the server and goes out once per list the server opened; an owner is visited once
// per MarketPolicy.Cooldown. With nothing to buy it may peek instead (startPeek): the list
// it reads fills the listing cache (Listing), and the visit buys what that makes a goal.
//
// A store the market board lists in the town the bot stands in is walked to while out of
// sight (walkListed), the listing replacing a peek (docs/crafter-market.md 7.1 to 7.3): a
// sell store to buy at, a buy store to sell junk to, a workshop to order a chain step at.
// Its legs pass the frame pacer, and the visit goes on as at a store in sight once its
// owner comes into sight: a sale only from the 0xb8 its click opens, an order only after
// the 0xd9.
//
// Ahead of buying, a bot carrying junk visits a buy store that wants it over the
// merchant's buy-back (startSale): the visit reads the store's PrivateStoreListBuy instead
// and answers it with one RequestPrivateStoreSell (saleRows).
//
// With nothing to buy, a bot whose chain (planChain) has a step it carries the materials
// and fee of visits the nearest workshop that lists the chain's recipe, in sight or walked
// to where the market board lists it in the bot's town (startOrder), and orders from the
// window its click opens (orderAction); else it may peek at a workshop (startWorkshopPeek).
// A workshop's reply times out after ReplyWait too.
//
// Pacing: legs and clicks go through the kernel's frame pacer; one click or selection per
// decision, at most visitClicks a visit; one RequestPrivateStoreBuy or Sell per window
// the server opened; the visit's owner cooldown is MarketPolicy.Cooldown; the peek gap
// MarketPolicy.PeekGap; the orders' own (orderAction). Off: no match.
func (m *Market) Rule(now time.Time) (Action, bool) {
	if !m.on() || m.d.Visitor == nil {
		return Action{}, false
	}
	v := &m.v
	if m.d.World.Self.InCombat || (!v.active() && !m.startSale(now) && !m.startMarket(now) && !m.startOrder(now) && !m.startPeek(now) && !m.startWorkshopPeek(now)) {
		return Action{}, false
	}
	cooldown := m.policy().Cooldown
	w := m.d.World
	if v.at != (Point{}) && w.Object(v.obj) == nil {
		// A board listing out of sight: walked to (walkListed).
		if a, ok := m.walkListed(now); ok {
			return a, true
		}
		m.giveUp(errand.StepWalk, v.v.Why())
		m.end(now, cooldown)
		return Action{}, false
	}
	if o := w.Object(v.obj); v.workshop && !worksForBot(o) || v.buyer && !buysFromBot(o) || !v.buyer && !v.workshop && !sellsToBot(o) {
		// Out of sight, closed, sold out, dead or flagged meanwhile. A store that closes
		// while a trade is in flight sold out to it.
		if v.step != stepBuying {
			m.giveUp(v.errandStep(), errand.ReasonLost)
		}
		m.end(now, cooldown)
		return Action{}, false
	}
	if v.step != stepIdle {
		if now.Before(v.waitUntil) {
			return Action{}, true
		}
		// The list never came (the store refused in silence), or the purchase is over,
		// answered or not: the visit is. An answered one cleared waitUntil (Event).
		if !v.waitUntil.IsZero() {
			m.giveUp(v.errandStep(), errand.ReasonUnanswered)
		}
		m.end(now, cooldown)
		return Action{}, false
	}
	if l := v.list; l != nil {
		if rows := m.marketRows(*l); len(rows) > 0 {
			return storeAction(botclient.ActStoreBuy, botwire.EncodeRequestPrivateStoreBuy(l.OwnerID, rows), v.obj), true
		}
		m.end(now, cooldown)
		return Action{}, false
	}
	if l := v.sale; l != nil {
		if rows := m.saleRows(*l); len(rows) > 0 {
			return storeAction(botclient.ActStoreSell, botwire.EncodeRequestPrivateStoreSell(l.OwnerID, rows), v.obj), true
		}
		m.end(now, cooldown)
		return Action{}, false
	}
	if v.workshop && v.listed {
		return m.orderAction(now)
	}
	if a, ok := m.d.Visitor.CloseIn(&v.v, Arrive, now); ok {
		return a, true
	}
	if v.clicks >= visitClicks {
		m.giveUp(errand.StepTalk, errand.ReasonClicks)
		m.end(now, cooldown)
		return Action{}, false
	}
	s := &w.Self
	if s.Sitting {
		if m.d.Stand == nil {
			return Action{}, false
		}
		return m.d.Stand(now), true
	}
	from := s.Position(now)
	if w.Target != v.obj {
		return clickAction(botclient.ActSelect, v.obj, from), true
	}
	return clickAction(botclient.ActTalk, v.obj, from), true
}

// storeAction is a purchase or a sale request to store owner obj.
func storeAction(kind botclient.ActionKind, payload []byte, obj int32) Action {
	var a Action
	a.SetKind(kind)
	a.SetPayload(payload)
	a.SetObject(obj)
	return a
}

// clickAction is a click of kind (a selection or a talk) on object id from from: a copy
// of the approach's.
func clickAction(kind botclient.ActionKind, id int32, from Point) Action {
	return storeAction(kind, botwire.EncodeAction(id, from), id)
}

// startMarket starts a visit at the nearest sell store whose owner is not cooling down,
// when the bot wants something (marketWants) and carries adena past the reserve, no shop
// visit runs and the brain has a travel map: the merchants' prices cap the stores'. The
// stores are those in sight, a store the market board lists only when its listing has a
// row a want would buy (listedWants), and the board's sell stores out of sight in the town
// the bot stands in with such a row (townListings), walked to (walkListed). It reports
// whether it started one. The wants, a gear plan among them, are computed last, only with
// a store to visit: usually none is in sight (#493).
func (m *Market) startMarket(now time.Time) bool {
	if m.policy().MaxOverReference <= 0 || m.travel() == nil || m.d.Shop.Active() {
		return false
	}
	board := m.readBoard(now)
	if m.d.Hooks.PublishDemand != nil {
		m.d.Hooks.PublishDemand(now)
	}
	m.planWorkshopWants(now)
	if int64(m.carried(adenaID)) <= m.reserve() {
		return false
	}
	from := m.d.World.Self.Position(now)
	var wants []needs.Want
	planned := false
	wanted := func(rows []botclient.MarketSellRow) bool {
		if !planned {
			wants, planned = m.marketWants(), true
		}
		return m.listedWants(rows, wants)
	}
	var best int32
	var bestAt Point
	bestDist := int64(math.MaxInt64)
	for id, o := range m.d.World.Objects {
		if !sellsToBot(o) || m.cooled.Held(id, now) {
			continue
		}
		d := dist2(from, o.Position(now))
		if d >= bestDist {
			continue
		}
		if l, ok := board.Listing(id, botclient.StoreKindSell); ok && !wanted(l.Sell()) {
			continue
		}
		best, bestDist = id, d
	}
	for _, l := range m.townListings(now, botclient.StoreKindSell) {
		if d := dist2(from, l.At()); d < bestDist && len(l.Sell()) > 0 && !m.cooled.Held(l.Owner(), now) && wanted(l.Sell()) {
			best, bestAt, bestDist = l.Owner(), l.At(), d
		}
	}
	if best == 0 {
		return false
	}
	if !planned {
		wants = m.marketWants()
	}
	if len(wants) == 0 {
		return false
	}
	m.begin(best, bestAt)
	return true
}

// Event moves the visit on with the server's answer ev: the store's list after the second
// click, and the deal's items (the present marketEvent; the arm "market" of
// PrivateStoreListSell, PrivateStoreListBuy, InventoryUpdate and ItemList). Off: nothing.
func (m *Market) Event(ev botclient.Event) {
	if !m.on() || !m.v.active() {
		return
	}
	v := &m.v
	switch e := ev.(type) {
	case botclient.PrivateStoreListSell:
		if v.step == stepAsked && !v.buyer && e.OwnerID == v.obj {
			v.list, v.step = &e, stepIdle
			v.await(time.Time{})
		}
	case botclient.PrivateStoreListBuy:
		if v.step == stepAsked && v.buyer && e.OwnerID == v.obj {
			v.sale, v.step = &e, stepIdle
			v.await(time.Time{})
		}
	case botclient.InventoryUpdate, botclient.ItemList:
		if v.step == stepBuying {
			// The purchase came: the visit ends at the next decision.
			v.await(time.Time{})
		}
	}
}
