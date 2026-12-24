package botclient

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Store buying timing and reach (docs/items.md section 8).
const (
	// marketArrive is the distance within which the bot needs no walk before it
	// clicks a seller (with an open straight line to it: closeIn): inside the
	// server's interact approach offset (100, plus both collision radii), so
	// the server walks it nowhere. From farther, or with the line closed,
	// closeIn walks it first to a stand point within visitTalkRange (150), and
	// the click goes out from there, up to that range; the server then walks
	// the bot the rest of the way to the offset, and the purchase needs it
	// within the trade interaction distance (150 in 3D)
	// (network/targeting.go interactApproachOffset, network/trade.go
	// tradeInteractionDistance).
	marketArrive = 100
	// marketReplyTimeout is how long the click that opens a store waits for
	// its PrivateStoreListSell, and a purchase for the InventoryUpdate it
	// brings. The server refuses a purchase in silence but for adena,
	// weight and slots (network/privatestore.go buyFromStore), and its
	// InventoryUpdate comes with the next 333 ms inventory tick.
	marketReplyTimeout = 5 * time.Second
)

// MarketPolicy is how the bot buys from other players' private sell
// stores (rule 9 errand "market", docs/items.md section 8). Every value is
// a configurable default (D6); Cooldown and the one request per store
// window are the errand's pacing.
type MarketPolicy struct {
	// MaxOverReference is the most the bot pays for an item, in percent of
	// its reference price; a spawned merchant's base price for it caps it
	// too. 0 buys nothing from stores.
	MaxOverReference int
	// Cooldown is how long after a visit to a store the bot leaves its
	// owner alone, whatever the visit bought.
	Cooldown time.Duration
	// PeekGap is the least time between two peeks, visits only to read a
	// store's list for gear (startPeek); 0 peeks never.
	PeekGap time.Duration
	// ListingTTL is how long a list read stays in the listing cache, and
	// how long a template's price is held once its last listing is gone
	// (marketBook); 0 caches none.
	ListingTTL time.Duration
	// MaxOrders is the most crafts one workshop visit orders
	// (docs/crafter-market.md 7.3); 0 orders at no workshop.
	MaxOrders int
	// MPWait is how long the bot waits beside a workshop for its crafter's
	// MP to pay a step's cost before it leaves.
	MPWait time.Duration
}

// defaultMarketPolicy pays up to 1.5 times the reference price, visits a
// store at most every 10 minutes, peeks at most every 2 minutes and keeps
// a list read 30 minutes (docs/items.md section 8, docs/crafter-market.md
// section 7.1), orders at most 40 crafts a workshop visit and waits at most
// 3 minutes for a crafter's MP (section 7.3).
func defaultMarketPolicy() MarketPolicy {
	return MarketPolicy{
		MaxOverReference: 150, Cooldown: 10 * time.Minute, PeekGap: 2 * time.Minute, ListingTTL: 30 * time.Minute,
		MaxOrders: 40, MPWait: 3 * time.Minute,
	}
}

// marketStep is the answer a store visit waits for.
type marketStep uint8

const (
	marketIdle marketStep = iota
	// marketAsked waits for the list the second click opens.
	marketAsked
	// marketBuying waits for the deal's InventoryUpdate: a purchase from
	// a sell store, or a sale to a buy store.
	marketBuying
	// marketOrdering waits for the 0xda that ends a workshop order
	// (orderEvent).
	marketOrdering
)

