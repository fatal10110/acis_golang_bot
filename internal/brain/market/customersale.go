package market

import (
	"cmp"
	"maps"
	"slices"
	"sort"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The customer sale (DH6, docs/demand-hunts.md "Routing and fulfillment"): a bot that holds an
// item a customer demands (a demand piece with a pays) or a workshop wants (a material want,
// DH1) sells it to that buyer through a board hand-over of its own kind (PostItemSale): on a
// supply trip's arrival in a board town it posts the sale of such an item, one unit or a
// count of a stack (#1595, saleUnits and BuysUnits), the buyers at the highest price named, a
// customer at its pays, a workshop at its want's price, and only above what a merchant pays
// for it (merchantPays), and then further ones one after the other (salevisit.go). A buyer
// claims it in the post's town: a workshop in its town spell (the trade's handoverClaim), a
// customer wherever it stands in that town (ItemBuy), which a posted sale naming it calls to
// from its spot (BuyTown, the supply trip's CauseBuy). The claimer stands ready, the holder
// walks to it and sends the trade request, the claimer adds the price of the count in adena
// first and confirms once the count is in, and the holder confirms last (the trade's handover
// steps): the scroll sale's roles.
//
// Pacing: the hand-over's (internal/brain/trade): one trade request per claim, its answer
// bounded by the server's request expiry, one add and one confirm a side, the board's post
// (SaleRosterTTL) and claim (HandoverWait) windows, a town visit's itemVisitPosts posts
// within itemVisitWait; the walk is the kernel's frame pacer's,
// the customer's trip to the post's town the supply trip's (its gap, the gatekeeper trip's
// Travel.Gap). Nothing on the wire is new.

// scrollRecipes maps the travel map's recipe scroll templates to the recipes each teaches.
func (m *Market) scrollRecipes() map[int32][]int32 {
	if m.scrolls == nil {
		m.scrolls = make(map[int32][]int32)
		recipes := m.travel().Recipes()
		for _, id := range slices.Sorted(maps.Keys(recipes)) {
			if s := recipes[id].ScrollID; s != 0 {
				m.scrolls[s] = append(m.scrolls[s], id)
			}
		}
	}
	return m.scrolls
}

// saleScroll reports whether template t is a scroll the bot keeps for a sale (scrollSaleOn): a
// recipe scroll with a reference price, one of whose recipes makes a product of
// ProjectPolicy.SellGrade or above (its crystal type), that is not the open project's scroll;
// and the scroll of an ungraded intermediate (interScroll) while a workshop wants it on the
// board (refreshInterScrolls, #1580).
func (m *Market) saleScroll(t int32) bool {
	tm := m.travel()
	if tm == nil || tm.Recipes() == nil {
		return false
	}
	ids, ok := m.scrollRecipes()[t]
	if !ok || tm.Prices()[t] <= 0 || !m.scrollSaleOn() || t == m.projectScroll() {
		return false
	}
	return m.hunt.interScrolls[t] || slices.ContainsFunc(ids, func(id int32) bool {
		g, graded := tm.Grades()[tm.Recipes()[id].Product.ItemID]
		return graded && int32(g) >= m.d.Persona.Project.SellGrade
	})
}

// interScroll reports whether template t is the scroll of an ungraded intermediate: every recipe
// it teaches makes a product with no crystal grade that is no weapon or armor, as the Crafted
// Leather or the Mithril Alloy is. SellGrade has no meaning for it, so the gear scrolls keep
// theirs.
func (m *Market) interScroll(t int32) bool {
	tm := m.travel()
	ids := m.scrollRecipes()[t]
	return len(ids) > 0 && !slices.ContainsFunc(ids, func(id int32) bool {
		p := tm.Recipes()[id].Product.ItemID
		_, graded := tm.Grades()[p]
		return graded || tm.Equipment()[p]
	})
}

// intermediates are the scrolls of the ungraded intermediates (interScroll), built once: the travel
// map alone says which, and a tick asks it of every want of the board (#1613).
func (m *Market) intermediates() map[int32]bool {
	if m.inters == nil {
		m.inters = make(map[int32]bool)
		for t := range m.scrollRecipes() {
			if m.interScroll(t) {
				m.inters[t] = true
			}
		}
	}
	return m.inters
}

// refreshInterScrolls rebuilds, at now, the set of the intermediates' scrolls a workshop wants on
// the board (interScrolls): those in the want of another bot. The bot keeps for a sale the ones with
// a reference price (saleScroll). Without a sale (scrollSaleOn) or a board, none. Saved for a sale like a gear
// scroll once it is looted, it reaches the workshop through the project's scroll sale at the
// want's price.
func (m *Market) refreshInterScrolls(now time.Time) {
	m.hunt.interScrolls = nil
	tm := m.travel()
	if tm == nil || tm.Recipes() == nil || m.registry() == nil || !m.scrollSaleOn() {
		return
	}
	self, inters := m.d.World.Self.ObjectID, m.intermediates()
	for _, w := range m.readBoard(now).Wants() {
		if !inters[w.Item()] || w.Owner() == self || w.Price() <= 0 {
			continue
		}
		if m.hunt.interScrolls == nil {
			m.hunt.interScrolls = make(map[int32]bool)
		}
		m.hunt.interScrolls[w.Item()] = true
	}
}

// projectScroll is the open recipe project's scroll, 0 for none or while the option is off.
func (m *Market) projectScroll() int32 {
	if m.d.Hooks.ProjectOpen == nil || m.d.Hooks.ProjectOn == nil || !m.d.Hooks.ProjectOn() {
		return 0
	}
	recipe, _ := m.d.Hooks.ProjectOpen()
	return m.travel().Recipes()[recipe].ScrollID
}

// demandRoute reports whether the bot has a sale route for wanted item: a recipe scroll it
// sells to a workshop (saleScroll), or any item that is no recipe scroll by a customer sale
// (itemSaleOn).
func (m *Market) demandRoute(item int32) bool {
	if m.saleScroll(item) {
		return true
	}
	_, scroll := m.scrollRecipes()[item]
	return !scroll && m.itemSaleOn()
}

// demands reports whether item is one of the bot's own published demand pieces: a piece it
// hunts for itself is no sale.
func (m *Market) demands(item int32) bool {
	return slices.ContainsFunc(m.pub.sent, func(p botclient.DemandPiece) bool { return p.Item() == item })
}

// merchantPays is what a merchant pays for one item template t: half its reference price (the
// server's sell price).
func (m *Market) merchantPays(t int32) int64 { return int64(m.travel().Prices()[t]) / 2 }

// keepsOwn is Keeps but for DemandKept: what the bot keeps for its own use, a project, a
// party's workshop or a scroll sale, which so goes to no customer sale either (saleItems). The
// shop's keep reads the market's own provider, which skips DemandKept while this asks.
func (m *Market) keepsOwn(t int32) bool {
	m.ownKeeps = true
	defer func() { m.ownKeeps = false }()
	return m.d.Shop.Keeps(t)
}

// saleItems are the templates of the carried items the bot may post a customer sale of:
// those of an unequipped stack that sells, none of whose unequipped copies gear keeps
// (gearKeeps: a hand-over gives any copy of the template), lowest first, the found-only
// materials after the rest: their low ids would hold back every other item's, and a buy store
// takes them whole besides (storeRoom). A town visit posts them in the order of saleOffers.
func (m *Market) saleItems() []int32 {
	var out, kept []int32
	for _, it := range m.d.World.Inventory.Items {
		t := it.TemplateID
		if it.Equipped || it.Count <= 0 || !m.sells(t) {
			continue
		}
		if m.gearKeeps(it) {
			kept = append(kept, t)
		} else if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	out = slices.DeleteFunc(out, func(t int32) bool { return slices.Contains(kept, t) })
	slices.SortFunc(out, func(a, b int32) int {
		if x, y := m.foundOnly(a), m.foundOnly(b); x != y {
			if x {
				return 1
			}
			return -1
		}
		return cmp.Compare(a, b)
	})
	return out
}

// gearKeeps reports whether gear keeps carried item it, which the junk sale so never takes
// either (Shop.Junk): a piece the errand wears next, the weapon it falls back to, as the one a
// shadow weapon replaced, or a piece of the set it buys towards. A piece bought for one of
// these is no sale (#1677). Off: false.
func (m *Market) gearKeeps(it botclient.Item) bool {
	if _, wearable := m.travel().Gear()[it.TemplateID]; !wearable {
		return false
	}
	g := m.d.Gear
	return g.WearsKept(it) || g.FallsBack(it) || g.KeepsForSet(it)
}

// sells reports whether a customer sale of item template t may be posted: no recipe scroll (the
// scroll sale's), none the bot keeps for its own use, a project or a party's workshop (keepsOwn;
// an item DemandKept holds for this very sale still is one) and none it demands itself.
func (m *Market) sells(t int32) bool {
	if m.keepsOwn(t) || m.demands(t) {
		return false
	}
	_, scroll := m.scrollRecipes()[t]
	return !scroll
}

// stocked reports whether the bot carries the units of its demand piece p already (one for
// a piece): it claims no customer sale of it (BuysUnits), and the piece says so on the board.
func (m *Market) stocked(p botclient.DemandPiece) bool {
	return m.carried(p.Item()) >= max(p.Units(), 1)
}

// itemOffers are what the buyers of item in town offer at now, by buyer: the customers but
// the bot whose demand piece of it has a pays and is not stocked, and the workshops of town
// (a listing or a roster entry there) that want it and have the load for it (WantPiece.Full,
// #1719), a customer its pays, a workshop its want's price.
func (m *Market) itemOffers(item int32, town int, now time.Time) map[int32]int64 {
	v, self := m.readBoard(now), m.d.World.Self.ObjectID
	offers := make(map[int32]int64)
	for _, d := range v.Demand() {
		if d.Item() == item && d.Customer() != self && d.Pays() > 0 && !d.Stocked() {
			offers[d.Customer()] = max(offers[d.Customer()], d.Pays())
		}
	}
	inTown := func(o int32) bool {
		return slices.ContainsFunc(v.Listings(), func(l botclient.MarketListing) bool { return l.Town() == town && l.Owner() == o }) ||
			slices.ContainsFunc(v.Roster(), func(e botclient.RosterEntry) bool { return e.Town() == town && e.Owner() == o })
	}
	for _, w := range v.Wants() {
		if w.Item() == item && w.Owner() != self && w.Price() > 0 && !w.Full() && inTown(w.Owner()) {
			offers[w.Owner()] = max(offers[w.Owner()], w.Price())
		}
	}
	return offers
}

// itemBuyers are the buyers a customer sale of item in town names at now, and its price:
// those of itemOffers that offer the highest price. None for no offer.
func (m *Market) itemBuyers(item int32, town int, now time.Time) ([]int32, int64) {
	offers := m.itemOffers(item, town, now)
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

// BuysUnits are the units of customer sale e the bot claims, 0 for none: its own posted price
// for e's item (a workshop's want price, while its want has units it has not bought
// (ItemBought); a customer's demand piece's pays, the piece's units not carried yet: a piece
// bought within demandGap of the demand's refresh is no second purchase) is at least e's
// price, the adena past its floor pays it now and the item fits its load. Of a countable item
// (#1595) it takes as many as the post offers, up to the units still open, those that adena
// pays at e's price a unit and those that fit under the half-speed band; of any other, one.
// It is the trade's Hooks.BuysUnits. Off: 0.
func (m *Market) BuysUnits(e botclient.MarketHandover) int32 {
	if !m.on() {
		return 0
	}
	var posted int64
	var open int32
	if m.workshops() {
		for _, w := range m.hunt.pubSent {
			if left := w.Units() - m.hunt.bought[e.Item()]; w.Item() == e.Item() && left > 0 {
				posted, open = max(posted, w.Price()), max(open, left)
			}
		}
	} else {
		for _, p := range m.pub.sent {
			if p.Item() == e.Item() && !m.stocked(p) {
				posted, open = max(posted, p.Pays()), max(open, max(p.Units(), 1)-m.carried(p.Item()))
			}
		}
	}
	if posted <= 0 || posted < int64(e.Price()) || !m.d.Trade.SalePays(e.Price()) {
		return 0
	}
	units := int32(1)
	if m.countable(e.Item()) && e.Price() > 0 {
		tier := needs.TierGear
		if m.workshops() {
			tier = needs.TierWorkshop
		}
		spare := (int64(m.carried(adenaID)) - m.floor(tier)) / int64(e.Price())
		units = int32(max(min(int64(e.Count()), int64(open), spare), 1))
	}
	// The most of them that fit: the load grows with the count.
	fit := sort.Search(int(units), func(i int) bool {
		return !m.d.Gear.LoadFits([]gear.BuyRow{{Item: e.Item(), Count: int32(i + 1)}})
	})
	return int32(fit)
}

// countable reports whether one customer sale may hand several units of item t (#1595): a
// stack that is no equipment and no recipe scroll. Any other item, as a dear piece of gear
// is, hands one.
func (m *Market) countable(t int32) bool {
	tm := m.travel()
	_, scroll := m.scrollRecipes()[t]
	return tm.Stackable()[t] && !tm.Equipment()[t] && !scroll
}

// itemSalePosts are the posted customer sales of the board at now that name the bot and that
// it buys (BuysUnits), oldest first.
func (m *Market) itemSalePosts(now time.Time) []botclient.MarketHandover {
	self := m.d.World.Self.ObjectID
	var out []botclient.MarketHandover
	for _, e := range m.readBoard(now).Handovers() {
		if e.Item() != 0 && e.State() == botclient.HandoverPosted && e.Customer() != self && slices.Contains(e.Crafters(), self) && m.BuysUnits(e) > 0 {
			out = append(out, e)
		}
	}
	return out
}

// ItemBuy is a customer's part of a customer sale, at the head of rule "handover": in a board
// town it claims the oldest post of that town naming it that it buys (itemSalePosts), marks
// the claim ready where it stands and holds the turn there, standing, for HandoverWait or
// while the holder's trade is open; the trade is rule 2's (the claimer side). A workshop
// claims in its town spell instead. It is the trade's Hooks.ItemBuy. Off: no decision.
func (m *Market) ItemBuy(now time.Time) (Action, bool) {
	if !m.on() {
		return Action{}, false
	}
	r, t := m.registry(), m.d.Trade
	if r == nil || m.workshops() {
		return Action{}, false
	}
	c := t.Hand()
	if !t.ClaimLive(now) && !m.claimItemSale(now) {
		return Action{}, false
	}
	if !c.Buys || c.Traded {
		return Action{}, false
	}
	if c.ReadyAt.IsZero() {
		if m.d.World.Self.Moving(now) {
			// Ready where it stands, holding the turn: a walk under way would carry it
			// out of the holder's range (#1658).
			return Action{}, true
		}
		if !r.ReadyHandover(c.Claim, m.d.World.Self.ObjectID, m.d.World.Self.Position(now), now) {
			return Action{}, false
		}
		c.ReadyAt = now
	}
	if tr := &m.d.World.Trade; tr.Open() {
		return Action{}, tr.PartnerID == c.Customer
	}
	if now.Sub(c.ReadyAt) >= botclient.HandoverWait {
		m.log().Info("demand: item sale claim waited out", "id", c.Claim, "item", c.Scroll, "holder", c.Customer)
		m.d.Recorder.GiveUp(errand.ItemSale, errand.StepClaim, errand.ReasonTimeout)
		r.ReleaseHandover(c.Claim, m.d.World.Self.ObjectID)
		t.ForgetClaim()
		return Action{}, false
	}
	return Action{}, true
}

// claimItemSale claims the oldest customer sale of the board town the bot stands in that
// names it and that it buys, and reports whether it did.
func (m *Market) claimItemSale(now time.Time) bool {
	town, ok := m.d.Trade.BoardTown(now)
	if !ok {
		return false
	}
	self := m.d.World.Self.ObjectID
	for _, e := range m.itemSalePosts(now) {
		if e.Town() != town {
			continue
		}
		if units, ok := m.registry().ClaimHandoverUnits(e.ID(), self, town, m.BuysUnits(e), now); ok {
			m.d.Trade.Claimed(e, units)
			return true
		}
	}
	return false
}

// buyTown is where a posted customer sale calls the bot, a customer at its spot, to claim it
// (the supply trip's CauseBuy): the post's town, the zero point when it is the board town of
// the town the trip starts at (Trip.TripStart: where the bot's Scroll of Escape lands, else
// the town it walks to); false for none, and for a bot with karma, which takes no gatekeeper.
// The post is the oldest it buys that still waits itemCallLead: one ending sooner calls nobody.
func (m *Market) buyTown(now time.Time) (botclient.Point, bool) {
	if !m.on() {
		return botclient.Point{}, false
	}
	r := m.registry()
	if r == nil || m.workshops() || m.d.World.Self.Karma > 0 {
		return botclient.Point{}, false
	}
	posts := m.itemSalePosts(now)
	i := slices.IndexFunc(posts, func(e botclient.MarketHandover) bool { return e.Expires().Sub(now) >= itemCallLead })
	if i < 0 {
		return botclient.Point{}, false
	}
	e := posts[i]
	if near := m.d.Trip.TripStart(); near != nil {
		if t, ok := r.Town(*near); ok && t == e.Town() {
			return botclient.Point{}, true
		}
	}
	return r.TownPoint(e.Town()), true
}

// BuyTown is the trip's goal town of a customer sale's call (Hooks.BuyTown): the zero point
// for none. Off: the zero point.
func (m *Market) BuyTown(now time.Time) botclient.Point {
	p, _ := m.buyTown(now)
	return p
}

// BuyCalled reports whether a customer sale posted in a board town names the bot (the supply
// trip's Hooks.BuyCalled). Off: false.
func (m *Market) BuyCalled(now time.Time) bool {
	_, ok := m.buyTown(now)
	return ok
}

// demandKeepTick notes, at now, since when the bot carries each item DemandKept may hold: an
// unequipped one a buyer posts more for than a merchant pays (buyerPrice), for a bot with a
// customer sale route and a DemandSettings.Keep. One no longer carried or worth it is
// forgotten, so a later loot of it, or a want posted again, starts afresh. While the bot keeps
// one for its own use (keepsOwn) the time moves on with now: the keep for the buyer starts when
// that use lets go, as for a material an open project holds past DemandSettings.Keep (#1596).
func (m *Market) demandKeepTick(now time.Time) {
	d := &m.hunt
	if m.demandSettings().Keep <= 0 || !m.itemSaleOn() {
		d.kept = nil
		return
	}
	seen := make(map[int32]bool)
	for _, it := range m.d.World.Inventory.Items {
		t := it.TemplateID
		if it.Equipped || it.Count <= 0 || t == adenaID || seen[t] {
			continue
		}
		price := m.buyerPrice(t, now)
		if price <= m.merchantPays(t) {
			continue
		}
		seen[t] = true
		_, ok := d.kept[t]
		if ok && !m.keepsOwn(t) {
			continue
		}
		if d.kept == nil {
			d.kept = make(map[int32]time.Time)
		}
		d.kept[t] = now
		if !ok {
			m.log().Info("demand: item kept for a buyer", "item", t, "hunt", price, "keep", m.demandSettings().Keep)
		}
	}
	maps.DeleteFunc(d.kept, func(t int32, _ time.Time) bool { return !seen[t] })
}

// buyerPrice is the price item template t is kept for at now: its hunt worth on the ledger (a
// buyer's posted price while units are outstanding, Ledger.HuntWorth) or, when higher, the
// price the hunt goes out for and the sale is posted at, the board's (huntTotals), of an item
// with a sale route (demandRoute) that the bot does not demand itself. The ledger alone
// drops an intermediate once a workshop can craft it, while the workshops still want it
// (#1657). 0 for none.
func (m *Market) buyerPrice(t int32, now time.Time) int64 {
	price := m.registry().Ledger().HuntWorth(t)
	m.huntTotals(now)
	if want := m.hunt.totalPrices[t]; want > price && m.demandRoute(t) && !m.demands(t) {
		return want
	}
	return price
}

// demandKept reports whether the bot keeps item template t from the junk sale and every other
// sale round: demandKeepTick noted it less than DemandSettings.Keep ago and the load is under
// the half-speed band the shop errand keeps it in. Past either it sells as before.
func (m *Market) demandKept(t int32) bool {
	since, ok := m.hunt.kept[t]
	return ok && m.now().Sub(since) < m.demandSettings().Keep && !view.Slowed(m.d.World)
}
