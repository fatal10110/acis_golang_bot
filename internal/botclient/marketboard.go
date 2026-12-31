package botclient

import (
	"cmp"
	"maps"
	"slices"
	"sync"
	"time"
)

const (
	// HandoverPostTTL bounds how long a recipe hand-over waits unclaimed
	// (docs/crafter-market.md 7.4, HandoverPost): the customer's supply trip
	// holds its return leg that long at most, then the post goes.
	HandoverPostTTL = 5 * time.Minute
	// handoverClaimTTL bounds a claimed hand-over from its claim to its
	// end (7.4, the claim TTL): a claim, ready or done hand-over goes once
	// it passed, and the customer falls back to waiting in the warehouse.
	handoverClaimTTL = 10 * time.Minute
	// SaleRosterTTL bounds a sale hand-over that names a workshop with no
	// listing in the town, one the roster names (7.5, #1005): long enough
	// for a workshop out hunting to cut its spell, walk or recall home
	// (its supply trip, supplyTripGap after its last at most) and reach
	// its town spell's sessions step. The customer holds in town that long
	// at most.
	SaleRosterTTL = 20 * time.Minute
)

// marketBoard is the market board of a StoreRegistry (docs/crafter-market.md
// section 6): the listings of the bot stores, the customers' demand and the
// recipe hand-overs, in memory only (D53). StoreRegistry.mu owns it.
//
// A value held in the maps is replaced, never changed in place: a writer
// puts a new entry (its slices cloned) and a reader that copied the map
// under mu reads the entries and the slices in them without it
// (viewAndUnlock).
type marketBoard struct {
	// version moves on every change of what a read returns.
	version uint64
	// sellVersion is the version of the last change of a sell store's
	// listing, published, replaced or gone (#1613).
	sellVersion uint64
	// listings are the open stores' listings by registry claim.
	listings map[int]MarketListing
	// demand is each customer's gear goal pieces, by its object id.
	demand    map[int32][]DemandPiece
	handovers map[int]MarketHandover
	// roster is each workshop's roster entry, by its object id (#1005).
	roster map[int32]RosterEntry
	// wants are each workshop's wants (DH1, docs/demand-hunts.md), by its
	// object id; claims are the bots' claims on them, by bot and item.
	wants  map[int32][]WantPiece
	claims map[wantKey]wantClaim
	// nextGrade are each customer's next-grade pieces, projects each bot's
	// recipe project's drop-only ingredients and stock each workshop's
	// craft stock, by object id (DH3, docs/demand-hunts.md), sources each
	// customer's arrows, enchant scrolls and exchange crystals (DH8,
	// sourcePieces). Only the ledger reads them (ledgerInput): no brain's
	// view holds them, so a change of them moves no version.
	nextGrade map[int32][]GradePiece
	projects  map[int32][]WantPiece
	sources   map[int32][]WantPiece
	stock     map[int32][]StockCount
	nextID    int
	// view is the board's view at its version, built once per version
	// (viewAndUnlock) and shared read-only; nil before the first read. It
	// may be older than version: the next read builds the one after it.
	view *MarketView
	// building is the build of a view in flight, outside the lock, nil
	// when none; a reader of its version waits for it.
	building *viewBuild
	// nextExpiry is no later than the first end of a hand-over or claim
	// held (expireLocked); it may be earlier, after a release or Leave, and
	// is zero while no end was written since the last scan found none.
	// Every write of an end lowers it (putHandover, putClaim).
	nextExpiry time.Time
}

// viewBuild is a view being built outside the lock: view is set before done
// is closed.
type viewBuild struct {
	version uint64
	done    chan struct{}
	view    *MarketView
}

func newMarketBoard() marketBoard {
	return marketBoard{
		listings: make(map[int]MarketListing), demand: make(map[int32][]DemandPiece), handovers: make(map[int]MarketHandover), roster: make(map[int32]RosterEntry),
		wants: make(map[int32][]WantPiece), claims: make(map[wantKey]wantClaim),
		nextGrade: make(map[int32][]GradePiece), projects: make(map[int32][]WantPiece), sources: make(map[int32][]WantPiece), stock: make(map[int32][]StockCount),
	}
}

