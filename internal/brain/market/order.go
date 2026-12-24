package market

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Workshop order pacing (docs/crafter-market.md sections 7.3 and 8).
const (
	// orderJitterMin and orderJitterMax bound what is added to CraftGap from one order
	// (RequestRecipeShopMakeItem) to the next. The server drops an order within
	// ManufactureDelay (300 ms by default, shared with self crafts) of the previous one
	// in silence (network/privatestore_dispatch.go); the craft gate keeps CraftGap on top.
	orderJitterMin = 200 * time.Millisecond
	orderJitterMax = 400 * time.Millisecond
	// orderSettle is the least time from an order's answer (0xda) to the next order. After
	// a roll (made or failed) the next step is also chosen only once the craft's
	// inventory update is in: the server sends it with its 333 ms inventory tick, which
	// may come after the 0xda; none within ReplyWait ends the visit.
	orderSettle = 400 * time.Millisecond
	// makeInfoGap spaces RequestRecipeShopMakeInfo (0xb5) while the bot waits beside a
	// workshop for its crafter's MP. 0xb5 has no reuse gate on the server; only the
	// connection rate (80 frames/s average) applies (network/floodprotector.go), far above
	// one per 10 s.
	makeInfoGap = 10 * time.Second
)

// orderOutcome is what the messages of an order in flight told before its 0xda
// (network/recipe.go sendCraftNotices, craft.MakeFor).
type orderOutcome uint8

const (
	// orderSilent: no outcome message came; the server refused the order with an
	// ActionFailed (a busy side) or none at all (a dead side, a recipe above the crafter's
	// Create Item).
	orderSilent orderOutcome = iota
	orderMade
	orderFailed
	orderMissing
	orderNoAdena
	orderNoMP
)

// label is the outcome's label of the market counters (botmetrics.Bot.MarketOrder).
func (o orderOutcome) label() string {
	switch o {
	case orderMade:
		return botmetrics.OrderMade
	case orderFailed:
		return botmetrics.OrderFailed
	case orderMissing:
		return botmetrics.OrderMissing
	case orderNoAdena:
		return botmetrics.OrderNoAdena
	case orderNoMP:
		return botmetrics.OrderNoMP
	}
	return botmetrics.OrderSilent
}

// startOrder starts a workshop visit at the nearest workshop in sight whose owner is not
// cooling down and that lists the chain's recipe, when the bot carries a step's materials
// and its fee (orderStep) and no shop visit runs, nor while the chain's withdrawal is to
// come (chainPending, #818): the visit then orders the withdrawn steps too. A workshop
// the market board lists out of sight in the town the bot stands in (townListings) counts
// too, at the listing's place, and is walked to (walkListed, docs/crafter-market.md 7.3);
// one only seen in sight (chain.seen) has no place to walk to. It reports whether it
// started one. The visit is Rule's: legs and clicks pass the frame pacer, at most
// visitClicks clicks; the click opens the window (0xd9) and orderAction orders from it. It
// looks once per orderCheckGap.
func (m *Market) startOrder(now time.Time) bool {
	c := &m.chain
	if c.recipe == 0 || m.d.Shop.Active() || now.Before(c.nextCheck) || m.chainPending(now) {
		return false
	}
	c.nextCheck = now.Add(orderCheckGap)
	from := m.d.World.Self.Position(now)
	var best Workshop
	var bestAt Point
	var bestDist int64
	for _, w := range m.knownWorkshops(now) {
		o := m.d.World.Object(w.Owner)
		if !worksForBot(o) || m.cooled.Held(w.Owner, now) || !w.Lists(c.recipe) {
			continue
		}
		if d := dist2(from, o.Position(now)); best.Owner == 0 || d < bestDist {
			best, bestDist = w, d
		}
	}
	for _, l := range m.townListings(now, botclient.StoreKindManufacture) {
		if m.cooled.Held(l.Owner(), now) {
			continue
		}
		if w, d := m.boardWorkshop(l), dist2(from, l.At()); w.Lists(c.recipe) && (best.Owner == 0 || d < bestDist) {
			best, bestAt, bestDist = w, l.At(), d
		}
	}
	if best.Owner == 0 {
		return false
	}
	if _, ok := m.orderStep(best); !ok {
		return false
	}
	m.begin(best.Owner, bestAt)
	m.v.workshop = true
	return true
}