// marketVisit is the bot's errand at another player's sell store, or at a
// buy store it sells junk to (buyer, startSale), rule 9 errand "market".
// Or the bot's orders at a workshop (workshop, startOrder,
// docs/crafter-market.md 7.3). It is owned by the brain goroutine. v.obj
// is the owner's object id, 0 for no visit; v keeps the legs toward it
// (closeIn).
type marketVisit struct {
	v    npcVisit
	step marketStep
	// buyer is set for a visit to a buy store, workshop for one to a
	// workshop.
	buyer, workshop bool
	// waitUntil is when the answer step waits for is given up on.
	waitUntil time.Time
	// list is the sell store window the server opened and the bot has not
	// answered, sale the buy store one.
	list *PrivateStoreListSell
	sale *PrivateStoreListBuy
	// clicks counts the visit's selections and window clicks.
	clicks int
	// cooled are the owners visited, by object id, until when they are
	// left alone (MarketPolicy.Cooldown).
	cooled holds[int32]
	// A workshop visit's state (orderAction): listed once its window
	// came; mp is its crafter's MP the last 0xd9 or 0xda showed; orders
	// counts the orders sent; next is the step to order, picked while
	// picked holds; outcome is what the order in flight's messages told;
	// missing is the last step refused with MissingS2S1; invSeen holds
	// once an inventory update came since the last order; nextOrder is the
	// least time of the next order, mpUntil the end of the MP wait (zero
	// while none runs), nextInfo the least time of the next 0xb5 and
	// invUntil the end of the wait for a craft's inventory update (zero
	// while none runs).
	listed, picked, invSeen                bool
	mp                                     int32
	orders                                 int
	next                                   datapack.Recipe
	outcome                                orderOutcome
	missing                                int32
	nextOrder, mpUntil, nextInfo, invUntil time.Time
}

// errandStep is the give-up step of the visit where it stands.
func (m *marketVisit) errandStep() errandStep {
	switch {
	case m.step == marketAsked:
		return stepList
	case m.step == marketBuying, m.step == marketOrdering:
		return stepRequest
	case m.list != nil, m.sale != nil, m.listed:
		return stepList
	}
	return stepTalk
}

// active reports whether a visit runs.
func (m *marketVisit) active() bool { return m.v.obj != 0 }

// end ends the visit and leaves its owner alone for cooldown; owners whose
// cool-down is over are forgotten.
func (m *marketVisit) end(now time.Time, cooldown time.Duration) {
	m.cooled.prune(now)
	m.cooled.set(m.v.obj, now.Add(cooldown))
	*m = marketVisit{cooled: m.cooled}
}

// sent records a packet of the visit that went out at now.
func (m *marketVisit) sent(a Action, now time.Time) {
	if !m.active() || a.object != m.v.obj {
		return
	}
	switch a.kind {
	case ActSelect:
		m.clicks++
	case ActTalk:
		m.clicks++
		m.step, m.waitUntil = marketAsked, now.Add(marketReplyTimeout)
	case ActStoreBuy, ActStoreSell:
		m.step, m.list, m.sale, m.waitUntil = marketBuying, nil, nil, now.Add(marketReplyTimeout)
	case ActOrder:
		m.orders++
		m.step, m.outcome, m.waitUntil, m.invSeen = marketOrdering, orderSilent, now.Add(marketReplyTimeout), false
	case ActMakeInfo:
		m.nextInfo = now.Add(makeInfoGap)
	}
}

// sellsToBot reports whether player o runs a sell store the bot may click:
// store type sell (a package store sells only its whole list; a buy or a
// manufacture store opens another window), alive, and neither flagged nor
// attackable without force, whom the server attacks on the second click
// instead of opening its store (network/player_follow.go actOnPlayer).
func sellsToBot(o *Object) bool {
	return o != nil && o.Kind == KindPlayer && o.StoreType == storeTypeSell && !o.Dead && !Flagged(o) && !o.Attackable
}