// MarketListing is what one bot store lists: its kind, its owner, where it
// stands (the registry claim's town and place) and its rows, those of its
// kind. updated is when it last changed.
type MarketListing struct {
	kind  storeKind
	owner int32
	name  string
	town  int
	at    Point
	sell  []MarketSellRow
	buy   []MarketBuyRow
	craft []MarketCraftRow
	// createItem and maxMP are a workshop's crafter's Create Item level
	// and max MP, which bound what it can make for a customer; every
	// listing of a workshop carries createItem (a scroll sale reads it),
	// a manufacture listing maxMP too.
	createItem, maxMP int32
	updated           time.Time
}

// RosterEntry is a workshop's roster entry (#1005, docs/crafter-market.md
// 7.5), on the board apart from any store listing: the board town it is
// in or returns to, its Create Item level, the recipes of its book and
// the recipe scrolls, sorted, it buys on no sale (skip: one it carries or
// had its registration refused, buysScroll). A scroll sale names it with
// no store of it open. readsDrive is set by a workshop that reads the
// recipe drive's board (the new brain's), which the drive counts as an asker.
type RosterEntry struct {
	owner      int32
	town       int
	createItem int32
	book       []int32
	skip       []int32
	readsDrive bool
}

// same reports whether e and o name the same entry.
func (e *RosterEntry) same(o *RosterEntry) bool {
	return e.SameHead(o) && slices.Equal(e.book, o.book)
}

// SameHead reports whether e and o match but for their books.
func (e *RosterEntry) SameHead(o *RosterEntry) bool {
	return e.owner == o.owner && e.town == o.town && e.createItem == o.createItem && e.readsDrive == o.readsDrive && slices.Equal(e.skip, o.skip)
}

// BookIs reports whether e's book is the pages dwarven then common, with
// no copy of them.
func (e *RosterEntry) BookIs(dwarven, common []int32) bool {
	n := len(dwarven)
	return len(e.book) == n+len(common) && slices.Equal(e.book[:n], dwarven) && slices.Equal(e.book[n:], common)
}

// MarketSellRow is a sell store's row: count units of item at price each.
type MarketSellRow struct {
	item    int32
	enchant uint16
	count   int32
	price   int32
}

// MarketBuyRow is a buy store's row: count units of item at price each,
// wanted of them still bought.
type MarketBuyRow struct {
	item, count, price, wanted int32
}

// MarketCraftRow is a workshop's row: recipe makes product for fee.
type MarketCraftRow struct {
	recipe, product, fee int32
}

// sameRows reports whether l and o list the same store: everything but the
// update time.
func (l *MarketListing) sameRows(o *MarketListing) bool {
	return l.kind == o.kind && l.owner == o.owner && l.name == o.name && l.town == o.town && l.at == o.at &&
		slices.Equal(l.sell, o.sell) && slices.Equal(l.buy, o.buy) && slices.Equal(l.craft, o.craft) &&
		l.createItem == o.createItem && l.maxMP == o.maxMP
}

// clone is l with rows of its own.
func (l MarketListing) clone() MarketListing {
	l.sell, l.buy, l.craft = slices.Clone(l.sell), slices.Clone(l.buy), slices.Clone(l.craft)
	return l
}

// DemandPiece is a gear goal piece of a customer: the most it pays for
// item, and the recipe that makes it (0 for none known), units of it (1 for
// a piece, one craft's batch for shots, demandPieces). pays is most bounded
// by the adena the customer holds past its gear tier's floor (DH6): what a
// finder's customer sale asks of it and what a hunter is drawn by, 0 at the
// floor, the piece kept on the board all the same. Today's readers of most
// (workshopGear, crystalWorth, askedShot, the manufacture rows) never read
// pays. stocked is set by the new brain for a customer that carries its units
// already: a customer sale does not name it, and every other reader, the ledger
// and the hunt totals too, reads the piece as before.
type DemandPiece struct {
	item       int32
	most, pays int64
	recipe     int32
	units      int32
	stocked    bool
}

// WantPiece is a workshop's want on the board (DH1,
// docs/demand-hunts.md): units of item at price adena a unit, a price its
// adena past its workshop tier's floor pays (salePays). full is set by the new
// brain for a workshop whose load takes not one unit of the item: a customer
// sale does not name it, and every other reader, the hunt totals too, reads the
// want as before.
type WantPiece struct {
	item, units int32
	price       int64
	full        bool
}

