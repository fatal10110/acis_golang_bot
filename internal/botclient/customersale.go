package botclient

import (
	"maps"
	"math"
	"slices"
	"time"
)

// The customer sale (DH6, docs/demand-hunts.md "Routing and fulfillment"):
// a bot that holds an item a customer demands (a demand piece with a pays)
// or a workshop wants (a material want, DH1) sells it to that buyer through
// a board hand-over of its own kind (postItemSale): on a supply trip's
// arrival in a board town it posts the sale of one such item, the buyers at
// the highest price named, a customer at its pays, a workshop at its want's
// price, and only above what a merchant pays for it (merchantPays). A
// buyer claims it in the post's town: a workshop in its town spell
// (handoverClaim, saleCalls calls it home), a customer wherever it stands
// in that town (ruleItemBuy), which a posted sale naming it calls to from
// its spot (buyTown, the supply trip's causeBuy). The claimer stands ready,
// the holder walks to it and sends the trade request, the claimer adds the
// price in adena first and confirms once the item is in, and the holder
// confirms last (handoverStep): the scroll sale's roles (scrollsale.go).
// The hunter's side is the demand hunt's (demandhunt.go): demandWants and
// wantChecks take the customers' pieces and the material wants with this
// route (demandRoute), within the claim bound of each (huntTotals).
//
// Pacing: the hand-over's (handover.go): one trade request per claim, its
// answer bounded by the server's request expiry (tradeRequestTimeout), one
// add and one confirm a side, the board's post (saleRosterTTL) and claim
// (handoverClaimTTL) windows and the claimer's handoverWait; the walk is
// goTo's (the frame pacer), the customer's trip to the post's town the
// supply trip's (supplyTripGap, the gatekeeper trip's Travel.Gap). Nothing
// on the wire is new.

// itemSaleOn reports whether the bot sells what it holds to the board's
// buyers by a customer sale: a market board and a travel map, the bot
// neither a workshop (it uses what it finds) nor a clan member whose clan
// crafters keep its loot (memberHold).
func (b *Brain) itemSaleOn() bool {
	return b.cfg.Market != nil && b.cfg.Travel != nil && !b.workshops() && !b.memberActive()
}

// demandRoute reports whether the bot has a sale route for wanted item: a
// recipe scroll it sells to a workshop (saleScroll), or any item that is
// no recipe scroll by a customer sale (itemSaleOn).
func (b *Brain) demandRoute(item int32) bool {
	if b.saleScroll(item) {
		return true
	}
	_, scroll := b.recipeScrolls()[item]
	return !scroll && b.itemSaleOn()
}

// demands reports whether item is one of the bot's own published demand
// pieces: a piece it hunts for itself is no sale.
func (b *Brain) demands(item int32) bool {
	return slices.ContainsFunc(b.demand.sent, func(p DemandPiece) bool { return p.item == item })
}

// merchantPays is what a merchant pays for one item template t: half its
// reference price (the server's sell price).
func (b *Brain) merchantPays(t int32) int64 {
	return int64(b.cfg.Travel.prices[t]) / 2
}

// saleItems are the templates of the carried items the bot may post a
// customer sale of, lowest first: unequipped, no recipe scroll (the scroll
// sale's), none the bot keeps for its own use, a project or a party's
// workshop (keepsOwn: Shop.Keep, uses, projectKeeps, chainKeeps,
// craftAside; an item demandKept holds for this very sale still is one)
// and none it demands itself.
func (b *Brain) saleItems() []int32 {
	var out []int32
	for _, it := range b.world.Inventory.Items {
		t := it.TemplateID
		if it.Equipped || it.Count <= 0 || slices.Contains(out, t) || b.keepsOwn(t) || b.demands(t) {
			continue
		}
		if _, scroll := b.recipeScrolls()[t]; !scroll {
			out = append(out, t)
		}
	}
	slices.Sort(out)
	return out
}

