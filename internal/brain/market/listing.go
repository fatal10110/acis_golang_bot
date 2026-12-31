package market

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// listings is the listing cache of the sell stores the bot has read
// (docs/crafter-market.md section 7.1), the market price source of the gear plan. The
// brain's goroutine owns it.
type listings struct {
	// byOwner are the lists read, by owner object id.
	byOwner map[int32]storeListing
	// intake is what the last intake of the board was made of (boardListings), the zero value
	// once a listing was dropped since (endListing).
	intake boardIntake
	// faded are the templates whose last listing is gone, by template: its price, held
	// for MarketPolicy.ListingTTL after it went so a gear goal does not flip with a store
	// opening and closing.
	faded map[int32]fadedPrice
	// prices is the market price of each template (Price), from the listings, else
	// faded; items are its wearable templates no merchant sells (store-only),
	// ascending. Both are rebuilt, into new values, on every change: a reader that
	// holds one (the gear's plan cache compares it by value) never sees it move.
	prices map[int32]int64
	items  []int32
}

// storeListing is a sell store's list as the bot read it at read; board marks one taken
// from the market board (boardListings), which the board ends instead of ListingTTL.
type storeListing struct {
	rows  []listingRow
	read  time.Time
	board bool
}

// listingRow is a row of a read list: count of template item at enchant, at price each.
type listingRow struct {
	item, enchant, count int32
	price                int64
}

// boardIntake is what an intake of the board's sell listings reads (boardListings), beside the
// cache itself and what never changes (the travel map): the board's sell listings as of their last
// change, the bot, whose store is left out, and the cap of a row (marketCap). The zero value is no
// intake's, as a cap is above zero.
type boardIntake struct {
	sell    uint64
	self    int32
	maxOver int
}

// fadedPrice is the price of a template whose last listing is gone, held until until.
type fadedPrice struct {
	price int64
	until time.Time
}

// Listing caches store window e, read at now, as its owner's listing: the rows at or
// under their price cap (marketCap), each live for MarketPolicy.ListingTTL; the owner's
// earlier listing goes (endListing). A package store's list is not cached: it sells
// only whole. It is the listing arm of PrivateStoreListSell (the present readListing).
// Off: nothing.
func (m *Market) Listing(e botclient.PrivateStoreListSell, now time.Time) {
	if !m.on() {
		return
	}
	ttl := m.policy().ListingTTL
	if e.Packaged || ttl <= 0 || m.travel() == nil || m.policy().MaxOverReference <= 0 {
		return
	}
	k := &m.book
	m.endListing(e.OwnerID, now)
	var rows []listingRow
	for _, it := range e.Items {
		if it.Count < 1 || it.Price <= 0 {
			continue
		}
		if limit, ok := m.marketCap(it.TemplateID, it.ReferencePrice); ok && int64(it.Price) <= limit {
			rows = append(rows, listingRow{item: it.TemplateID, enchant: int32(it.Enchant), count: it.Count, price: int64(it.Price)})
		}
	}
	if len(rows) > 0 {
		if k.byOwner == nil {
			k.byOwner = make(map[int32]storeListing)
		}
		k.byOwner[e.OwnerID] = storeListing{rows: rows, read: now}
	}
	m.priceListings()
}

// ListingsTick ends the listings read ListingTTL ago or longer, but those of the board
// (boardListings ends them), and those whose owner, in sight, no longer runs a sell
// store, and forgets the faded prices whose hold is over. An owner out of sight keeps
// its listing until the TTL. It runs before the rules, every decision (the present
// listingsTick). Off: nothing.
func (m *Market) ListingsTick(now time.Time) {
	if !m.on() {
		return
	}
	k := &m.book
	if len(k.byOwner) == 0 && len(k.faded) == 0 {
		return
	}
	ttl := m.policy().ListingTTL
	changed := false
	for owner, l := range k.byOwner {
		o := m.d.World.Object(owner)
		if !l.board && now.Sub(l.read) >= ttl || o != nil && o.StoreType != botclient.StoreTypeSell {
			m.endListing(owner, now)
			changed = true
		}
	}
	for id, f := range k.faded {
		if !now.Before(f.until) {
			delete(k.faded, id)
			changed = true
		}
	}
	if changed {
		m.priceListings()
	}
}

// endListing drops owner's listing, if any, each template it listed holding its price
// for ListingTTL from now (the cheaper one where a hold runs already). The caller
// rebuilds the prices.
func (m *Market) endListing(owner int32, now time.Time) {
	k := &m.book
	// Every drop, and every list read in a store window, comes through here: the next intake
	// reads the board's listings again.
	k.intake = boardIntake{}
	l, ok := k.byOwner[owner]
	if !ok {
		return
	}
	delete(k.byOwner, owner)
	m.holdPrices(l.rows, now)
}

// holdPrices holds the price of each template rows list for ListingTTL from now (the
// cheaper one where a hold runs already): what a listing that goes leaves behind.
func (m *Market) holdPrices(rows []listingRow, now time.Time) {
	k := &m.book
	if k.faded == nil {
		k.faded = make(map[int32]fadedPrice)
	}
	until := now.Add(m.policy().ListingTTL)
	for _, r := range rows {
		p := r.price
		if f, ok := k.faded[r.item]; ok && now.Before(f.until) {
			p = min(p, f.price)
		}
		k.faded[r.item] = fadedPrice{price: p, until: until}
	}
}

// priceListings rebuilds the market prices and store-only items from the listings and
// faded prices, into new values.
func (m *Market) priceListings() {
	k := &m.book
	k.prices, k.items = nil, nil
	t := m.travel()
	if len(k.byOwner) == 0 && len(k.faded) == 0 || t == nil {
		return
	}
	k.prices = make(map[int32]int64)
	for _, l := range k.byOwner {
		for _, r := range l.rows {
			if p, ok := k.prices[r.item]; !ok || r.price < p {
				k.prices[r.item] = r.price
			}
		}
	}
	for id, f := range k.faded {
		if _, ok := k.prices[id]; !ok {
			k.prices[id] = f.price
		}
	}
	for id := range k.prices {
		if _, wearable := t.Gear()[id]; wearable && t.Cheapest()[id] <= 0 {
			k.items = append(k.items, id)
		}
	}
	slices.Sort(k.items)
}

// Price is the market price of one of item: its cheapest live listing within the
// market's cap, else the held price of its last listing gone less than ListingTTL ago;
// 0 for none (multisell's Hooks.MarketPrice). Off: 0.
func (m *Market) Price(item int32) int64 {
	if m == nil {
		return 0
	}
	return m.book.prices[item]
}

// Prices is the market price of every template listed (gear's and the shots' price
// hooks): a value rebuilt on each change, never written once returned, so a reader may
// compare it with an earlier one. Off: none.
func (m *Market) Prices() map[int32]int64 {
	if m == nil {
		return nil
	}
	return m.book.prices
}

// Listings are the prices and the wearable templates no merchant sells, ascending, of
// the listing cache (gear's Hooks.Listings): the values Prices and the store-only
// pieces. Off: none.
func (m *Market) Listings() (prices map[int32]int64, items []int32) {
	if m == nil {
		return nil, nil
	}
	return m.book.prices, m.book.items
}