// ruleMarket is a rule 9 errand: with supplies to refill or a gear goal,
// the bot walks to within marketArrive of a sell store in sight, selects
// its owner, clicks it again to open the store's list and buys the wanted
// rows it lists at or under their price cap (marketCap), within the budget
// (marketRows). Legs and clicks pass the frame pacer, a visit spending at
// most visitClicks clicks; RequestPrivateStoreBuy has no flood protector
// on the server and goes out once per list the server opened; an owner is
// visited once per MarketPolicy.Cooldown. With nothing to buy it may peek
// instead (startPeek): the list it reads fills the listing cache
// (readListing), and the visit buys what that makes a goal.
//
// A store the market board lists in the town the bot stands in is walked
// to while out of sight (walkListed), the listing replacing a peek
// (docs/crafter-market.md 7.1 to 7.3): a sell store to buy at, a buy store
// to sell junk to, a workshop to order a chain step at. Its legs pass the
// frame pacer, and the visit goes on as at a store in sight once its owner
// comes into sight: a sale only from the 0xb8 its click opens, an order
// only after the 0xd9.
//
// Ahead of buying, a bot carrying junk visits a buy store that wants it
// over the merchant's buy-back (startSale): the visit reads the store's
// PrivateStoreListBuy instead and answers it with one
// RequestPrivateStoreSell (saleRows).
//
// With nothing to buy, a bot whose chain (planChain) has a step it carries
// the materials and fee of visits the nearest workshop that lists the
// chain's recipe, in sight or walked to where the market board lists it in
// the bot's town (startOrder), and orders from the window its click opens
// (orderAction); else it may peek at a workshop (startWorkshopPeek). A
// workshop's reply times out after marketReplyTimeout too.
func (b *Brain) ruleMarket(now time.Time) (Action, bool) {
	m := &b.market
	if b.world.Self.InCombat || (!m.active() && !b.startSale(now) && !b.startMarket(now) && !b.startOrder(now) && !b.startPeek(now) && !b.startWorkshopPeek(now)) {
		return Action{}, false
	}
	cooldown := b.persona.Market.Cooldown
	if m.v.at != (Point{}) && b.world.Object(m.v.obj) == nil {
		// A board listing out of sight: walked to (walkListed).
		if a, ok := b.walkListed(now); ok {
			return a, true
		}
		b.giveUp(errandMarket, stepWalk, m.v.why, now)
		m.end(now, cooldown)
		return Action{}, false
	}
	if o := b.world.Object(m.v.obj); m.workshop && !worksForBot(o) || m.buyer && !buysFromBot(o) || !m.buyer && !m.workshop && !sellsToBot(o) {
		// Out of sight, closed, sold out, dead or flagged meanwhile. A
		// store that closes while a trade is in flight sold out to it.
		if m.step != marketBuying {
			b.giveUp(errandMarket, m.errandStep(), reasonLost, now)
		}
		m.end(now, cooldown)
		return Action{}, false
	}
	if m.step != marketIdle {
		if now.Before(m.waitUntil) {
			return Action{}, true
		}
		// The list never came (the store refused in silence), or the
		// purchase is over, answered or not: the visit is. An answered one
		// cleared waitUntil (marketEvent).
		if !m.waitUntil.IsZero() {
			b.giveUp(errandMarket, m.errandStep(), reasonUnanswered, now)
		}
		m.end(now, cooldown)
		return Action{}, false
	}
	if l := m.list; l != nil {
		if rows := b.marketRows(*l); len(rows) > 0 {
			return Action{kind: ActStoreBuy, payload: botwire.EncodeRequestPrivateStoreBuy(l.OwnerID, rows), object: m.v.obj}, true
		}
		m.end(now, cooldown)
		return Action{}, false
	}
	if l := m.sale; l != nil {
		if rows := b.saleRows(*l); len(rows) > 0 {
			return Action{kind: ActStoreSell, payload: botwire.EncodeRequestPrivateStoreSell(l.OwnerID, rows), object: m.v.obj}, true
		}
		m.end(now, cooldown)
		return Action{}, false
	}
	if m.workshop && m.listed {
		return b.orderAction(now)
	}
	if a, ok := b.closeIn(&m.v, marketArrive, now); ok {
		return a, true
	}
	if m.clicks >= visitClicks {
		b.giveUp(errandMarket, stepTalk, reasonClicks, now)
		m.end(now, cooldown)
		return Action{}, false
	}
	s := &b.world.Self
	if s.Sitting {
		return b.toggle(now), true
	}
	from := s.Position(now)
	if b.world.Target != m.v.obj {
		return selectAction(m.v.obj, from), true
	}
	return talkAction(m.v.obj, from), true
}

