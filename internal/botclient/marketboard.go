package botclient

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

const (
	// handoverPostTTL bounds how long a recipe hand-over waits unclaimed
	// (docs/crafter-market.md 7.4, HandoverPost): the customer's supply trip
	// holds its return leg that long at most, then the post goes.
	handoverPostTTL = 5 * time.Minute
	// handoverClaimTTL bounds a claimed hand-over from its claim to its
	// end (7.4, the claim TTL): a claim, ready or done hand-over goes once
	// it passed, and the customer falls back to waiting in the warehouse.
	handoverClaimTTL = 10 * time.Minute
	// saleRosterTTL bounds a sale hand-over that names a workshop with no
	// listing in the town, one the roster names (7.5, #1005): long enough
	// for a workshop out hunting to cut its spell, walk or recall home
	// (its supply trip, supplyTripGap after its last at most) and reach
	// its town spell's sessions step. The customer holds in town that long
	// at most.
	saleRosterTTL = 20 * time.Minute
)

// marketBoard is the market board of a StoreRegistry (docs/crafter-market.md
// section 6): the listings of the bot stores, the customers' demand and the
// recipe hand-overs, in memory only (D53). StoreRegistry.mu owns it.
type marketBoard struct {
	// version moves on every change of what a read returns.
	version uint64
	// listings are the open stores' listings by registry claim.
	listings map[int]marketListing
	// demand is each customer's gear goal pieces, by its object id.
	demand    map[int32][]demandPiece
	handovers map[int]marketHandover
	// roster is each workshop's roster entry, by its object id (#1005).
	roster map[int32]rosterEntry
	nextID int
}

func newMarketBoard() marketBoard {
	return marketBoard{listings: make(map[int]marketListing), demand: make(map[int32][]demandPiece), handovers: make(map[int]marketHandover), roster: make(map[int32]rosterEntry)}
}

// marketListing is what one bot store lists: its kind, its owner, where it
// stands (the registry claim's town and place) and its rows, those of its
// kind. updated is when it last changed.
type marketListing struct {
	kind  storeKind
	owner int32
	name  string
	town  int
	at    Point
	sell  []marketSellRow
	buy   []marketBuyRow
	craft []marketCraftRow
	// createItem and maxMP are a workshop's crafter's Create Item level
	// and max MP, which bound what it can make for a customer; every
	// listing of a workshop carries createItem (a scroll sale reads it),
	// a manufacture listing maxMP too.
	createItem, maxMP int32
	updated           time.Time
}

// rosterEntry is a workshop's roster entry (#1005, docs/crafter-market.md
// 7.5), on the board apart from any store listing: the board town it is
// in or returns to, its Create Item level, the recipes of its book and
// the recipe scrolls, sorted, it buys on no sale (skip: one it carries or
// had its registration refused, buysScroll). A scroll sale names it with
// no store of it open.
type rosterEntry struct {
	owner      int32
	town       int
	createItem int32
	book       []int32
	skip       []int32
}

// same reports whether e and o name the same entry.
func (e *rosterEntry) same(o *rosterEntry) bool {
	return e.sameHead(o) && slices.Equal(e.book, o.book)
}

// sameHead reports whether e and o match but for their books.
func (e *rosterEntry) sameHead(o *rosterEntry) bool {
	return e.owner == o.owner && e.town == o.town && e.createItem == o.createItem && slices.Equal(e.skip, o.skip)
}

// bookIs reports whether e's book is the pages dwarven then common, with
// no copy of them.
func (e *rosterEntry) bookIs(dwarven, common []int32) bool {
	n := len(dwarven)
	return len(e.book) == n+len(common) && slices.Equal(e.book[:n], dwarven) && slices.Equal(e.book[n:], common)
}

// marketSellRow is a sell store's row: count units of item at price each.
type marketSellRow struct {
	item    int32
	enchant uint16
	count   int32
	price   int32
}

// marketBuyRow is a buy store's row: count units of item at price each,
// wanted of them still bought.
type marketBuyRow struct {
	item, count, price, wanted int32
}

// marketCraftRow is a workshop's row: recipe makes product for fee.
type marketCraftRow struct {
	recipe, product, fee int32
}

// sameRows reports whether l and o list the same store: everything but the
// update time.
func (l *marketListing) sameRows(o *marketListing) bool {
	return l.kind == o.kind && l.owner == o.owner && l.name == o.name && l.town == o.town && l.at == o.at &&
		slices.Equal(l.sell, o.sell) && slices.Equal(l.buy, o.buy) && slices.Equal(l.craft, o.craft) &&
		l.createItem == o.createItem && l.maxMP == o.maxMP
}

// clone is l with rows of its own.
func (l marketListing) clone() marketListing {
	l.sell, l.buy, l.craft = slices.Clone(l.sell), slices.Clone(l.buy), slices.Clone(l.craft)
	return l
}

// demandPiece is a gear goal piece of a customer: the most it pays for
// item, and the recipe that makes it (0 for none known).
type demandPiece struct {
	item   int32
	most   int64
	recipe int32
}

// marketDemand is a demand piece of customer.
type marketDemand struct {
	customer int32
	demandPiece
}

