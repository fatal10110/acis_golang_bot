package market

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The customer sales of one town visit (#1667, docs/demand-hunts.md "The customer sale"): the
// visit's first post goes to whoever pays the most over a merchant, and once it sold, or
// expired unclaimed, further ones follow one after the other for the items a workshop of the
// town wants, a bot at most one post at a time.
const (
	// itemVisitPosts is the most customer sales one town visit posts, one trade each.
	itemVisitPosts = 4
	// itemVisitWait is how long one town visit's posts wait, all of them, from the first: one
	// post's longest window, so a visit of several posts waits unclaimed no longer than a
	// visit of one did. A later post waits what is left of it, and none is made with less
	// than HandoverPostTTL left. A claim made late in it runs its own claim window past it.
	itemVisitWait = botclient.SaleRosterTTL
	// namedLogged is the most buyers, by object id, a post's log line names: enough to tell
	// the customers that never come from one next run.
	namedLogged = 8
)

// itemVisit is the town visit's customer sales, reset at a supply trip's arrival (Arrived)
// and by its first post.
type itemVisit struct {
	// posts counts the visit's posts, town is the first one's and end is when the window of
	// all of them ends.
	posts, town int
	end         time.Time
	// over ends the visit's sales: a sale failed, the bot left the town or died, or a
	// decision found nothing left to post.
	over bool
	// sold is the item of the last sale and left its units once the sold ones are gone: the
	// trade's end comes before the InventoryUpdate that takes them out of the bag.
	sold, left int32
	// stored is set once stored materials came out of the warehouse for a sale (TookBack): the
	// visit may post a first sale, as after a supply trip's arrival.
	stored bool
}

// more reports whether the visit may post another sale after its first.
func (v *itemVisit) more() bool { return v.posts > 0 && v.posts < itemVisitPosts && !v.over }

// saleOffer is one carried item a customer sale may post now: its buyers and price
// (itemBuyers), and whether a workshop of the town that wants it is among them.
type saleOffer struct {
	item   int32
	buyers []int32
	price  int64
	shop   bool
	// units are the units one post of item offers (saleUnits).
	units int32
}

// saleOffers are the carried items (saleItems) whose buyers in town offer more than a
// merchant pays, in the order a visit posts them: the found-only materials after the rest
// (a buy store takes them besides), then the most over the merchant's price first, so a
// cheap raw material holds back no crafted one; ties keep the order of saleItems.
func (m *Market) saleOffers(town int, now time.Time) []saleOffer {
	wants := m.readBoard(now).Wants()
	var out []saleOffer
	for _, item := range m.saleItems() {
		if item == m.items.sold && m.items.left <= 0 {
			continue
		}
		buyers, price := m.itemBuyers(item, town, now)
		if len(buyers) == 0 || price <= m.merchantPays(item) {
			continue
		}
		buyers, units := m.saleUnits(item, buyers, now)
		if len(buyers) == 0 {
			continue
		}
		shop := false
		for _, w := range wants {
			shop = shop || w.Item() == item && slices.Contains(buyers, w.Owner())
		}
		out = append(out, saleOffer{item: item, buyers: buyers, price: price, shop: shop, units: units})
	}
	over := func(o saleOffer) int64 { return o.price - m.merchantPays(o.item) }
	slices.SortStableFunc(out, func(a, b saleOffer) int {
		if x, y := m.foundOnly(a.item), m.foundOnly(b.item); x != y {
			if x {
				return 1
			}
			return -1
		}
		return cmp.Compare(over(b), over(a))
	})
	return out
}

// spareUnits are the carried, unequipped units of item a customer sale may still hand: after
// one of it sold, no more than are left (itemVisit.left), whatever the bag shows until its
// InventoryUpdate.
func (m *Market) spareUnits(item int32) int32 {
	var n int32
	for _, it := range m.d.World.Inventory.Items {
		if it.TemplateID == item && !it.Equipped {
			n += it.Count
		}
	}
	if item == m.items.sold {
		n = min(n, m.items.left)
	}
	return max(n, 0)
}

// saleUnits are the buyers, of buyers, a post of item still has something to bring, and the units
// it offers them (#1595): the units spare (spareUnits), at most the largest want still open
// among them, since one of them claims; one of an item that is not countable. A workshop's want
// is open past the units on the way to it (onWay), so two sellers do not overfill it, and one
// with none open is not named. A customer's demand piece is open for its units: the claimer
// takes what it lacks.
func (m *Market) saleUnits(item int32, buyers []int32, now time.Time) ([]int32, int32) {
	wants := m.readBoard(now).Wants()
	var named []int32
	var most int32
	for _, buyer := range buyers {
		var open int32
		wanted := false
		for _, w := range wants {
			if w.Item() == item && w.Owner() == buyer {
				open, wanted = open+w.Units(), true
			}
		}
		if wanted {
			open -= m.onWay(item, buyer, now)
		} else {
			for _, d := range m.readBoard(now).Demand() {
				if d.Item() == item && d.Customer() == buyer {
					open = max(open, d.Units(), 1)
				}
			}
		}
		if open > 0 {
			named, most = append(named, buyer), max(most, open)
		}
	}
	units := int32(1)
	if m.countable(item) {
		units = max(min(most, m.spareUnits(item)), 1)
	}
	return named, units
}

// onWay are the units of item the other holders' customer sales may bring buyer at now: those
// it has claimed, and those posted and still unclaimed that name it. A done one is in the
// buyer's bag, and so out of its want at the next publish.
func (m *Market) onWay(item, buyer int32, now time.Time) int32 {
	self := m.d.World.Self.ObjectID
	var n int32
	for _, e := range m.readBoard(now).Handovers() {
		if e.Item() != item || e.Customer() == self || e.State() == botclient.HandoverDone {
			continue
		}
		if e.Crafter() == buyer || e.State() == botclient.HandoverPosted && slices.Contains(e.Crafters(), buyer) {
			n += e.Count()
		}
	}
	return n
}

// visitHolds are the units, by template, the town visit's customer sales may still take at now,
// as PostItemSale would post them: the units of the sale posted and standing, the visit's first
// post (the trade's armed Run.Post), those of the first of saleOffers, and each later one those
// of an item a workshop of the town wants. None outside a visit. It changes nothing.
func (m *Market) visitHolds(now time.Time) map[int32]int64 {
	held := make(map[int32]int64)
	h, v := m.d.Trade.Hand(), &m.items
	if h.Sells && h.ID != 0 {
		held[h.Sale] = int64(max(h.Offered, 1))
	}
	first, posts := h.Post || v.stored, itemVisitPosts
	if !first {
		if !v.more() {
			return held
		}
		posts -= v.posts
	}
	town, ok := m.d.Trade.BoardTown(now)
	if !ok || !first && (town != v.town || v.end.Sub(now) < botclient.HandoverPostTTL) {
		return held
	}
	offers := m.saleOffers(town, now)
	if first && len(offers) > 0 {
		held[offers[0].item] += int64(offers[0].units)
		posts--
	}
	for _, o := range offers {
		if !o.shop {
			continue
		}
		var carried int64
		for _, it := range m.d.World.Inventory.Items {
			if it.TemplateID == o.item && !it.Equipped {
				carried += int64(it.Count)
			}
		}
		for left := min(carried, m.shopUnits(o.item, town, now)) - held[o.item]; left > 0 && posts > 0; posts-- {
			n := min(left, int64(o.units))
			held[o.item] += n
			left -= n
		}
	}
	return held
}

// shopUnits are the units of item the workshops of town want at now.
func (m *Market) shopUnits(item int32, town int, now time.Time) int64 {
	offers := m.itemOffers(item, town, now)
	var units int64
	for _, w := range m.readBoard(now).Wants() {
		if _, ok := offers[w.Owner()]; ok && w.Item() == item {
			units += int64(w.Units())
		}
	}
	return units
}

// PostItemSale posts a customer sale of a carried item and reports whether it did: the bot in
// a town of the board with a customer sale route (itemSaleOn). The visit's first post is the
// trade's armed Run.Post: the first of saleOffers. One a workshop is named in waits the whole
// window (itemVisitWait); one only customers are named in waits customerWait at most, and
// HandoverPostTTL while a workshop's want waits behind it, since a customer that comes does so
// early. Each later post, made once the one before
// it sold or expired, is the first offer a workshop of the town wants, the same item again
// while one still does, at most itemVisitPosts a visit, and none once a party leader's wait is
// over (Trade.LeaderSaleDone). It is the trade's Hooks.PostItemSale.
// Off: false.
func (m *Market) PostItemSale(now time.Time) bool {
	if !m.on() {
		return false
	}
	r, h, v := m.registry(), m.d.Trade.Hand(), &m.items
	first := h.Post || v.stored
	if r == nil || !first && !v.more() || !m.itemSaleOn() {
		return false
	}
	town, ok := m.d.Trade.BoardTown(now)
	if !ok || !first && (town != v.town || v.end.Sub(now) < botclient.HandoverPostTTL) || m.d.Trade.LeaderSaleDone(now) {
		v.over, v.stored = true, false
		return false
	}
	offers := m.saleOffers(town, now)
	wanted := func(o saleOffer) bool { return o.shop }
	i := 0
	if !first {
		i = slices.IndexFunc(offers, wanted)
	}
	if i < 0 || i >= len(offers) {
		v.over = !first
		return false
	}
	o := offers[i]
	if first {
		*v = itemVisit{town: town, end: now.Add(itemVisitWait)}
	}
	ttl := v.end.Sub(now)
	if !o.shop {
		ttl = min(ttl, m.customerWait(o.item, o.buyers, now))
		if slices.ContainsFunc(offers, wanted) {
			ttl = min(ttl, botclient.HandoverPostTTL)
		}
	}
	m.posted = postedSale{item: o.item, buyers: o.buyers, shop: o.shop}
	v.posts++
	p := int32(min(o.price, math.MaxInt32))
	id := r.PostItemSaleUnits(m.d.World.Self.ObjectID, o.item, town, o.buyers, p, o.units, ttl, now)
	h.Post, h.ID, h.Sent, h.Failed, h.Handed, h.Sale, h.Price, h.Rows, h.Sells = false, id, time.Time{}, false, 0, o.item, p, nil, true
	h.Offered = o.units
	m.log().Info("demand: item sale posted", "item", o.item, "price", p, "count", o.units, "town", town, "buyers", len(o.buyers), "named", o.buyers[:min(len(o.buyers), namedLogged)], "post", v.posts, "workshop", o.shop, "wait", ttl)
	return true
}

// ItemSaleStands reports whether a buyer the posted customer sale e names still offers its
// price at now (itemOffers): a post no buyer would claim, a workshop's want filled, ends and
// the visit's next one follows. It is the trade's Hooks.ItemSaleStands. Off: true.
func (m *Market) ItemSaleStands(e botclient.MarketHandover, now time.Time) bool {
	if !m.on() {
		return true
	}
	offers := m.itemOffers(e.Item(), e.Town(), now)
	return slices.ContainsFunc(e.Crafters(), func(o int32) bool { return offers[o] >= int64(e.Price()) })
}

// ItemSaleOver is the end of the visit's posted sale of item, told by the trade: a sale of
// sold units leaves those fewer for the next post, a failed or dropped one (0) ends the
// visit's sales. It is the trade's Hooks.ItemSaleOver. Off: nothing.
func (m *Market) ItemSaleOver(item, sold int32) {
	if !m.on() {
		return
	}
	if sold <= 0 {
		m.items.over = true
		return
	}
	var spare int32
	for _, it := range m.d.World.Inventory.Items {
		if it.TemplateID == item && !it.Equipped {
			spare += it.Count
		}
	}
	m.items.sold, m.items.left = item, spare-sold
	delete(m.unclaimed, item)
}
