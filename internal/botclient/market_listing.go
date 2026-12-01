package botclient

import (
	"slices"
	"time"
)

// marketBook is the listing cache of the sell stores the bot has read
// (docs/crafter-market.md section 7.1), the market price source of the
// gear plan. It is owned by the brain goroutine.
type marketBook struct {
	// listings are the lists read, by owner object id.
	listings map[int32]storeListing
	// faded are the templates whose last listing is gone, by template:
	// its price, held for MarketPolicy.ListingTTL after it went so a gear
	// goal does not flip with a store opening and closing.
	faded map[int32]fadedPrice
	// prices is the market price of each template (marketPrice), from the
	// listings, else faded; items are its wearable templates no merchant
	// sells (storeOnly), ascending. Both are rebuilt on every change.
	prices map[int32]int64
	items  []int32
	// nextPeek is when the bot may peek again (MarketPolicy.PeekGap).
	nextPeek time.Time
}

// storeListing is a sell store's list as the bot read it at read; board
// marks one taken from the market board (boardListings), which the board
// ends instead of ListingTTL.
type storeListing struct {
	rows  []listingRow
	read  time.Time
	board bool
}

// listingRow is a row of a read list: count of template item at enchant,
// at price each.
type listingRow struct {
	item, enchant, count int32
	price                int64
}

// fadedPrice is the price of a template whose last listing is gone, held
// until until.
type fadedPrice struct {
	price int64
	until time.Time
}

// readListing caches store window l, read at now, as its owner's listing:
// the rows at or under their price cap (marketCap), each live for
// MarketPolicy.ListingTTL; the owner's earlier listing goes (endListing).
// A package store's list is not cached: it sells only whole.
func (b *Brain) readListing(l PrivateStoreListSell, now time.Time) {
	ttl := b.persona.Market.ListingTTL
	if l.Packaged || ttl <= 0 || b.cfg.Travel == nil || b.persona.Market.MaxOverReference <= 0 {
		return
	}
	k := &b.listings
	b.endListing(l.OwnerID, now)
	var rows []listingRow
	for _, it := range l.Items {
		if it.Count < 1 || it.Price <= 0 {
			continue
		}
		if limit, ok := b.marketCap(it.TemplateID, it.ReferencePrice); ok && int64(it.Price) <= limit {
			rows = append(rows, listingRow{item: it.TemplateID, enchant: int32(it.Enchant), count: it.Count, price: int64(it.Price)})
		}
	}
	if len(rows) > 0 {
		if k.listings == nil {
			k.listings = make(map[int32]storeListing)
		}
		k.listings[l.OwnerID] = storeListing{rows: rows, read: now}
	}
	b.priceListings()
}