// handoverState is where a recipe hand-over stands (7.4).
type handoverState uint8

const (
	// handoverPosted: the customer posted it, no workshop claimed it.
	handoverPosted handoverState = iota
	// handoverClaimed: a workshop of the customer's town claimed it.
	handoverClaimed
	// handoverReady: the claiming workshop stands ready for the trade.
	handoverReady
	// handoverDone: the scroll changed hands.
	handoverDone
)

// marketHandover is a recipe hand-over: customer hands recipe's scroll to
// crafter (0 until claimed) in the registry town the customer posted it
// in. Only a workshop of crafters may claim it: those whose listing covers
// every other step of the customer's chain (handoverTarget, #831). It goes
// at expires: the post's end, or the claim's once claimed. crafters is
// never changed in place, so a view may share it. price is a sale
// hand-over's price (#903, scrollsale.go), the adena the crafter adds to
// the trade; 0 for a project's. rows are a crafting hand-over's items
// (#1020, postCraftHandover), recipe and price 0, never changed in place;
// nil for a recipe's.
type marketHandover struct {
	id                int
	customer, crafter int32
	recipe, price     int32
	town              int
	crafters          []int32
	rows              []buyRow
	state             handoverState
	expires           time.Time
	// at is where the crafter stood when it marked the hand-over ready
	// (readyHandover): its store place, which its listing named until the
	// claim ended the session. The customer walks there while the crafter
	// is out of its sight (#921).
	at Point
}

// marketView is a copy of the board at version: the listings by claim
// order, the demand by customer, the hand-overs by post order and the
// roster by owner.
type marketView struct {
	version   uint64
	listings  []marketListing
	demand    []marketDemand
	handovers []marketHandover
	roster    []rosterEntry
}

// publish sets the listing of the store holding claim at now, its town and
// place the claim's; it reports false when claim is not held. An unchanged
// listing keeps its update time and the version.
func (r *StoreRegistry) publish(claim int, l marketListing, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	place, ok := r.stores[claim]
	if !ok {
		return false
	}
	l.town, l.at = place.town, place.at
	if old, ok := r.board.listings[claim]; ok && old.sameRows(&l) {
		return true
	}
	l = l.clone()
	l.updated = now
	r.board.listings[claim] = l
	r.board.version++
	return true
}

// setDemand sets customer's demand to pieces, none removing it.
func (r *StoreRegistry) setDemand(customer int32, pieces []demandPiece) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, had := r.board.demand[customer]
	switch {
	case len(pieces) == 0 && !had, slices.Equal(old, pieces):
		return
	case len(pieces) == 0:
		delete(r.board.demand, customer)
	default:
		r.board.demand[customer] = slices.Clone(pieces)
	}
	r.board.version++
}

// setRoster sets owner's roster entry to e, nil removing it; an unchanged
// entry keeps the version.
func (r *StoreRegistry) setRoster(owner int32, e *rosterEntry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, had := r.board.roster[owner]
	if e == nil {
		if had {
			delete(r.board.roster, owner)
			r.board.version++
		}
		return
	}
	n := *e
	n.owner = owner
	if had && old.same(&n) {
		return
	}
	n.book, n.skip = slices.Clone(n.book), slices.Clone(n.skip)
	r.board.roster[owner] = n
	r.board.version++
}

// postHandover posts customer's hand-over of recipe in registry town at
// now, claimable by the workshops of crafters, for price adena (0 for a
// project's hand-over), and reports its id: the live one of the same
// customer and recipe when there is one, its crafters set while it is
// still unclaimed. The post waits handoverPostTTL.
func (r *StoreRegistry) postHandover(customer, recipe int32, town int, crafters []int32, price int32, now time.Time) int {
	return r.postHandoverFor(customer, recipe, town, crafters, price, handoverPostTTL, now)
}

// postHandoverFor is postHandover with a post that waits ttl: a sale
// naming a workshop out of the town waits saleRosterTTL (postScrollSale).
func (r *StoreRegistry) postHandoverFor(customer, recipe int32, town int, crafters []int32, price int32, ttl time.Duration, now time.Time) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(now)
	for id, h := range r.board.handovers {
		if h.customer == customer && h.recipe == recipe {
			if h.state == handoverPosted && !slices.Equal(h.crafters, crafters) {
				h.crafters = slices.Clone(crafters)
				r.board.handovers[id] = h
				r.board.version++
			}
			return id
		}
	}
	r.board.nextID++
	id := r.board.nextID
	r.board.handovers[id] = marketHandover{id: id, customer: customer, recipe: recipe, price: price, town: town, crafters: slices.Clone(crafters), state: handoverPosted, expires: now.Add(ttl)}
	r.board.version++
	return id
}