// startWorkshopPeek starts a peek at the nearest workshop in sight that neither the board
// nor a click this ListingTTL lists and whose owner is not cooling down, only to read its
// window (readWorkshop), when the bot orders at workshops, carries adena past the reserve,
// no shop visit runs, MarketPolicy.PeekGap has passed since the last peek (a peek at a
// sell or buy store included) and a gear goal piece no store offers within its cap is a
// recipe's product (wantsCraft). It reports whether it started one and restarts the peek
// gap. The gear goal is computed last, only with a workshop to peek at (#493).
func (m *Market) startWorkshopPeek(now time.Time) bool {
	p := m.policy()
	if !m.ordersOn() || p.PeekGap <= 0 || p.ListingTTL <= 0 || m.d.Shop.Active() || now.Before(m.nextPeek) {
		return false
	}
	if int64(m.carried(adenaID)) <= m.reserve() {
		return false
	}
	known := m.knownWorkshops(now)
	from := m.d.World.Self.Position(now)
	var best int32
	var bestDist int64
	for id, o := range m.d.World.Objects {
		if !worksForBot(o) || m.cooled.Held(id, now) || slices.ContainsFunc(known, func(w Workshop) bool { return w.Owner == id }) {
			continue
		}
		if d := dist2(from, o.Position(now)); best == 0 || d < bestDist || d == bestDist && id < best {
			best, bestDist = id, d
		}
	}
	if best == 0 || !m.wantsCraft(now) {
		return false
	}
	m.begin(best, Point{})
	m.v.workshop = true
	m.nextPeek = now.Add(p.PeekGap)
	return true
}

// wantsCraft reports whether a gear goal piece no store offers within its cap is the
// product of a recipe of the datapack.
func (m *Market) wantsCraft(now time.Time) bool {
	goal, _ := m.d.Gear.Goal()
	for _, p := range goal {
		if m.storeOffers(p, now) {
			continue
		}
		for _, r := range m.travel().Recipes() {
			if r.Product.ItemID == p {
				return true
			}
		}
	}
	return false
}

// orderStep is the next craft to order at workshop w: the first step, bottom-up, of the
// chain planned from what the bot carries (chainNeed) whose materials it carries in full
// and whose fee its adena past the reserve pays; false for none, or for a workshop not
// capable of the chain.
func (m *Market) orderStep(w Workshop) (datapack.Recipe, bool) {
	c := &m.chain
	if c.recipe == 0 {
		return datapack.Recipe{}, false
	}
	inv, _ := m.chainStock()
	need, ok := m.chainNeed(w, c.recipe, inv, nil)
	if !ok {
		return datapack.Recipe{}, false
	}
	left := int64(m.carried(adenaID)) - m.reserve()
	for _, st := range need.Steps {
		r := m.travel().Recipes()[st.Recipe]
		if int64(w.Fees[r.ID]) > left || !m.carriesAll(r.Materials) {
			continue
		}
		return r, true
	}
	return datapack.Recipe{}, false
}

// carriesAll reports whether the bot carries every one of materials.
func (m *Market) carriesAll(materials []datapack.Ingredient) bool {
	for _, g := range materials {
		if m.carried(g.ItemID) < g.Count {
			return false
		}
	}
	return true
}

// orderAction is a workshop visit's next packet once its window is open
// (docs/crafter-market.md 7.3): one RequestRecipeShopMakeItem per craft, bottom-up
// (orderStep), the next only after the last one's answer (stepOrdering) and orderSettle,
// and CraftGap plus orderJitterMin to orderJitterMax after the last order (OrderSent); at
// most MarketPolicy.MaxOrders per visit. Under the step's MP cost the bot waits beside the
// workshop up to MarketPolicy.MPWait for its crafter's MP, asking once per makeInfoGap
// (RequestRecipeShopMakeInfo, answered by 0xda with the MP), then leaves. The visit ends
// with nothing to order, and its owner is left alone for Cooldown.
func (m *Market) orderAction(now time.Time) (Action, bool) {
	v, p := &m.v, m.policy()
	if v.orders >= p.MaxOrders {
		m.endOrders(now)
		return Action{}, false
	}
	if !v.invUntil.IsZero() {
		if !now.Before(v.invUntil) {
			m.giveUp(errand.StepRequest, errand.ReasonUnanswered)
			m.endOrders(now)
			return Action{}, false
		}
		return Action{}, true
	}
	if !v.picked {
		w, ok := m.workshopOf(v.obj, now)
		if ok {
			v.next, ok = m.orderStep(w)
		} else {
			m.giveUp(errand.StepList, errand.ReasonLost)
		}
		if !ok {
			m.endOrders(now)
			return Action{}, false
		}
		v.picked = true
	}
	if now.Before(v.nextOrder) {
		return Action{}, true
	}
	if v.mp < v.next.MPCost {
		if v.mpUntil.IsZero() {
			v.mpUntil = now.Add(p.MPWait)
		}
		if !now.Before(v.mpUntil) {
			m.giveUp(errand.StepList, errand.ReasonTimeout)
			m.endOrders(now)
			return Action{}, false
		}
		if !now.Before(v.nextInfo) {
			return storeAction(botclient.ActMakeInfo, botwire.EncodeRequestRecipeShopMakeInfo(v.obj, v.next.ID), v.obj), true
		}
		return Action{}, true
	}
	v.mpUntil = time.Time{}
	return storeAction(botclient.ActOrder, botwire.EncodeRequestRecipeShopMakeItem(v.obj, v.next.ID), v.obj), true
}