// listingsTick ends the listings read ListingTTL ago or longer, but those
// of the board (boardListings ends them), and those whose owner, in sight,
// no longer runs a sell store, and forgets the faded prices whose hold is
// over. An owner out of sight keeps its listing until the TTL.
func (b *Brain) listingsTick(now time.Time) {
	k := &b.listings
	if len(k.listings) == 0 && len(k.faded) == 0 {
		return
	}
	ttl := b.persona.Market.ListingTTL
	changed := false
	for owner, l := range k.listings {
		o := b.world.object(owner)
		if !l.board && now.Sub(l.read) >= ttl || o != nil && o.StoreType != storeTypeSell {
			b.endListing(owner, now)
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
		b.priceListings()
	}
}

// endListing drops owner's listing, if any, each template it listed
// holding its price for ListingTTL from now (the cheaper one where a hold
// runs already). The caller rebuilds the prices.
func (b *Brain) endListing(owner int32, now time.Time) {
	k := &b.listings
	l, ok := k.listings[owner]
	if !ok {
		return
	}
	delete(k.listings, owner)
	if k.faded == nil {
		k.faded = make(map[int32]fadedPrice)
	}
	until := now.Add(b.persona.Market.ListingTTL)
	for _, r := range l.rows {
		p := r.price
		if f, ok := k.faded[r.item]; ok && now.Before(f.until) {
			p = min(p, f.price)
		}
		k.faded[r.item] = fadedPrice{price: p, until: until}
	}
}

// priceListings rebuilds the market prices and store-only items from the
// listings and faded prices.
func (b *Brain) priceListings() {
	k := &b.listings
	k.prices, k.items = nil, nil
	if len(k.listings) == 0 && len(k.faded) == 0 || b.cfg.Travel == nil {
		return
	}
	k.prices = make(map[int32]int64)
	for _, l := range k.listings {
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
		if _, wearable := b.cfg.Travel.gear[id]; wearable && b.cfg.Travel.cheapest[id] <= 0 {
			k.items = append(k.items, id)
		}
	}
	slices.Sort(k.items)
}

// marketPrice is the market price of one of item: its cheapest live
// listing within marketCap, else the held price of its last listing gone
// less than ListingTTL ago; 0 for none.
func (b *Brain) marketPrice(item int32) int64 { return b.listings.prices[item] }

// piecePrice is the price of one of gear template id (pieceCost); 0 when
// it is unpriced.
func (b *Brain) piecePrice(id int32) int64 {
	p, _ := b.pieceCost(id)
	return p
}

// pieceCost is the price of one of gear template id: the merchants'
// cheapest base price, else the lower of its market price and the price of
// its cheapest priced exchange row (exchangeOffer, docs/multisell.md
// section 3): the adena the row still takes and the carried crystals'
// opportunity cost. ok is false when nothing prices it.
func (b *Brain) pieceCost(id int32) (int64, bool) {
	if p := b.cfg.Travel.cheapest[id]; p > 0 {
		return int64(p), true
	}
	market := b.marketPrice(id)
	if o, ok := b.exchangeOffer(id); ok && (market <= 0 || o.cost <= market) {
		return o.cost, true
	}
	return market, market > 0
}

// pieceSpend is the adena one of gear template id still takes (pieceCost
// without the carried crystals' opportunity cost): what an affordability
// test weighs against the adena.
func (b *Brain) pieceSpend(id int32) (int64, bool) {
	if b.cfg.Travel.cheapest[id] <= 0 && b.viaExchange(id) {
		o, _ := b.exchangeOffer(id)
		return o.spend, true
	}
	return b.pieceCost(id)
}

// storeOnly reports whether gear template id is priced by the stores
// alone: no merchant sells it.
func (b *Brain) storeOnly(id int32) bool { return b.cfg.Travel.cheapest[id] <= 0 }

// planPieces are the gear templates the gear plan ranks: the ones
// merchants sell (shopGear), then the store-only ones listed (items),
// then the pieces the exchange lists make that no merchant sells nor store
// lists: for a class wielding duals (dualsOn) the dual swords of list 1001
// (dualGear), and the luxury lists' (luxuryGear).
func (b *Brain) planPieces() []int32 {
	m, items := b.cfg.Travel, b.listings.items
	var made []int32
	if b.dualsOn() {
		made = slices.Clone(m.dualGear)
	}
	made = slices.DeleteFunc(append(made, m.luxuryGear...), func(id int32) bool {
		return m.cheapest[id] > 0 || slices.Contains(items, id)
	})
	if len(items) == 0 && len(made) == 0 {
		return m.shopGear
	}
	return slices.Concat(m.shopGear, items, made)
}

// shopPlan is gearPlan kept to what merchants sell, the plan the shop
// errand and the supply trip read: no store-only piece, and no piece of a
// planned set with one, which the market errand buys first; merchant
// pieces of the other slots go on, and a piece got at an exchange list
// (viaExchange), whose gear ingredients merchants sell (exchangeWants).
func (b *Brain) shopPlan() (ids, set []int32) {
	ids, set = b.gearPlan()
	if len(b.listings.items) == 0 {
		return ids, set
	}
	mixed := slices.ContainsFunc(set, b.storeOnly)
	ids = slices.DeleteFunc(slices.Clone(ids), func(id int32) bool {
		return b.storeOnly(id) && !b.viaExchange(id) || mixed && slices.Contains(set, id)
	})
	if mixed {
		set = nil
	}
	return ids, set
}

// shopGoal is gearGoal of shopPlan: the merchant upgrade a supply trip
// fetches (gearPaid).
func (b *Brain) shopGoal() []int32 {
	ids, set := b.shopPlan()
	switch {
	case len(ids) == 0:
		return nil
	case slices.Contains(set, ids[0]):
		return set
	}
	return ids[:1]
}
