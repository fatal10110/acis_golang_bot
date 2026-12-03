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
	// wants are each workshop's wants (DH1, docs/demand-hunts.md), by its
	// object id; claims are the bots' claims on them, by bot and item.
	wants  map[int32][]wantPiece
	claims map[wantKey]wantClaim
	// nextGrade are each customer's next-grade pieces, projects each bot's
	// recipe project's drop-only ingredients and stock each workshop's
	// craft stock, by object id (DH3, docs/demand-hunts.md), sources each
	// customer's arrows, enchant scrolls and exchange crystals (DH8,
	// sourcePieces). Only the ledger reads them (ledgerInput): no brain's
	// view holds them, so a change of them moves no version.
	nextGrade map[int32][]gradePiece
	projects  map[int32][]wantPiece
	sources   map[int32][]wantPiece
	stock     map[int32][]stockCount
	nextID    int
}

func newMarketBoard() marketBoard {
	return marketBoard{
		listings: make(map[int]marketListing), demand: make(map[int32][]demandPiece), handovers: make(map[int]marketHandover), roster: make(map[int32]rosterEntry),
		wants: make(map[int32][]wantPiece), claims: make(map[wantKey]wantClaim),
		nextGrade: make(map[int32][]gradePiece), projects: make(map[int32][]wantPiece), sources: make(map[int32][]wantPiece), stock: make(map[int32][]stockCount),
	}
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
// item, and the recipe that makes it (0 for none known), units of it (1 for
// a piece, one craft's batch for shots, demandPieces). pays is most bounded
// by the adena the customer holds past its gear tier's floor (DH6): what a
// finder's customer sale asks of it and what a hunter is drawn by, 0 at the
// floor, the piece kept on the board all the same. Today's readers of most
// (workshopGear, crystalWorth, askedShot, the manufacture rows) never read
// pays.
type demandPiece struct {
	item       int32
	most, pays int64
	recipe     int32
	units      int32
}

// wantPiece is a workshop's want on the board (DH1,
// docs/demand-hunts.md): units of item at price adena a unit, a price its
// adena past its workshop tier's floor pays (salePays).
type wantPiece struct {
	item, units int32
	price       int64
}

// gradePiece is a piece of a customer's next grade (DH3,
// Brain.gradePieces): most is its reference price, pays most bounded by the
// adena the customer holds past its gear tier's floor.
type gradePiece struct {
	item       int32
	most, pays int64
}

// marketGrade is a next-grade piece of customer.
type marketGrade struct {
	customer int32
	gradePiece
}

// stockCount is count units of a craft item a workshop holds, carried or
// in its private warehouse (Brain.stockCounts).
type stockCount struct {
	item  int32
	count int64
}

// marketWant is a want of workshop owner.
type marketWant struct {
	owner int32
	wantPiece
}

// wantKey names a bot's claim on the want of an item.
type wantKey struct{ bot, item int32 }

// wantClaim is a bot's claim on the board's want of item (DH1): it hunts
// it, or found one (found) and takes it to the sale. It goes at expires
// unless renewed (claimWant); a view leaves expires out, so a renewal
// moves no version.
type wantClaim struct {
	bot, item int32
	found     bool
	expires   time.Time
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
// in. A customer sale (DH6, postItemSale) is one too, item set and recipe
// 0: customer is the bot that holds item and posts it, crafters the buyers
// that may claim it (the customers that demand item, the workshops that
// want it) and crafter the one that claimed it, which adds price in adena
// as a scroll sale's workshop does. Only a workshop of crafters may claim it: those whose listing covers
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
	item              int32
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
	// wants are the workshops' wants by owner, claims the claims on them
	// by item then bot, their expiry left out.
	wants  []marketWant
	claims []wantClaim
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

// setWants sets workshop owner's wants to pieces, none removing them (DH1);
// unchanged wants keep the version.
func (r *StoreRegistry) setWants(owner int32, pieces []wantPiece) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, had := r.board.wants[owner]
	switch {
	case len(pieces) == 0 && !had, slices.Equal(old, pieces):
		return
	case len(pieces) == 0:
		delete(r.board.wants, owner)
	default:
		r.board.wants[owner] = slices.Clone(pieces)
	}
	r.board.version++
}

// claimWant has bot claim the board's want of item at now until ttl from
// now, and reports whether it holds the claim: a claim it holds is renewed
// (found set when found), a hunting one taken only while the want has room
// (wantTotal.room), a found one whenever a workshop wants the item. A
// hunting claim it holds on an item no workshop wants any more ends: the
// bot stops holding a spot for it. A found claim keeps its renewal until
// its sale ends. A new claim, a claim turning found or ending moves the
// version.
func (r *StoreRegistry) claimWant(bot, item int32, found bool, ttl time.Duration, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(now)
	b, k := &r.board, wantKey{bot: bot, item: item}
	c, had := b.claims[k]
	switch t := b.wantTotal(item); {
	case had && !c.found && t.units <= 0:
		delete(b.claims, k)
		b.version++
		return false
	case had:
	case t.units <= 0 || !found && !t.room(bot):
		return false
	default:
		c = wantClaim{bot: bot, item: item}
	}
	moved := !had || found && !c.found
	c.found, c.expires = c.found || found, now.Add(ttl)
	b.claims[k] = c
	if moved {
		b.version++
	}
	return true
}

// releaseWant drops bot's claim on the want of item, if any.
func (r *StoreRegistry) releaseWant(bot, item int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := wantKey{bot: bot, item: item}
	if _, ok := r.board.claims[k]; ok {
		delete(r.board.claims, k)
		r.board.version++
	}
}

// releaseHunt drops bot's claim on the want of item while it is a hunting
// one: a found one stays for its sale.
func (r *StoreRegistry) releaseHunt(bot, item int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := wantKey{bot: bot, item: item}
	if c, ok := r.board.claims[k]; ok && !c.found {
		delete(r.board.claims, k)
		r.board.version++
	}
}

// wantTotal is the board's want of an item over its workshops (DH1) and,
// where it is hunted, its customers (DH6, huntTotals): the units they want,
// the highest price a unit any of them pays, and the bots that claim it,
// hunting or found.
type wantTotal struct {
	units          int32
	price          int64
	hunting, found []int32
}

// room reports whether bot may hunt the want: it claims it already, or
// fewer bots hunt it than twice the units no find covers yet.
func (t *wantTotal) room(bot int32) bool {
	if slices.Contains(t.hunting, bot) || slices.Contains(t.found, bot) {
		return true
	}
	return len(t.hunting) < 2*(int(t.units)-len(t.found))
}

// wantTotal is item's wantTotal on the board, its customers' demand pieces
// with a pays counted as huntTotals counts them: the bound of a claim on
// it. r.mu must be held.
func (b *marketBoard) wantTotal(item int32) wantTotal {
	var t wantTotal
	for _, ps := range b.wants {
		for _, p := range ps {
			if p.item == item {
				t.units += p.units
				t.price = max(t.price, p.price)
			}
		}
	}
	for _, ps := range b.demand {
		for _, p := range ps {
			if p.item == item && p.pays > 0 {
				t.units += p.units
				t.price = max(t.price, p.pays)
			}
		}
	}
	for _, c := range b.claims {
		switch {
		case c.item != item:
		case c.found:
			t.found = append(t.found, c.bot)
		default:
			t.hunting = append(t.hunting, c.bot)
		}
	}
	return t
}

// wantTotals are the view's wantTotal by item, each item a workshop wants.
func (v *marketView) wantTotals() map[int32]wantTotal {
	return v.totals(false)
}

// huntTotals are the view's wantTotal by item over the workshops' wants and
// the customers' demand pieces (DH6): a piece adds its units at its pays,
// one at pays 0 nothing, so it draws no hunter. What a hunter hunts
// (demandWants) and the bound of its claims (claimWant).
func (v *marketView) huntTotals() map[int32]wantTotal {
	return v.totals(true)
}

// totals are wantTotals, with the demand pieces with a pays for demand.
func (v *marketView) totals(demand bool) map[int32]wantTotal {
	out := make(map[int32]wantTotal)
	add := func(item, units int32, price int64) {
		t := out[item]
		t.units += units
		t.price = max(t.price, price)
		out[item] = t
	}
	for _, w := range v.wants {
		add(w.item, w.units, w.price)
	}
	for _, d := range v.demand {
		if demand && d.pays > 0 {
			add(d.item, d.units, d.pays)
		}
	}
	if len(out) == 0 {
		return nil
	}
	for _, c := range v.claims {
		t, ok := out[c.item]
		if !ok {
			continue
		}
		if c.found {
			t.found = append(t.found, c.bot)
		} else {
			t.hunting = append(t.hunting, c.bot)
		}
		out[c.item] = t
	}
	return out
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

// postItemSale posts holder's customer sale of one item in registry town
// at now (DH6, customersale.go), claimable by buyers at price adena, and
// reports its id: holder's live one of item when there is one, its buyers
// and price set while it is still unclaimed. The post waits ttl.
func (r *StoreRegistry) postItemSale(holder, item int32, town int, buyers []int32, price int32, ttl time.Duration, now time.Time) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(now)
	for id, h := range r.board.handovers {
		if h.customer == holder && h.item == item {
			if h.state == handoverPosted && (h.price != price || !slices.Equal(h.crafters, buyers)) {
				h.crafters, h.price = slices.Clone(buyers), price
				r.board.handovers[id] = h
				r.board.version++
			}
			return id
		}
	}
	r.board.nextID++
	id := r.board.nextID
	r.board.handovers[id] = marketHandover{id: id, customer: holder, item: item, price: price, town: town, crafters: slices.Clone(buyers), state: handoverPosted, expires: now.Add(ttl)}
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
// its roster entry, its wants, its want claims and every hand-over it is
// the customer or the crafter of. Its store places go back through release.
func (r *StoreRegistry) leave(bot int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b := &r.board
	n := len(b.listings) + len(b.demand) + len(b.handovers) + len(b.roster) + len(b.wants) + len(b.claims)
	maps.DeleteFunc(b.listings, func(_ int, l marketListing) bool { return l.owner == bot })
	delete(b.demand, bot)
	delete(b.roster, bot)
	delete(b.wants, bot)
	maps.DeleteFunc(b.handovers, func(_ int, h marketHandover) bool { return h.customer == bot || h.crafter == bot })
	maps.DeleteFunc(b.claims, func(k wantKey, _ wantClaim) bool { return k.bot == bot })
	delete(b.nextGrade, bot)
	delete(b.projects, bot)
	delete(b.sources, bot)
	delete(b.stock, bot)
	if len(b.listings)+len(b.demand)+len(b.handovers)+len(b.roster)+len(b.wants)+len(b.claims) != n {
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
	if r.board.version == since {
		return marketView{}, false
	}
	return r.viewLocked(), true
}

// viewLocked is a copy of the board. r.mu must be held.
func (r *StoreRegistry) viewLocked() marketView {
	b := &r.board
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
	for _, o := range slices.Sorted(maps.Keys(b.wants)) {
		for _, p := range b.wants[o] {
			v.wants = append(v.wants, marketWant{owner: o, wantPiece: p})
		}
	}
	for _, c := range b.claims {
		c.expires = time.Time{}
		v.claims = append(v.claims, c)
	}
	slices.SortFunc(v.claims, func(x, y wantClaim) int { return cmp.Or(cmp.Compare(x.item, y.item), cmp.Compare(x.bot, y.bot)) })
	return v
}

// ledgerInput copies the board at now as the ledger reads it: the view, the
// next-grade, project and source pieces by owner and the workshops'
// combined stock.
func (r *StoreRegistry) ledgerInput(now time.Time) ledgerInput {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(now)
	b := &r.board
	in := ledgerInput{marketView: r.viewLocked(), stock: make(map[int32]int64)}
	for _, c := range slices.Sorted(maps.Keys(b.nextGrade)) {
		for _, p := range b.nextGrade[c] {
			in.grade = append(in.grade, marketGrade{customer: c, gradePiece: p})
		}
	}
	for _, o := range slices.Sorted(maps.Keys(b.projects)) {
		for _, p := range b.projects[o] {
			in.projects = append(in.projects, marketWant{owner: o, wantPiece: p})
		}
	}
	for _, c := range slices.Sorted(maps.Keys(b.sources)) {
		for _, p := range b.sources[c] {
			in.sources = append(in.sources, marketWant{owner: c, wantPiece: p})
		}
	}
	for _, st := range b.stock {
		for _, c := range st {
			in.stock[c.item] += c.count
		}
	}
	return in
}

// setNextGrade sets customer's next-grade pieces, none removing them (DH3).
func (r *StoreRegistry) setNextGrade(customer int32, pieces []gradePiece) {
	r.mu.Lock()
	defer r.mu.Unlock()
	putPieces(r.board.nextGrade, customer, pieces)
}

// setProjects sets the drop-only ingredients of owner's recipe project,
// none removing them (DH3).
func (r *StoreRegistry) setProjects(owner int32, pieces []wantPiece) {
	r.mu.Lock()
	defer r.mu.Unlock()
	putPieces(r.board.projects, owner, pieces)
}

// setStock sets workshop owner's craft stock, none removing it (DH3).
func (r *StoreRegistry) setStock(owner int32, stock []stockCount) {
	r.mu.Lock()
	defer r.mu.Unlock()
	putPieces(r.board.stock, owner, stock)
}

// putPieces sets owner's pieces in m to a copy of pieces, none removing
// them. The registry's mu must be held.
func putPieces[T any](m map[int32][]T, owner int32, pieces []T) {
	if len(pieces) == 0 {
		delete(m, owner)
		return
	}
	m[owner] = slices.Clone(pieces)
}

// expireLocked drops the hand-overs whose post or claim ended by now, and
// the want claims not renewed in time. r.mu must be held.
func (r *StoreRegistry) expireLocked(now time.Time) {
	b := &r.board
	n := len(b.handovers) + len(b.claims)
	maps.DeleteFunc(b.handovers, func(_ int, h marketHandover) bool { return !now.Before(h.expires) })
	maps.DeleteFunc(b.claims, func(_ wantKey, c wantClaim) bool { return !now.Before(c.expires) })
	if len(b.handovers)+len(b.claims) != n {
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