// startMarket starts a visit at the nearest sell store whose owner is not
// cooling down, when the bot wants something (marketWants) and carries
// adena past the reserve, no shop visit runs and the brain has a travel
// map: the merchants' prices cap the stores'. The stores are those in
// sight, a store the market board lists only when its listing has a row a
// want would buy (listedWants), and the board's sell stores out of sight
// in the town the bot stands in with such a row (townListings), walked to
// (walkListed). It reports whether it started one. The wants, a gear plan
// among them, are computed last, only with a store to visit: usually none
// is in sight (#493).
func (b *Brain) startMarket(now time.Time) bool {
	m := &b.market
	if b.persona.Market.MaxOverReference <= 0 || b.cfg.Travel == nil || b.shop.v.active() {
		return false
	}
	board := b.readBoard(now)
	b.publishDemand(now)
	b.planWorkshopWants(now)
	if int64(b.carried(adenaID)) <= b.reserve() {
		return false
	}
	from := b.world.Self.Position(now)
	var wants []want
	planned := false
	wanted := func(rows []MarketSellRow) bool {
		if !planned {
			wants, planned = b.marketWants(), true
		}
		return b.listedWants(rows, wants)
	}
	var best int32
	var bestAt Point
	bestDist := int64(math.MaxInt64)
	for id, o := range b.world.Objects {
		if !sellsToBot(o) || m.cooled.held(id, now) {
			continue
		}
		d := dist2(from, o.Position(now))
		if d >= bestDist {
			continue
		}
		if l, ok := board.Listing(id, storeSell); ok && !wanted(l.sell) {
			continue
		}
		best, bestDist = id, d
	}
	for _, l := range b.townListings(now, storeSell) {
		if d := dist2(from, l.at); d < bestDist && len(l.sell) > 0 && !m.cooled.held(l.owner, now) && wanted(l.sell) {
			best, bestAt, bestDist = l.owner, l.at, d
		}
	}
	if best == 0 {
		return false
	}
	if !planned {
		wants = b.marketWants()
	}
	if len(wants) == 0 {
		return false
	}
	m.v = npcVisit{obj: best, at: bestAt}
	return true
}

// marketWants are what a store visit looks for, in budget order: the
// supplies tier, each trip target of the use meter (supplies) carried
// under SupplyPolicy.Refill percent, up to the target, wherever it is
// sold, then the CP stock's difference (cpShort) as one want of CP
// Potions a Greater one counts cpGreaterUnits of (storeUnits), then the
// cubic summons' Crystal: D no spawned merchant sells (cubicWants); then the
// gear tier, the gear goal's pieces (gearGoal), of a piece made at an exchange
// list its store-bought ingredients (exchangeStoreWants); then the chain tier, the
// workshop chain's base materials no spawned merchant sells (chainLacks),
// bought at most at their reference price (offers). A workshop's own buys
// (workshopWants), then the project tier, the open recipe project's base
// materials no spawned merchant sells (projectLacks) at most at their
// reference price, come between the supplies and the gear tiers.
func (b *Brain) marketWants() []want {
	var out []want
	for _, s := range b.supplies() {
		if have := b.carried(s.item); b.refills(have, s.count) {
			out = append(out, want{buyRow: buyRow{Item: s.item, Count: s.count - have}, tier: tierSupplies})
		}
	}
	if n := b.cpShort(); n > 0 {
		out = append(out, want{buyRow: buyRow{Item: itemCPPotion, Count: n}, tier: tierSupplies})
	}
	for _, r := range b.cubicWants() {
		out = append(out, want{buyRow: r, tier: tierSupplies})
	}
	out = append(out, b.workshopWants()...)
	for _, r := range b.projectLacks(false) {
		out = append(out, want{buyRow: r, tier: tierProject})
	}
	goal, _ := b.gearGoal()
	for _, id := range goal {
		if b.viaExchange(id) {
			// Made at an exchange list: its gear no spawned merchant sells
			// and its missing crystals from a store, once the adena past
			// the gear floor pays the rest too (exchangeWants buys the
			// merchants' gear after).
			o, _ := b.exchangeOffer(id)
			if o.fromStores() && o.spend <= int64(b.carried(adenaID))-b.floor(tierGear) {
				out = append(out, exchangeStoreWants(&o)...)
			}
			continue
		}
		out = append(out, want{buyRow: buyRow{Item: id, Count: 1}, tier: tierGear})
	}
	for _, r := range b.chainLacks(false) {
		out = append(out, want{buyRow: r, tier: tierChain})
	}
	return out
}