// endOrders ends the workshop visit, its owner left alone for Cooldown, and plans the
// chain at the next decision. A recipe project's visit with steps still in the warehouse
// (Hooks.ProjectMore) leaves its owner free and makes the next withdrawal due; a customer
// chain's (chain.more) makes its next withdrawal due (QueueChain).
func (m *Market) endOrders(now time.Time) {
	cool, c := m.policy().Cooldown, &m.chain
	if recipe, _ := m.project(); c.recipe != 0 && c.recipe == recipe && m.d.Hooks.ProjectMore != nil && m.d.Hooks.ProjectMore() {
		cool = 0
	} else if c.more && c.recipe != 0 {
		c.more, c.due = false, true
	}
	m.end(now, cool)
	c.nextPlan = now
}

// OrderSent spaces the orders of a workshop visit: the next goes CraftGap plus
// orderJitterMin to orderJitterMax after a (the hook "orderSent"). Off: nothing.
func (m *Market) OrderSent(a Action, now time.Time) {
	if !m.on() {
		return
	}
	if v := &m.v; a.Kind() == botclient.ActOrder && v.workshop && a.Object() == v.obj {
		v.nextOrder = now.Add(botclient.CraftGap + m.between(orderJitterMin, orderJitterMax))
	}
}

// Order moves a workshop visit on with the server's answer ev: the window after the click
// (also read into the seen workshops, any click's), the outcome messages of the order in
// flight and its 0xda, which carries the crafter's MP and ends the order (the arm "order" of
// RecipeShopSellList, RecipeShopItemInfo, SystemMessage, InventoryUpdate and ItemList). A
// silent refusal, a payment refused or a fight ends the visit; MissingS2S1 and a failed
// roll, which is counted, plan the chain again; the inventory moving picks the next step
// afresh, and after a roll the next step waits for it. Off: nothing.
func (m *Market) Order(ev botclient.Event, now time.Time) {
	if !m.on() {
		return
	}
	if e, ok := ev.(botclient.RecipeShopSellList); ok {
		m.readWorkshop(e, now)
	}
	v := &m.v
	if !v.active() || !v.workshop {
		return
	}
	switch e := ev.(type) {
	case botclient.RecipeShopSellList:
		if v.step == stepAsked && e.CrafterID == v.obj {
			v.listed, v.mp, v.step, v.waitUntil, v.picked = true, e.MP, stepIdle, time.Time{}, false
		}
	case botclient.RecipeShopItemInfo:
		if e.CrafterID != v.obj {
			return
		}
		v.mp = e.MP
		if v.step != stepOrdering {
			return
		}
		v.step, v.waitUntil, v.picked = stepIdle, time.Time{}, false
		if settle := now.Add(orderSettle); v.nextOrder.Before(settle) {
			v.nextOrder = settle
		}
		if (v.outcome == orderMade || v.outcome == orderFailed) && !v.invSeen {
			// The craft's inventory update is still to come: pick the next step on a fresh
			// inventory.
			v.invUntil = now.Add(ReplyWait)
		}
		if recipe, _ := m.project(); v.outcome == orderMade && recipe != 0 && v.next.ID == recipe {
			// The project's product came: it is complete (section 7.4).
			if m.d.Hooks.EndProject != nil {
				m.d.Hooks.EndProject("completed")
			}
			m.chain.nextPlan = now
		}
		m.d.Metrics.MarketOrder(v.outcome.label())
		switch v.outcome {
		case orderSilent, orderNoAdena:
			why := errand.ReasonUnanswered
			if v.outcome == orderNoAdena {
				why = errand.ReasonUnaffordable
			}
			m.giveUp(errand.StepRequest, why)
			m.endOrders(now)
		case orderFailed:
			m.chain.failed++
			m.chain.nextPlan = now
		case orderMissing:
			// The server holds less than the bot's view: plan again, but a second refusal of
			// the same step ends the visit.
			if v.missing == v.next.ID {
				m.giveUp(errand.StepRequest, errand.ReasonRefused)
				m.endOrders(now)
				return
			}
			v.missing = v.next.ID
			m.chain.nextPlan = now
		}
	case botclient.SystemMessage:
		if v.step != stepOrdering {
			return
		}
		switch e.ID {
		case botclient.MsgS1CreatedS2ForS3Adena, botclient.MsgS1CreatedS2S3SForS4Adena:
			v.outcome = orderMade
		case botclient.MsgS1FailedToCreateS2ForS3Adena:
			v.outcome = orderFailed
		case botclient.MsgMissingS2S1ToCreate:
			v.outcome = orderMissing
		case botclient.MsgNotEnoughAdena:
			v.outcome = orderNoAdena
		case botclient.MsgNotEnoughMP:
			v.outcome = orderNoMP
		case botclient.MsgCantOperateStoreDuringCombat:
			// No 0xda follows it.
			m.giveUp(errand.StepRequest, errand.ReasonRefused)
			m.endOrders(now)
		}
	case botclient.InventoryUpdate, botclient.ItemList:
		v.picked, v.invSeen, v.invUntil = false, true, time.Time{}
	}
}