// postCraftHandover posts customer's crafting hand-over of item rows in
// registry town at now, price 0, claimable by crafter alone (#1020,
// partyloot.go), and reports its id: the customer's live unclaimed one when
// there is one, its rows and crafter set. The post waits handoverPostTTL.
func (r *StoreRegistry) postCraftHandover(customer, crafter int32, town int, rows []buyRow, now time.Time) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(now)
	for id, h := range r.board.handovers {
		if h.customer == customer && h.rows != nil && h.state == handoverPosted {
			h.crafters, h.rows, h.town = []int32{crafter}, slices.Clone(rows), town
			r.board.handovers[id] = h
			r.board.version++
			return id
		}
	}
	r.board.nextID++
	id := r.board.nextID
	r.board.handovers[id] = marketHandover{id: id, customer: customer, town: town, crafters: []int32{crafter}, rows: slices.Clone(rows), state: handoverPosted, expires: now.Add(handoverPostTTL)}
	r.board.version++
	return id
}

// claimHandover has crafter, in registry town, claim posted hand-over id at
// now, until handoverClaimTTL; false when it is gone, claimed already,
// posted in another town (docs/crafter-market.md 7.4: only a workshop of
// the customer's town claims) or crafter is not one the post names.
func (r *StoreRegistry) claimHandover(id int, crafter int32, town int, now time.Time) bool {
	return r.moveHandover(id, now, func(h *marketHandover) bool {
		if h.state != handoverPosted || crafter == 0 || h.town != town || !slices.Contains(h.crafters, crafter) {
			return false
		}
		h.state, h.crafter, h.expires = handoverClaimed, crafter, now.Add(handoverClaimTTL)
		return true
	})
}

// readyHandover marks hand-over id, which crafter claimed, ready at now,
// the crafter standing at at.
func (r *StoreRegistry) readyHandover(id int, crafter int32, at Point, now time.Time) bool {
	return r.moveHandover(id, now, func(h *marketHandover) bool {
		if h.state != handoverClaimed || h.crafter != crafter {
			return false
		}
		h.state, h.at = handoverReady, at
		return true
	})
}

// doneHandover marks ready hand-over id done at now, by its customer or
// its crafter. It stays until its claim's end.
func (r *StoreRegistry) doneHandover(id int, by int32, now time.Time) bool {
	return r.moveHandover(id, now, func(h *marketHandover) bool {
		if h.state != handoverReady || by != h.customer && by != h.crafter {
			return false
		}
		h.state = handoverDone
		return true
	})
}

// moveHandover applies step to live hand-over id at now; a step that
// applies moves the version.
func (r *StoreRegistry) moveHandover(id int, now time.Time, step func(*marketHandover) bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(now)
	h, ok := r.board.handovers[id]
	if !ok || !step(&h) {
		return false
	}
	r.board.handovers[id] = h
	r.board.version++
	return true
}

// leave takes bot off the board when it stops: its listings, its demand,
// its roster entry and every hand-over it is the customer or the crafter
// of. Its store places go back through release.
func (r *StoreRegistry) leave(bot int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b := &r.board
	n := len(b.listings) + len(b.demand) + len(b.handovers) + len(b.roster)
	maps.DeleteFunc(b.listings, func(_ int, l marketListing) bool { return l.owner == bot })
	delete(b.demand, bot)
	delete(b.roster, bot)
	maps.DeleteFunc(b.handovers, func(_ int, h marketHandover) bool { return h.customer == bot || h.crafter == bot })
	if len(b.listings)+len(b.demand)+len(b.handovers)+len(b.roster) != n {
		b.version++
	}
}

// boardVersion is the board's version at now.
func (r *StoreRegistry) boardVersion(now time.Time) uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(now)
	return r.board.version
}

// snapshot copies the board at now when its version moved from since: a
// brain keeps its view and passes its version, and copies only where a
// market, trip, target or hand-over decision runs.
func (r *StoreRegistry) snapshot(since uint64, now time.Time) (marketView, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(now)
	b := &r.board
	if b.version == since {
		return marketView{}, false
	}
	v := marketView{version: b.version}
	for _, claim := range slices.Sorted(maps.Keys(b.listings)) {
		v.listings = append(v.listings, b.listings[claim].clone())
	}
	for _, c := range slices.Sorted(maps.Keys(b.demand)) {
		for _, p := range b.demand[c] {
			v.demand = append(v.demand, marketDemand{customer: c, demandPiece: p})
		}
	}
	v.handovers = slices.SortedFunc(maps.Values(b.handovers), func(a, b marketHandover) int { return cmp.Compare(a.id, b.id) })
	for _, o := range slices.Sorted(maps.Keys(b.roster)) {
		// An entry's book and skip are never changed in place
		// (setRoster), so the view shares them.
		v.roster = append(v.roster, b.roster[o])
	}
	return v, true
}

// expireLocked drops the hand-overs whose post or claim ended by now.
// r.mu must be held.
func (r *StoreRegistry) expireLocked(now time.Time) {
	b := &r.board
	n := len(b.handovers)
	maps.DeleteFunc(b.handovers, func(_ int, h marketHandover) bool { return !now.Before(h.expires) })
	if len(b.handovers) != n {
		b.version++
	}
}

// unlistLocked drops claim's listing as its place goes back. r.mu must be
// held.
func (r *StoreRegistry) unlistLocked(claim int) {
	if _, ok := r.board.listings[claim]; ok {
		delete(r.board.listings, claim)
		r.board.version++
	}
}