// marketCap is the most the bot pays for one of item, listed at reference
// price ref (else the travel map's): MaxOverReference percent of the
// reference price, and never more than a spawned merchant's base price for
// it. ok is false when neither price is known.
func (b *Brain) marketCap(item, ref int32) (int64, bool) {
	m := b.cfg.Travel
	if ref <= 0 {
		ref = m.prices[item]
	}
	limit, ok := int64(-1), false
	if ref > 0 {
		limit, ok = int64(ref)*int64(b.persona.Market.MaxOverReference)/100, true
	}
	if p, sold := m.cheapest[item]; sold && m.spawnedSold[item] && (!ok || int64(p) < limit) {
		limit, ok = int64(p), true
	}
	return limit, ok
}

// offerCap is the most want w pays for one of template id, listed at
// reference price ref (else the travel map's): its own most when set (a
// workshop recipe scroll); for the chain, workshop and project tiers the
// price cap
// (marketCap) and at most the reference price, never
// MaxOverReference past it (D57 Q3); else the price cap. ok is false when
// no cap is known.
func (b *Brain) offerCap(w want, id, ref int32) (int64, bool) {
	switch {
	case w.most > 0:
		return w.most, true
	case w.tier == tierChain || w.tier == tierWorkshop || w.tier == tierProject:
		limit, ok := b.marketCap(id, ref)
		if ref <= 0 {
			ref = b.cfg.Travel.prices[id]
		}
		return min(limit, int64(ref)), ok && ref > 0
	}
	return b.marketCap(id, ref)
}

