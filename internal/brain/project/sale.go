package project

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The recipe scroll sale (#903): a bot that is no workshop keeps the recipe scrolls of a D-grade
// product or above (ProjectPolicy.SellScrolls, SellGrade; #1003), shots included, from merchants and
// buy stores, and sells them to a workshop of its town through the recipe hand-over (the trade's) with
// a price: on a supply trip's arrival in a board town it posts a sale hand-over of one such scroll,
// every workshop of the town named, its store open or not (the board's roster, #1005); a workshop that
// can register the scroll now or at its next craft level claims it, adds the price in adena to the
// trade and confirms once the scroll is in; the customer confirms last, once that adena is in. No
// spawned merchant sells a C-grade piece nor a D-grade shot recipe's scroll, and a buy store lists only
// what its owner carries, so this is how a looted scroll reaches a workshop's book (#901, #1003). A
// shot recipe's scroll goes first, on both sides (saleScrolls, HandoverOrder): it starts a workshop's
// Crystal D chain (#981). A scroll no workshop of the bot's own town takes goes to another board
// town's on a supply trip that is due anyway (SaleTown, #920): the trip lands there and the post names
// that town's workshops. A named workshop out hunting cuts its hunting spell and comes home to claim,
// within the longer post window of a sale naming a workshop with no store open (SaleRosterTTL).
//
// The sale offers what a workshop wants first (#1551): a scroll some workshop that does not know its
// recipe wants on the board goes before every other, the highest want's price first, then the shot
// recipe's, then the lowest template; a visit may post several one after another (saleVisitPosts, one a
// scroll), each once the one before is sold, refused or expired; a wanted scroll is no valuable
// (Wanted) and one stored in the private warehouse is withdrawn at the visit by the project's request
// (saleRows). A scroll no workshop wants goes the merchant's or the player's way as before.
//
// Pacing: the project hand-over's (one trade request per claim, one add and one confirm per side); a
// trip to another town is the supply trip's (its gap, the gatekeeper trip's Travel.Gap and MaxPrice),
// as is a named workshop's trip home (its gap after its last).

// The sale does not depend on the option's Enabled: SellScrolls works whether the project is on or
// off (ProjectPolicy), so the sale reads view.ScrollSaleOn, never On.

// makesShot reports whether recipe id makes a player's shot (the shots' table).
func (p *Project) makesShot(id int32) bool {
	_, ok := p.d.Shots.Table()[p.travel().Recipes()[id].Product.ItemID]
	return ok
}

// shotScroll reports whether recipe scroll t teaches a shot recipe (makesShot).
func (p *Project) shotScroll(t int32) bool {
	return slices.ContainsFunc(p.recipeScrolls()[t], p.makesShot)
}

// saleScrolls are the templates of the carried sale scrolls (the market's SaleScroll), the shot
// recipes' first (shotScroll), then lowest first; a scroll kept aside for a party's workshop (#1020) is
// not one.
func (p *Project) saleScrolls() []int32 {
	var out []int32
	for _, it := range p.d.World.Inventory.Items {
		if t := it.TemplateID; it.Count > 0 && !slices.Contains(out, t) && p.d.Market.SaleScroll(t) && !p.d.Party.CraftAside(t) {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(x, y int32) int {
		return cmp.Or(boolCmp(p.shotScroll(y), p.shotScroll(x)), cmp.Compare(x, y))
	})
	return out
}

// boolCmp orders false before true.
func boolCmp(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	}
	return 1
}

// scrollSaleOn reports whether the bot sells its graded recipe scrolls to workshops (view.ScrollSaleOn).
func (p *Project) scrollSaleOn() bool {
	return p.on() && view.ScrollSaleOn(p.d.World, p.d.Persona, p.d.Cfg)
}

// saleOffer is a scroll's sale in a town: the workshops it names, whether one has no listing there, its
// price, and whether a workshop wants it on the board (the price is then the want's).
type saleOffer struct {
	scroll int32
	owners []int32
	away   bool
	wanted bool
	price  int32
}

// offers are the sales of the carried sale scrolls some workshop of town may buy that this visit has not
// offered, in the order they are posted: the wanted first, the highest want's price first, then the
// others in saleScrolls' order (a shot recipe's, then the lowest template). After the visit's first post
// a workshop that holds a claimed or ready hand-over (busyOwners) is named by none: it cannot claim
// another, and a post it cannot claim would wait its window out and hold the bot in town, its scroll
// spent as offered. Nor is one whose request failed this visit (passed).
func (p *Project) offers(town int, now time.Time) []saleOffer {
	var skip []int32
	if len(p.offered) > 0 {
		skip = append(p.busyOwners(now), p.passed...)
	}
	var out []saleOffer
	for _, scroll := range p.saleScrolls() {
		if slices.Contains(p.offered, scroll) {
			continue
		}
		if o := p.offer(scroll, town, now, skip...); len(o.owners) > 0 {
			out = append(out, o)
		}
	}
	slices.SortStableFunc(out, func(a, b saleOffer) int {
		if a.wanted && b.wanted {
			return cmp.Compare(b.price, a.price)
		}
		return boolCmp(b.wanted, a.wanted)
	})
	return out
}

// busyOwners are the workshops that crafted for a claimed or a ready hand-over on the board, whoever's:
// a workshop holds one claim, until its registration is over (the trade's endSale) or the board's claim
// ends. One whose scroll was refused or whose customer left holds it until the board drops the entry.
func (p *Project) busyOwners(now time.Time) []int32 {
	var out []int32
	for _, h := range p.d.Market.Board(now).Handovers() {
		if st := h.State(); st == botclient.HandoverClaimed || st == botclient.HandoverReady {
			out = append(out, h.Crafter())
		}
	}
	return out
}

// PostScrollSale posts a sale hand-over of a carried sale scroll (saleScrolls) and reports whether it
// did: the bot in a town of the board, the first of offers' order some workshop of the town may buy
// (saleOwners), so a scroll no one there takes never keeps another from its sale. The visit's first post
// is the trade's armed Run.Post; each scroll is offered once a visit, and once a post is sold, refused,
// expired or dropped (the customer's slot is free again, Tick) the next goes, at most saleVisitPosts a
// visit, all of them within saleVisitWait of the first: a later post waits what is left of it, and none
// is made with less than HandoverPostTTL left (#1610).
// The price is the scroll's reference price, over the merchant's buy-back, or for a scroll a workshop of
// the town wants on the board the want's price (scrollSale). A post naming a workshop with no listing in
// the town (one the roster names, out hunting or out of its store) waits SaleRosterTTL instead of
// HandoverPostTTL, the time it takes to come and claim it. It is the trade's Hooks.PostScrollSale. Off:
// false.
func (p *Project) PostScrollSale(now time.Time) bool {
	if !p.scrollSaleOn() {
		return false
	}
	h := p.d.Trade.Hand()
	if !h.Post && !p.again {
		return false
	}
	town, ok := p.d.Trade.BoardTown(now)
	if !ok {
		p.again = false
		return false
	}
	if len(p.offered) >= saleVisitPosts || len(p.offered) > 0 && p.visitEnd.Sub(now) < botclient.HandoverPostTTL {
		p.again = false
		return false
	}
	offers := p.offers(town, now)
	if len(offers) == 0 {
		p.again = false
		return false
	}
	o := offers[0]
	ttl := botclient.HandoverPostTTL
	if o.away {
		ttl = botclient.SaleRosterTTL
	}
	if len(p.offered) == 0 {
		p.visitEnd = now.Add(saleVisitWait)
	}
	ttl = min(ttl, p.visitEnd.Sub(now))
	recipe := p.recipeScrolls()[o.scroll][0]
	id := p.d.Cfg.Market.PostHandoverFor(p.d.World.Self.ObjectID, recipe, town, o.owners, o.price, ttl, now)
	h.Post, h.ID, h.Sent, h.Failed, h.Handed, h.Sale, h.Price = false, id, time.Time{}, false, 0, o.scroll, o.price
	p.notePost(id, o, town, ttl, now)
	p.offered, p.again = append(p.offered, o.scroll), true
	p.log().Info("recipe scroll sale posted", "scroll", o.scroll, "price", o.price, "town", town, "owners", len(o.owners), "away", o.away, "wanted", o.wanted)
	return true
}

// SaleTown is the town a supply trip takes the carried sale scrolls to (#920), the zero point for the
// trip's own town: the town the trip starts at (the trip's TripStart: where the bot's Scroll of Escape
// lands, else the town it walks to). It is another town of the board only when no workshop of the own
// town may buy any of them (saleOwners) and a workshop of that town may buy one whose price is over the
// gatekeepers' fare there (the trip's TownFare, within Travel.MaxPrice), a fare the adena past the gear
// floor pays: the cheapest such fare. A bot with karma takes no gatekeeper. The sale adds no trip of
// its own but a found one's (the market's DemandFound, the supply trip's causeSale): the supply trip
// asks otherwise only for a trip a restock or the load started, so a scroll is never what sends the bot
// to town, and once there the post (PostScrollSale) holds it only when some workshop of that town may
// buy it. The loop over the towns is the market's, which answers for the customer sale's carried items
// too (Market.SaleTownWith, DH6: a bot with no project has that half alone, the market's own
// SaleTown); the scrolls' half is the town test given to it. It is the trip's Hooks.SaleTown, which
// replaces the market's. Off: the zero point.
func (p *Project) SaleTown(now time.Time) Point {
	if !p.on() {
		return Point{}
	}
	var scrolls []int32
	if p.scrollSaleOn() {
		scrolls = p.saleScrolls()
	}
	var takes func(town int, fare int64) bool
	if len(scrolls) > 0 {
		takes = func(town int, fare int64) bool {
			return slices.ContainsFunc(scrolls, func(t int32) bool {
				owners, _, price := p.scrollSale(t, town, now)
				return int64(price) > fare && len(owners) > 0
			})
		}
	}
	return p.d.Market.SaleTownWith(now, takes)
}

// scrollSale is the sale of scroll in town at now (PostScrollSale): the workshops it names
// (saleOwners), whether one of them has no listing in town, and its price. A scroll some of them want on
// the board (DH1) sells at the highest of their wants' prices to those whose want is that high; any
// other at its reference price to them all.
func (p *Project) scrollSale(scroll int32, town int, now time.Time) (owners []int32, away bool, price int32) {
	o := p.offer(scroll, town, now)
	return o.owners, o.away, o.price
}

// offer is scrollSale with whether a workshop wants the scroll, the owners of skip not named, nor those
// an unclaimed post of the scroll named that the board has not changed for (unanswered, #1610). It names
// none while the board still holds an entry of the bot's own for the scroll's recipe (entryHeld).
func (p *Project) offer(scroll int32, town int, now time.Time, skip ...int32) saleOffer {
	if p.entryHeld(scroll, now) {
		return saleOffer{scroll: scroll}
	}
	owners, away := p.saleOwners(scroll, town, now, slices.Concat(skip, p.unanswered(scroll, town, now))...)
	price := int32(p.travel().Prices()[scroll])
	wants := p.wants(scroll, owners, now)
	if len(wants) == 0 {
		return saleOffer{scroll: scroll, owners: owners, away: away, price: price}
	}
	board := p.d.Market.Board(now)
	best := slices.Max(slices.Collect(maps.Values(wants)))
	owners = slices.DeleteFunc(owners, func(o int32) bool { return wants[o] < best })
	away = slices.ContainsFunc(owners, func(o int32) bool { return !listed(board, town, o) })
	return saleOffer{scroll: scroll, owners: owners, away: away, wanted: true, price: int32(min(best, math.MaxInt32))}
}

// wants are the prices of the board's wants of scroll by the workshops of owners (a workshop that does
// not know its recipe, saleOwners), the highest of an owner's.
func (p *Project) wants(scroll int32, owners []int32, now time.Time) map[int32]int64 {
	wants := make(map[int32]int64)
	for _, w := range p.d.Market.Board(now).Wants() {
		if w.Item() == scroll && slices.Contains(owners, w.Owner()) {
			wants[w.Owner()] = max(wants[w.Owner()], w.Price())
		}
	}
	return wants
}

// saleOwners are the owners, sorted, of the workshops of town other than the bot that name a Create
// Item level at most one below the lowest level of the recipes scroll teaches (a workshop's buys-scroll
// level) and hold none of them: another bot's workshop listings in town that list no workshop row of
// them, and the board's roster entries of town (#1005), so a workshop with no store open, out hunting
// among them, is named too. A roster entry whose book has one of them or has no place for any
// (shut, #1614), or that skips the scroll, keeps
// its owner off the post, listed or not: it claims no such sale (#1610). away is set when one named has
// no listing in town. The post names them; each claims only a scroll it buys (the workshop's BuysScroll),
// so a post no one can take never holds the customer in town past its window (the handover rule holds
// while it waits). The owners of skip are named by none.
func (p *Project) saleOwners(scroll int32, town int, now time.Time, skip ...int32) (owners []int32, away bool) {
	return p.ownersAmong(nil, scroll, town, now, skip...)
}

// ownersAmong is saleOwners of the workshops of among only, nil for all. No other's roster entry is
// read past its owner: what a workshop may buy depends on no other's listing or entry (#1613).
func (p *Project) ownersAmong(among []int32, scroll int32, town int, now time.Time, skip ...int32) (owners []int32, away bool) {
	m, self := p.travel(), p.d.World.Self.ObjectID
	recipes := p.recipeScrolls()[scroll]
	level := m.Recipes()[recipes[0]].Level
	for _, id := range recipes[1:] {
		level = min(level, m.Recipes()[id].Level)
	}
	taught := func(id int32) bool { return slices.Contains(recipes, id) }
	asked := func(o int32) bool { return among == nil || slices.Contains(among, o) }
	board := p.d.Market.Board(now)
	var shown, holds []int32
	for _, l := range board.Listings() {
		if l.Town() != town || l.Owner() == self || !asked(l.Owner()) {
			continue
		}
		shown = append(shown, l.Owner())
		if slices.ContainsFunc(l.Craft(), func(r botclient.MarketCraftRow) bool { return taught(r.Recipe()) }) {
			holds = append(holds, l.Owner())
		}
	}
	for _, e := range board.Roster() {
		// One that knows the recipe, carries the scroll or had it refused buys it on no sale: its listing
		// names it neither. A listing carries no book, so the roster's says what a sell or buy store knows.
		if !asked(e.Owner()) {
			continue
		}
		if slices.ContainsFunc(e.Book(), taught) || p.shut(e, scroll, recipes) || e.Town() == town && slices.Contains(e.Skip(), scroll) {
			holds = append(holds, e.Owner())
		}
	}
	buys := func(o, createItem int32) bool {
		return asked(o) && createItem > 0 && createItem+1 >= level && !slices.Contains(holds, o) && !slices.Contains(owners, o) && !slices.Contains(skip, o)
	}
	for _, l := range board.Listings() {
		if l.Town() == town && l.Owner() != self && buys(l.Owner(), l.CreateItem()) {
			owners = append(owners, l.Owner())
		}
	}
	for _, e := range board.Roster() {
		if e.Town() == town && e.Owner() != self && buys(e.Owner(), e.CreateItem()) {
			owners = append(owners, e.Owner())
			away = away || !slices.Contains(shown, e.Owner())
		}
	}
	slices.Sort(owners)
	return owners, away
}

// shut reports whether the workshop of roster entry e has no place for scroll, which teaches
// recipes (#1614): its book's pages are full (bookFull) and it makes none. A workshop of the new
// brain (ReadsDrive) deletes a recipe for some scrolls and names every other in its entry's skips,
// so for it a full page shuts only those.
func (p *Project) shut(e botclient.RosterEntry, scroll int32, recipes []int32) bool {
	return p.bookFull(e.Owner(), e.Book(), recipes) && (!e.ReadsDrive() || slices.Contains(e.Skip(), scroll))
}

// pagesFull is which pages of a roster entry's book had no place left when bookFull counted them, and
// what it counted: the book, which an entry clones when it changes and never writes in place
// (StoreRegistry.SetRoster), and the room of each page.
type pagesFull struct {
	book                []int32
	dwarven, common     int32
	fullDwarf, fullComm bool
}

// bookFull reports whether the book of owner's roster entry has a place on the page of none of recipes
// (view.PageFull): its workshop registers no scroll that teaches them, whichever brain plays it
// (#1614). The pages of a book are counted once, not for every scroll, town and tick, and again when
// the entry's book or a page's room changes (#1613).
func (p *Project) bookFull(owner int32, book, recipes []int32) bool {
	dwarven, common := view.BookRoom(p.d.World)
	if len(book) == 0 {
		return false
	}
	all := p.travel().Recipes()
	c, ok := p.pages[owner]
	if !ok || &c.book[0] != &book[0] || c.dwarven != dwarven || c.common != common {
		c = pagesFull{
			book: book, dwarven: dwarven, common: common,
			fullDwarf: view.PageFull(p.d.World, all, book, true), fullComm: view.PageFull(p.d.World, all, book, false),
		}
		if p.pages == nil {
			p.pages = make(map[int32]pagesFull)
		}
		p.pages[owner] = c
	}
	return !slices.ContainsFunc(recipes, func(id int32) bool {
		if all[id].Dwarven {
			return !c.fullDwarf
		}
		return !c.fullComm
	})
}

// HandoverOrder is the order in which the workshop tries the board's hand-overs hs: the board's, oldest
// first, but while its book holds no shot recipe (makesShot) a sale of a shot recipe's scroll goes
// before every other post, so it never takes a gear scroll first. It is the trade's
// Hooks.HandoverOrder. Off: the board's order.
func (p *Project) HandoverOrder(hs []Handover) []Handover {
	if !p.on() || p.travel() == nil {
		return hs
	}
	book := &p.d.World.Recipes
	if slices.ContainsFunc(book.Dwarven, p.makesShot) || slices.ContainsFunc(book.Common, p.makesShot) {
		return hs
	}
	shot := func(e Handover) bool { return e.Price() > 0 && e.Item() == 0 && p.makesShot(e.Recipe()) }
	out := slices.Clone(hs)
	slices.SortStableFunc(out, func(x, y Handover) int { return boolCmp(shot(y), shot(x)) })
	return out
}