// GradePiece is a piece of a customer's next grade (DH3,
// Brain.gradePieces): most is its reference price, pays most bounded by the
// adena the customer holds past its gear tier's floor.
type GradePiece struct {
	item       int32
	most, pays int64
}

// marketGrade is a next-grade piece of customer.
type marketGrade struct {
	customer int32
	GradePiece
}

// StockCount is count units of a craft item a workshop holds, carried or
// in its private warehouse (Brain.stockCounts).
type StockCount struct {
	item  int32
	count int64
}

// marketWant is a want of workshop owner.
type marketWant struct {
	owner int32
	WantPiece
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

// MarketDemand is a demand piece of customer.
type MarketDemand struct {
	customer int32
	DemandPiece
}

// handoverState is where a recipe hand-over stands (7.4).
type handoverState uint8

const (
	// HandoverPosted: the customer posted it, no workshop claimed it.
	HandoverPosted handoverState = iota
	// HandoverClaimed: a workshop of the customer's town claimed it.
	HandoverClaimed
	// HandoverReady: the claiming workshop stands ready for the trade.
	HandoverReady
	// HandoverDone: the scroll changed hands.
	HandoverDone
)

// MarketHandover is a recipe hand-over: customer hands recipe's scroll to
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
type MarketHandover struct {
	id                int
	customer, crafter int32
	recipe, price     int32
	item              int32
	town              int
	crafters          []int32
	rows              []buyRow
	state             handoverState
	expires           time.Time
	// count is the units of item a customer sale hands in its one trade
	// (#1595): the most the holder offers while posted, what the claimer
	// takes once claimed; 0 for one unit.
	count int32
	// at is where the crafter stood when it marked the hand-over ready
	// (readyHandover): its store place, which its listing named until the
	// claim ended the session. The customer walks there while the crafter
	// is out of its sight (#921).
	at Point
}

// MarketView is a copy of the board at version: the listings by claim
// order, the demand by customer, the hand-overs by post order and the
// roster by owner. The registry builds one per version and every reader of
// that version shares its slices and the slices inside them: a reader never
// changes them. The view's own slices have no spare capacity, so an append
// to one copies; the slices inside them (book, skip, crafters, rows, sell,
// buy, craft) may have, so a reader clones one before it appends.
type MarketView struct {
	version uint64
	// sellVersion is the version of the last change of a sell store's
	// listing, and wantOwners the owners of each wanted item, in the order
	// of wants (wantOwners), both as of version (#1613).
	sellVersion uint64
	wantOwners  map[int32][]int32
	listings    []MarketListing
	demand      []MarketDemand
	handovers   []MarketHandover
	roster      []RosterEntry
	// wants are the workshops' wants by owner, claims the claims on them
	// by item then bot, their expiry left out.
	wants  []marketWant
	claims []wantClaim
	// hunt keeps HuntTotals once worked out, shared by every copy of the
	// view; nil for a view that was not built.
	hunt *huntMemo
}

// huntMemo is a view's HuntTotals, built on the first call: every bot that
// reads the view reads the same map (#1733).
type huntMemo struct {
	once   sync.Once
	totals map[int32]wantTotal
}

// Publish sets the listing of the store holding claim at now, its town and
// place the claim's; it reports false when claim is not held. An unchanged
// listing keeps its update time and the version.
func (r *StoreRegistry) Publish(claim int, l MarketListing, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	place, ok := r.stores[claim]
	if !ok {
		return false
	}
	l.town, l.at = place.town, place.at
	old, listed := r.board.listings[claim]
	if listed && old.sameRows(&l) {
		return true
	}
	l = l.clone()
	l.updated = now
	r.board.listings[claim] = l
	r.board.version++
	if l.kind == StoreKindSell || listed && old.kind == StoreKindSell {
		r.board.sellVersion = r.board.version
	}
	return true
}

// SetDemand sets customer's demand to pieces, none removing it.
func (r *StoreRegistry) SetDemand(customer int32, pieces []DemandPiece) {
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

// SetRoster sets owner's roster entry to e, nil removing it; an unchanged
// entry keeps the version.
func (r *StoreRegistry) SetRoster(owner int32, e *RosterEntry) {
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

// SetWants sets workshop owner's wants to pieces, none removing them (DH1);
// unchanged wants keep the version.
func (r *StoreRegistry) SetWants(owner int32, pieces []WantPiece) {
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

// ClaimWant has bot claim the board's want of item at now until ttl from
// now, and reports whether it holds the claim: a claim it holds is renewed
// (found set when found), a hunting one taken only while the want has room
// (wantTotal.room), a found one whenever a workshop wants the item. A
// hunting claim it holds on an item no workshop wants any more ends: the
// bot stops holding a spot for it. A found claim keeps its renewal until
// its sale ends. A new claim, a claim turning found or ending moves the
// version.
func (r *StoreRegistry) ClaimWant(bot, item int32, found bool, ttl time.Duration, now time.Time) bool {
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
	case t.units <= 0 || !found && !t.Room(bot):
		return false
	default:
		c = wantClaim{bot: bot, item: item}
	}
	moved := !had || found && !c.found
	c.found, c.expires = c.found || found, now.Add(ttl)
	b.putClaim(k, c)
	if moved {
		b.version++
	}
	return true
}

// ReleaseWant drops bot's claim on the want of item, if any.
func (r *StoreRegistry) ReleaseWant(bot, item int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := wantKey{bot: bot, item: item}
	if _, ok := r.board.claims[k]; ok {
		delete(r.board.claims, k)
		r.board.version++
	}
}

// ReleaseHunt drops bot's claim on the want of item while it is a hunting
// one: a found one stays for its sale.
func (r *StoreRegistry) ReleaseHunt(bot, item int32) {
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
	units int32
	// over is the units of the workshops' wants past one a want: what a
	// hunter's room leaves out for an item taken one unit a workshop
	// (#1595). Only a view's totals count it.
	over           int32
	price          int64
	hunting, found []int32
}

// Room reports whether bot may hunt the want: it claims it already, or
// fewer bots hunt it than twice the units no find covers yet.
func (t *wantTotal) Room(bot int32) bool {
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
func (v *MarketView) wantTotals() map[int32]wantTotal {
	return v.totals(false)
}

// HuntTotals are the view's wantTotal by item over the workshops' wants and
// the customers' demand pieces (DH6): a piece adds its units at its pays,
// one at pays 0 nothing, so it draws no hunter. What a hunter hunts
// (demandWants) and the bound of its claims (claimWant). Built once for a view
// and shared by its readers: the map and the claimers' slices are read only.
func (v *MarketView) HuntTotals() map[int32]wantTotal {
	m := v.hunt
	if m == nil {
		return v.totals(true)
	}
	m.once.Do(func() {
		m.totals = v.totals(true)
		for item, t := range m.totals {
			t.hunting, t.found = slices.Clip(t.hunting), slices.Clip(t.found)
			m.totals[item] = t
		}
	})
	return m.totals
}

// totals are wantTotals, with the demand pieces with a pays for demand.
func (v *MarketView) totals(demand bool) map[int32]wantTotal {
	out := make(map[int32]wantTotal)
	add := func(item, units, over int32, price int64) {
		t := out[item]
		t.units += units
		t.over += over
		t.price = max(t.price, price)
		out[item] = t
	}
	for _, w := range v.wants {
		add(w.item, w.units, w.units-1, w.price)
	}
	for _, d := range v.demand {
		if demand && d.pays > 0 {
			add(d.item, d.units, 0, d.pays)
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

// PostHandover posts customer's hand-over of recipe in registry town at
// now, claimable by the workshops of crafters, for price adena (0 for a
// project's hand-over), and reports its id: the live one of the same
// customer and recipe when there is one, its crafters set while it is
// still unclaimed. The post waits handoverPostTTL.
func (r *StoreRegistry) PostHandover(customer, recipe int32, town int, crafters []int32, price int32, now time.Time) int {
	return r.PostHandoverFor(customer, recipe, town, crafters, price, HandoverPostTTL, now)
}

// PostHandoverFor is postHandover with a post that waits ttl: a sale
// naming a workshop out of the town waits saleRosterTTL (postScrollSale).
func (r *StoreRegistry) PostHandoverFor(customer, recipe int32, town int, crafters []int32, price int32, ttl time.Duration, now time.Time) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(now)
	for id, h := range r.board.handovers {
		if h.customer == customer && h.recipe == recipe {
			if h.state == HandoverPosted && !slices.Equal(h.crafters, crafters) {
				h.crafters = slices.Clone(crafters)
				r.board.putHandover(id, h)
				r.board.version++
			}
			return id
		}
	}
	r.board.nextID++
	id := r.board.nextID
	r.board.putHandover(id, MarketHandover{id: id, customer: customer, recipe: recipe, price: price, town: town, crafters: slices.Clone(crafters), state: HandoverPosted, expires: now.Add(ttl)})
	r.board.version++
	return id
}

// PostCraftHandover posts customer's crafting hand-over of item rows in
// registry town at now, price 0, claimable by crafter alone (#1020,
// partyloot.go), and reports its id: the customer's live unclaimed one when
// there is one, its rows and crafter set. The post waits handoverPostTTL.
func (r *StoreRegistry) PostCraftHandover(customer, crafter int32, town int, rows []buyRow, now time.Time) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(now)
	for id, h := range r.board.handovers {
		if h.customer == customer && h.rows != nil && h.state == HandoverPosted {
			h.crafters, h.rows, h.town = []int32{crafter}, slices.Clone(rows), town
			r.board.putHandover(id, h)
			r.board.version++
			return id
		}
	}
	r.board.nextID++
	id := r.board.nextID
	r.board.putHandover(id, MarketHandover{id: id, customer: customer, town: town, crafters: []int32{crafter}, rows: slices.Clone(rows), state: HandoverPosted, expires: now.Add(HandoverPostTTL)})
	r.board.version++
	return id
}

// PostItemSale posts holder's customer sale of one item in registry town
// at now (DH6, customersale.go), claimable by buyers at price adena, and
// reports its id: holder's live one of item when there is one, its buyers
// and price set while it is still unclaimed. A done one is a sale that is
// over, not holder's live one: the post is a new entry beside it (#1669).
// The post waits ttl.
func (r *StoreRegistry) PostItemSale(holder, item int32, town int, buyers []int32, price int32, ttl time.Duration, now time.Time) int {
	return r.PostItemSaleUnits(holder, item, town, buyers, price, 1, ttl, now)
}

// PostItemSaleUnits is PostItemSale of up to count units, price adena a
// unit (#1595). A claimer says how many it takes (ClaimHandoverUnits);
// ClaimHandover takes one.
func (r *StoreRegistry) PostItemSaleUnits(holder, item int32, town int, buyers []int32, price, count int32, ttl time.Duration, now time.Time) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(now)
	for id, h := range r.board.handovers {
		if h.customer == holder && h.item == item && h.state != HandoverDone {
			if h.state == HandoverPosted && (h.price != price || h.count != count || !slices.Equal(h.crafters, buyers)) {
				h.crafters, h.price, h.count = slices.Clone(buyers), price, count
				r.board.putHandover(id, h)
				r.board.version++
			}
			return id
		}
	}
	r.board.nextID++
	id := r.board.nextID
	r.board.putHandover(id, MarketHandover{id: id, customer: holder, item: item, price: price, count: count, town: town, crafters: slices.Clone(buyers), state: HandoverPosted, expires: now.Add(ttl)})
	r.board.version++
	return id
}

// ClaimHandover has crafter, in registry town, claim posted hand-over id at
// now, until handoverClaimTTL; false when it is gone, claimed already,
// posted in another town (docs/crafter-market.md 7.4: only a workshop of
// the customer's town claims) or crafter is not one the post names. A
// customer sale claimed so hands one unit.
func (r *StoreRegistry) ClaimHandover(id int, crafter int32, town int, now time.Time) bool {
	_, ok := r.ClaimHandoverUnits(id, crafter, town, 1, now)
	return ok
}

// ClaimHandoverUnits is ClaimHandover of a customer sale's claimer that
// takes units of the post (#1595): it reports the units the claim hands,
// units bounded by the post's count and at least one.
func (r *StoreRegistry) ClaimHandoverUnits(id int, crafter int32, town int, units int32, now time.Time) (int32, bool) {
	var got int32
	ok := r.moveHandover(id, now, func(h *MarketHandover) bool {
		if h.state != HandoverPosted || crafter == 0 || h.town != town || !slices.Contains(h.crafters, crafter) {
			return false
		}
		got = 1
		if h.item != 0 {
			got = max(min(units, h.count), 1)
			h.count = got
		}
		h.state, h.crafter, h.expires = HandoverClaimed, crafter, now.Add(handoverClaimTTL)
		return true
	})
	return got, ok
}

// ReadyHandover marks hand-over id, which crafter claimed, ready at now,
// the crafter standing at at.
func (r *StoreRegistry) ReadyHandover(id int, crafter int32, at Point, now time.Time) bool {
	return r.moveHandover(id, now, func(h *MarketHandover) bool {
		if h.state != HandoverClaimed || h.crafter != crafter {
			return false
		}
		h.state, h.at = HandoverReady, at
		return true
	})
}

// DoneHandover marks ready hand-over id done at now, by its customer or
// its crafter. It stays until its claim's end.
func (r *StoreRegistry) DoneHandover(id int, by int32, now time.Time) bool {
	return r.moveHandover(id, now, func(h *MarketHandover) bool {
		if h.state != HandoverReady || by != h.customer && by != h.crafter {
			return false
		}
		h.state = HandoverDone
		return true
	})
}

// ReleaseHandover takes hand-over id off the board for by, its customer or
// the crafter that claimed it, and reports whether it did: the side that
// releases ends it, and the other learns at its next read of the board
// (#1658). A done hand-over stays to its claim's end.
func (r *StoreRegistry) ReleaseHandover(id int, by int32) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	h, ok := r.board.handovers[id]
	if !ok || by == 0 || by != h.customer && by != h.crafter || h.state == HandoverDone {
		return false
	}
	delete(r.board.handovers, id)
	r.board.version++
	return true
}

// moveHandover applies step to live hand-over id at now; a step that
// applies moves the version.
func (r *StoreRegistry) moveHandover(id int, now time.Time, step func(*MarketHandover) bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(now)
	h, ok := r.board.handovers[id]
	if !ok || !step(&h) {
		return false
	}
	r.board.putHandover(id, h)
	r.board.version++
	return true
}

// Leave takes bot off the board when it stops: its listings, its demand,
// its roster entry, its wants, its want claims and every hand-over it is
// the customer or the crafter of. Its store places go back through release.
func (r *StoreRegistry) Leave(bot int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b := &r.board
	n := len(b.listings) + len(b.demand) + len(b.handovers) + len(b.roster) + len(b.wants) + len(b.claims)
	var sold bool
	maps.DeleteFunc(b.listings, func(_ int, l MarketListing) bool {
		sold = sold || l.owner == bot && l.kind == StoreKindSell
		return l.owner == bot
	})
	delete(b.demand, bot)
	delete(b.roster, bot)
	delete(b.wants, bot)
	maps.DeleteFunc(b.handovers, func(_ int, h MarketHandover) bool { return h.customer == bot || h.crafter == bot })
	maps.DeleteFunc(b.claims, func(k wantKey, _ wantClaim) bool { return k.bot == bot })
	delete(b.nextGrade, bot)
	delete(b.projects, bot)
	delete(b.sources, bot)
	delete(b.stock, bot)
	if len(b.listings)+len(b.demand)+len(b.handovers)+len(b.roster)+len(b.wants)+len(b.claims) != n {
		b.version++
		if sold {
			b.sellVersion = b.version
		}
	}
}

// boardVersion is the board's version at now.
func (r *StoreRegistry) boardVersion(now time.Time) uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expireLocked(now)
	return r.board.version
}

// Snapshot is the board's view at now when its version moved from since: a
// brain keeps its view and passes its version, and asks again only where a
// market, trip, target or hand-over decision runs. The view is built once
// per version, outside the lock, and shared read-only by every brain that
// asks at that version (#1475).
func (r *StoreRegistry) Snapshot(since uint64, now time.Time) (MarketView, bool) {
	r.mu.Lock()
	r.expireLocked(now)
	if r.board.version == since {
		r.mu.Unlock()
		return MarketView{}, false
	}
	return *r.viewAndUnlock(), true
}

// viewAndUnlock is the view of the board at its version, and releases r.mu,
// which the caller holds, before it returns. A view built for the version
// is returned as it is; one being built is waited for; otherwise the first
// reader copies the board's maps under the lock and builds the view from
// the copy outside it, so the sort and the flattening of the whole board
// hold no writer. The view is never changed after it is built, so it leaves
// with its readers.
func (r *StoreRegistry) viewAndUnlock() *MarketView {
	b := &r.board
	if b.view != nil && b.view.version == b.version {
		v := b.view
		r.mu.Unlock()
		return v
	}
	if f := b.building; f != nil && f.version == b.version {
		r.mu.Unlock()
		<-f.done
		return f.view
	}
	f, snap := b.beginBuildLocked()
	r.mu.Unlock()
	f.view = new(snap.build())
	r.endBuild(f)
	return f.view
}

// beginBuildLocked registers a build of the board's version as the one in
// flight and returns it with the copy of the board it builds from. r.mu must
// be held.
func (b *marketBoard) beginBuildLocked() (*viewBuild, marketBoard) {
	f := &viewBuild{version: b.version, done: make(chan struct{})}
	b.building = f
	return f, b.copyLocked()
}

// endBuild ends f, whose view is set: the board keeps it, and the readers
// that joined it are released. r.mu must not be held.
func (r *StoreRegistry) endBuild(f *viewBuild) {
	r.mu.Lock()
	r.finishBuildLocked(f)
	r.mu.Unlock()
	close(f.done)
}

// finishBuildLocked keeps f's view as the board's when no newer one is,
// and ends f. r.mu must be held.
func (r *StoreRegistry) finishBuildLocked(f *viewBuild) {
	b := &r.board
	if b.view == nil || b.view.version < f.version {
		b.view = f.view
	}
	if b.building == f {
		b.building = nil
	}
}

// copyLocked is the board's maps at its version, a map of its own each: the
// entries in them are never changed in place, so the copy is read without
// the lock. r.mu must be held.
func (b *marketBoard) copyLocked() marketBoard {
	return marketBoard{
		version:     b.version,
		sellVersion: b.sellVersion,
		listings:    maps.Clone(b.listings),
		demand:      maps.Clone(b.demand),
		handovers:   maps.Clone(b.handovers),
		roster:      maps.Clone(b.roster),
		wants:       maps.Clone(b.wants),
		claims:      maps.Clone(b.claims),
	}
}

// build is the view of a copy of the board (copyLocked): it reads no map
// the registry changes.
func (b *marketBoard) build() MarketView {
	v := MarketView{version: b.version, sellVersion: b.sellVersion, hunt: new(huntMemo)}
	for _, claim := range slices.Sorted(maps.Keys(b.listings)) {
		v.listings = append(v.listings, b.listings[claim].clone())
	}
	for _, c := range slices.Sorted(maps.Keys(b.demand)) {
		for _, p := range b.demand[c] {
			v.demand = append(v.demand, MarketDemand{customer: c, DemandPiece: p})
		}
	}
	v.handovers = slices.SortedFunc(maps.Values(b.handovers), func(a, b MarketHandover) int { return cmp.Compare(a.id, b.id) })
	for _, o := range slices.Sorted(maps.Keys(b.roster)) {
		// An entry's book and skip are never changed in place
		// (setRoster), so the view shares them.
		v.roster = append(v.roster, b.roster[o])
	}
	for _, o := range slices.Sorted(maps.Keys(b.wants)) {
		for _, p := range b.wants[o] {
			v.wants = append(v.wants, marketWant{owner: o, WantPiece: p})
		}
	}
	v.wantOwners = wantOwners(v.wants)
	for _, c := range b.claims {
		c.expires = time.Time{}
		v.claims = append(v.claims, c)
	}
	slices.SortFunc(v.claims, func(x, y wantClaim) int { return cmp.Or(cmp.Compare(x.item, y.item), cmp.Compare(x.bot, y.bot)) })
	// No spare capacity: an append by a reader of the shared view copies
	// instead of writing into the array the others read.
	v.listings, v.demand, v.handovers = slices.Clip(v.listings), slices.Clip(v.demand), slices.Clip(v.handovers)
	v.roster, v.wants, v.claims = slices.Clip(v.roster), slices.Clip(v.wants), slices.Clip(v.claims)
	return v
}

// wantOwners are the owners of wants by item, each item's in the order of
// wants; nil for no want. They are counted first and share one array, so a
// build allocates for the board, not for each item.
func wantOwners(wants []marketWant) map[int32][]int32 {
	if len(wants) == 0 {
		return nil
	}
	counts := make(map[int32]int)
	for i := range wants {
		counts[wants[i].item]++
	}
	all := make([]int32, len(wants))
	out := make(map[int32][]int32, len(counts))
	at := 0
	for item, n := range counts {
		// Full at the item's count, so no append reaches the next item's.
		out[item] = all[at : at : at+n]
		at += n
	}
	for i := range wants {
		out[wants[i].item] = append(out[wants[i].item], wants[i].owner)
	}
	return out
}

// ledgerInput copies the board at now as the ledger reads it: the view, the
// next-grade, project and source pieces by owner and the workshops'
// combined stock.
func (r *StoreRegistry) ledgerInput(now time.Time) ledgerInput {
	r.mu.Lock()
	r.expireLocked(now)
	b := &r.board
	in := ledgerInput{stock: make(map[int32]int64)}
	for _, c := range slices.Sorted(maps.Keys(b.nextGrade)) {
		for _, p := range b.nextGrade[c] {
			in.grade = append(in.grade, marketGrade{customer: c, GradePiece: p})
		}
	}
	for _, o := range slices.Sorted(maps.Keys(b.projects)) {
		for _, p := range b.projects[o] {
			in.projects = append(in.projects, marketWant{owner: o, WantPiece: p})
		}
	}
	for _, c := range slices.Sorted(maps.Keys(b.sources)) {
		for _, p := range b.sources[c] {
			in.sources = append(in.sources, marketWant{owner: c, WantPiece: p})
		}
	}
	for _, st := range b.stock {
		for _, c := range st {
			in.stock[c.item] += c.count
		}
	}
	// The view is of the version these were read at: viewAndUnlock
	// releases the lock only after it took its copy of the board.
	in.MarketView = *r.viewAndUnlock()
	return in
}

// SetNextGrade sets customer's next-grade pieces, none removing them (DH3).
func (r *StoreRegistry) SetNextGrade(customer int32, pieces []GradePiece) {
	r.mu.Lock()
	defer r.mu.Unlock()
	putPieces(r.board.nextGrade, customer, pieces)
}

// SetProjects sets the drop-only ingredients of owner's recipe project,
// none removing them (DH3).
func (r *StoreRegistry) SetProjects(owner int32, pieces []WantPiece) {
	r.mu.Lock()
	defer r.mu.Unlock()
	putPieces(r.board.projects, owner, pieces)
}

// SetStock sets workshop owner's craft stock, none removing it (DH3).
func (r *StoreRegistry) SetStock(owner int32, stock []StockCount) {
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
// the want claims not renewed in time. It scans only when nextExpiry says
// one may have ended. r.mu must be held.
func (r *StoreRegistry) expireLocked(now time.Time) {
	b := &r.board
	n := len(b.handovers) + len(b.claims)
	if now.Before(b.nextExpiry) {
		return
	}
	var next time.Time
	live := func(end time.Time) bool {
		if now.Before(end) {
			if next.IsZero() || end.Before(next) {
				next = end
			}
			return true
		}
		return false
	}
	maps.DeleteFunc(b.handovers, func(_ int, h MarketHandover) bool { return !live(h.expires) })
	maps.DeleteFunc(b.claims, func(_ wantKey, c wantClaim) bool { return !live(c.expires) })
	b.nextExpiry = next
	if len(b.handovers)+len(b.claims) != n {
		b.version++
	}
}

// putHandover sets hand-over id to h, an end of it lowering nextExpiry.
// r.mu must be held.
func (b *marketBoard) putHandover(id int, h MarketHandover) {
	b.handovers[id] = h
	b.lowerExpiry(h.expires)
}

// putClaim sets the claim on k to c, its end lowering nextExpiry. r.mu must
// be held.
func (b *marketBoard) putClaim(k wantKey, c wantClaim) {
	b.claims[k] = c
	b.lowerExpiry(c.expires)
}

func (b *marketBoard) lowerExpiry(end time.Time) {
	if b.nextExpiry.IsZero() || end.Before(b.nextExpiry) {
		b.nextExpiry = end
	}
}

// unlistLocked drops claim's listing as its place goes back. r.mu must be
// held.
func (r *StoreRegistry) unlistLocked(claim int) {
	if l, ok := r.board.listings[claim]; ok {
		delete(r.board.listings, claim)
		r.board.version++
		if l.kind == StoreKindSell {
			r.board.sellVersion = r.board.version
		}
	}
}