// itemBuyers are the buyers a customer sale of item in town names at now,
// and its price: of the customers but the bot whose demand piece of it has
// a pays, and the workshops of town (a listing or a roster entry there)
// that want it, those offering the highest price, a customer its pays, a
// workshop its want's price. None for no offer.
func (b *Brain) itemBuyers(item int32, town int, now time.Time) ([]int32, int64) {
	v, self := b.readBoard(now), b.world.Self.ObjectID
	offers := make(map[int32]int64)
	for _, d := range v.demand {
		if d.item == item && d.customer != self && d.pays > 0 {
			offers[d.customer] = max(offers[d.customer], d.pays)
		}
	}
	inTown := func(o int32) bool {
		return slices.ContainsFunc(v.listings, func(l MarketListing) bool { return l.town == town && l.owner == o }) ||
			slices.ContainsFunc(v.roster, func(e RosterEntry) bool { return e.town == town && e.owner == o })
	}
	for _, w := range v.wants {
		if w.item == item && w.owner != self && w.price > 0 && inTown(w.owner) {
			offers[w.owner] = max(offers[w.owner], w.price)
		}
	}
	if len(offers) == 0 {
		return nil, 0
	}
	best := slices.Max(slices.Collect(maps.Values(offers)))
	var buyers []int32
	for o, p := range offers {
		if p == best {
			buyers = append(buyers, o)
		}
	}
	slices.Sort(buyers)
	return buyers, best
}

// postItemSale posts a customer sale of a carried item (saleItems) once per
// town visit (handoverRun.post) and reports whether it did: the bot in a
// town of the board with a customer sale route (itemSaleOn), the first item
// whose buyers (itemBuyers) offer more than a merchant pays for it. The
// post waits saleRosterTTL: a customer comes from its spot to claim it.
func (b *Brain) postItemSale(now time.Time) bool {
	h := &b.hand
	if !h.post || !b.itemSaleOn() {
		return false
	}
	town, ok := b.boardTown(now)
	if !ok {
		return false
	}
	for _, item := range b.saleItems() {
		buyers, price := b.itemBuyers(item, town, now)
		if len(buyers) == 0 || price <= b.merchantPays(item) {
			continue
		}
		p := int32(min(price, math.MaxInt32))
		id := b.cfg.Market.PostItemSale(b.world.Self.ObjectID, item, town, buyers, p, SaleRosterTTL, now)
		h.post, h.id, h.sent, h.failed, h.handed, h.sale, h.price, h.rows, h.sells = false, id, time.Time{}, false, 0, item, p, nil, true
		b.cfg.log.Info("demand: item sale posted", "item", item, "price", p, "town", town, "buyers", len(buyers))
		return true
	}
	return false
}

// buysItem reports whether the bot claims customer sale e: its own posted
// price for e's item (a workshop's want price, a customer's demand piece's
// pays, the piece's units not carried yet: a piece bought within
// demandGap of the demand's refresh is no second purchase) is at least e's
// price, the adena past its floor pays it now (salePays) and the item fits
// its load (loadFits).
func (b *Brain) buysItem(e MarketHandover) bool {
	var posted int64
	if b.workshops() {
		for _, w := range b.dem.pubSent {
			if w.item == e.item {
				posted = max(posted, w.price)
			}
		}
	} else {
		for _, p := range b.demand.sent {
			if p.item == e.item && b.carried(e.item) < max(p.units, 1) {
				posted = max(posted, p.pays)
			}
		}
	}
	return posted > 0 && posted >= int64(e.price) && b.salePays(e.price) && b.loadFits(buyRow{Item: e.item, Count: 1})
}

// itemSalePosts are the posted customer sales of the board at now that name
// the bot and that it buys (buysItem), oldest first.
func (b *Brain) itemSalePosts(now time.Time) []MarketHandover {
	self := b.world.Self.ObjectID
	var out []MarketHandover
	for _, e := range b.readBoard(now).handovers {
		if e.item != 0 && e.state == HandoverPosted && e.customer != self && slices.Contains(e.crafters, self) && b.buysItem(e) {
			out = append(out, e)
		}
	}
	return out
}