// marketRows is the purchase from store window l, the budget spent tier
// by tier above each tier's floor (docs/items.md section 5): per wanted
// item, its rows at or under the price cap, cheapest per unit first
// (offers), each at its listed price exactly (the server refuses the whole
// purchase otherwise), as many as the row lists, the want needs (a row
// worth more units than the want still needs is passed over: the CP stock
// is never overfilled) and the adena allows, the project tier's rows
// together at most its ProjectShare of the adena past its floor when it
// starts (projectShare); of the gear, one piece per slot, and a piece of the planned set (gearGoal) only
// with the rest of the set still paid at its price (piecePrice), but for a
// piece of the slot the open project's product fills (unsaved). A package
// store sells only its whole list: nothing is bought from one.
func (b *Brain) marketRows(l PrivateStoreListSell) []storeRow {
	if l.Packaged {
		return nil
	}
	_, set := b.gearGoal()
	saved := b.unsaved(set) // the set's pieces the rest reserve holds
	var spent int64
	share := int64(-1) // the project tier's adena left, set at its first row
	var rows []storeRow
	var got []int32 // the templates rows buy
	var bought [slotCount]bool
	for _, w := range b.marketWants() {
		t, slot := w.tier, slotNone
		if g, ok := b.gearItem(w.Item); ok {
			if slot = slotOf(g.part); bought[slot] {
				continue
			}
			t = max(t, tierGear)
		}
		var rest int64 // the planned set's pieces still to buy after this one
		if slices.Contains(set, w.Item) {
			for _, id := range saved {
				if id != w.Item && !slices.Contains(got, id) {
					p, _ := b.pieceSpend(id)
					rest += p
				}
			}
		}
		need := int64(w.Count)
		for _, it := range b.offers(l, w) {
			u := int64(storeUnits(w.Item, it.TemplateID))
			n := min(need/u, int64(it.Count))
			if it.Price > 0 {
				n = min(n, (int64(l.BuyerAdena)-spent-b.floor(t)-rest)/int64(it.Price))
				if w.tier == tierProject {
					if share < 0 {
						share = b.projectShare(int64(l.BuyerAdena) - spent - b.floor(tierProject))
					}
					n = min(n, share/int64(it.Price))
				}
			}
			if n < 1 {
				// A later row may still fit: a CP Potion where a Greater
				// one is worth more than the want needs or costs more
				// than the adena left.
				continue
			}
			if w.tier == tierProject {
				share -= n * int64(it.Price)
			}
			bought[slot] = true
			spent += n * int64(it.Price)
			need -= n * u
			rows = append(rows, storeRow{Object: it.ObjectID, Count: int32(n), Price: it.Price})
			got = append(got, w.Item)
			if len(rows) == shopMaxRows {
				return rows
			}
			if need == 0 {
				break
			}
		}
	}
	return rows
}

// offers are the rows of window l listing a template that counts toward
// want w's item (storeUnits) at or under the want's price cap for it
// (offerCap), cheapest per unit first, and of an equal price per unit the
// one worth more units first: for the CP want, cheapest per CP, Greater
// first.
func (b *Brain) offers(l PrivateStoreListSell, w want) []StoreItem {
	item := w.Item
	var out []StoreItem
	for _, it := range l.Items {
		if storeUnits(item, it.TemplateID) == 0 || it.Count < 1 || it.Price < 0 {
			continue
		}
		if limit, ok := b.offerCap(w, it.TemplateID, it.ReferencePrice); ok && int64(it.Price) <= limit {
			out = append(out, it)
		}
	}
	slices.SortStableFunc(out, func(x, y StoreItem) int {
		ux, uy := int64(storeUnits(item, x.TemplateID)), int64(storeUnits(item, y.TemplateID))
		return cmp.Or(cmp.Compare(int64(x.Price)*uy, int64(y.Price)*ux), cmp.Compare(uy, ux))
	})
	return out
}

// storeUnits is how many of want item one of template id counts for: 1
// for item itself; for the CP want (itemCPPotion, cpShort) a Greater CP
// Potion counts cpGreaterUnits; 0 for any other template.
func storeUnits(item, id int32) int32 {
	if id == item {
		return 1
	}
	if item == itemCPPotion {
		return cpUnits(id)
	}
	return 0
}

// marketEvent moves the visit on with the server's answer ev: the store's
// list after the second click, and the deal's items.
func (b *Brain) marketEvent(ev Event) {
	m := &b.market
	if !m.active() {
		return
	}
	switch e := ev.(type) {
	case PrivateStoreListSell:
		if m.step == marketAsked && !m.buyer && e.OwnerID == m.v.obj {
			m.list, m.step, m.waitUntil = &e, marketIdle, time.Time{}
		}
	case PrivateStoreListBuy:
		if m.step == marketAsked && m.buyer && e.OwnerID == m.v.obj {
			m.sale, m.step, m.waitUntil = &e, marketIdle, time.Time{}
		}
	case InventoryUpdate, ItemList:
		if m.step == marketBuying {
			// The purchase came: the visit ends at the next decision.
			m.waitUntil = time.Time{}
		}
	}
}