// ruleItemBuy is a customer's part of a customer sale, at the head of rule
// "handover": in a board town it claims the oldest post of that town naming
// it that it buys (itemSalePosts), marks the claim ready where it stands
// and holds the turn there, standing, for handoverWait or while the
// holder's trade is open; the trade is rule 2's (handoverStep's claimer
// side). A workshop claims in its town spell instead (handoverClaim).
func (b *Brain) ruleItemBuy(now time.Time) (Action, bool) {
	c, r := &b.hand, b.cfg.Market
	if r == nil || b.workshops() {
		return Action{}, false
	}
	if !b.claimLive(now) && !b.claimItemSale(now) {
		return Action{}, false
	}
	if !c.buys || c.traded {
		return Action{}, false
	}
	if c.readyAt.IsZero() {
		if !r.ReadyHandover(c.claim, b.world.Self.ObjectID, b.world.Self.Position(now), now) {
			return Action{}, false
		}
		c.readyAt = now
	}
	if t := &b.world.Trade; t.Open() {
		return Action{}, t.PartnerID == c.customer
	}
	if now.Sub(c.readyAt) >= handoverWait {
		b.cfg.log.Info("demand: item sale claim waited out", "id", c.claim, "item", c.scroll, "holder", c.customer)
		b.giveUp(errandItemSale, stepClaim, reasonTimeout, now)
		b.forgetClaim()
		return Action{}, false
	}
	return Action{}, true
}

// claimItemSale claims the oldest customer sale of the board town the bot
// stands in that names it and that it buys, and reports whether it did.
func (b *Brain) claimItemSale(now time.Time) bool {
	town, ok := b.boardTown(now)
	if !ok {
		return false
	}
	self := b.world.Self.ObjectID
	for _, e := range b.itemSalePosts(now) {
		if e.town == town && b.cfg.Market.ClaimHandover(e.id, self, town, now) {
			b.claimed(e)
			return true
		}
	}
	return false
}

// buyTown is where a posted customer sale calls the bot, a customer at its
// spot, to claim it (the supply trip's causeBuy): the post's town, the
// zero point when it is the board town of the town the trip starts at
// (tripStart: where the bot's Scroll of Escape lands, else the town it
// walks to); false for none, and for a bot with karma, which takes no
// gatekeeper.
func (b *Brain) buyTown(now time.Time) (Point, bool) {
	r := b.cfg.Market
	if r == nil || b.workshops() || b.world.Self.Karma > 0 {
		return Point{}, false
	}
	posts := b.itemSalePosts(now)
	if len(posts) == 0 {
		return Point{}, false
	}
	e := posts[0]
	if near := b.tripStart(); near != nil {
		if t, ok := r.Town(*near); ok && t == e.town {
			return Point{}, true
		}
	}
	return r.TownPoint(e.town), true
}

// demandKeepTick notes, at now, since when the bot carries each item
// demandKept may hold: an unequipped one whose hunt worth on the ledger (a
// buyer's posted price while units are outstanding, Ledger.huntWorth) is
// over what a merchant pays for it, for a bot with a customer sale route
// and a DemandSettings.Keep. One no longer carried or worth it is
// forgotten, so a later loot of it starts afresh.
func (b *Brain) demandKeepTick(now time.Time) {
	d := &b.dem
	if b.demandSettings().Keep <= 0 || !b.itemSaleOn() {
		d.kept = nil
		return
	}
	l := b.cfg.Market.Ledger()
	seen := make(map[int32]bool)
	for _, it := range b.world.Inventory.Items {
		t := it.TemplateID
		if it.Equipped || it.Count <= 0 || t == adenaID || seen[t] || l.HuntWorth(t) <= b.merchantPays(t) {
			continue
		}
		seen[t] = true
		if _, ok := d.kept[t]; !ok {
			if d.kept == nil {
				d.kept = make(map[int32]time.Time)
			}
			d.kept[t] = now
			b.cfg.log.Info("demand: item kept for a buyer", "item", t, "hunt", l.HuntWorth(t), "keep", b.demandSettings().Keep)
		}
	}
	maps.DeleteFunc(d.kept, func(t int32, _ time.Time) bool { return !seen[t] })
}

// demandKept reports whether the bot keeps item template t from the junk
// sale and every other sale round (keeps): demandKeepTick noted it less
// than DemandSettings.Keep ago and the load is under the half-speed band
// the shop errand keeps it in (slowed). Past either it sells as before.
func (b *Brain) demandKept(t int32) bool {
	since, ok := b.dem.kept[t]
	return ok && b.clock.Now().Sub(since) < b.demandSettings().Keep && !b.slowed()
}
