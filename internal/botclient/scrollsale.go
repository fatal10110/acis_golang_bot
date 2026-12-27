package botclient

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"time"
)

// The recipe scroll sale (#903): a bot that is no workshop keeps the
// recipe scrolls of a D-grade product or above (ProjectPolicy.SellScrolls,
// SellGrade; #1003), shots included, from merchants and buy stores, and
// sells them to a workshop
// of its town through the recipe hand-over (handover.go) with a price: on
// a supply trip's arrival in a board town it posts a sale hand-over of one
// such scroll, every workshop of the town named, its store open or not
// (the board's roster, #1005); a workshop that
// can register the scroll now or at its next craft level claims it, adds
// the price in adena to the trade and confirms once the scroll is in; the
// customer confirms last, once that adena is in. No spawned merchant sells
// a C-grade piece nor a D-grade shot recipe's scroll, and a buy store
// lists only what its owner carries, so this is how a looted scroll
// reaches a workshop's book (#901, #1003). A shot recipe's scroll goes
// first, on both sides (saleScrolls, handoverOrder): it starts a workshop's
// Crystal D chain (crystalDShort, #981). A scroll
// no workshop of the bot's own town takes goes to another board town's on
// a supply trip that is due anyway (saleTown, #920): the trip lands there
// and the post names that town's workshops. A named workshop out hunting
// cuts its hunting spell and comes home to claim (saleCalls), within the
// longer post window of a sale naming a workshop with no store open
// (saleRosterTTL).
//
// Pacing: the project hand-over's (one trade request per claim, one add
// and one confirm per side); a trip to another town is the supply trip's
// (supplyTripGap, the gatekeeper trip's Travel.Gap and MaxPrice), as is a
// named workshop's trip home (supplyTripGap after its last).

// scrollSaleOn reports whether the bot sells its graded recipe scrolls
// to workshops: the option on, a travel map with the recipes, and the bot
// neither a workshop (it registers its scrolls, spareScroll) nor a clan
// member whose clan crafters keep every scroll (memberHold).
func (b *Brain) scrollSaleOn() bool {
	m := b.cfg.Travel
	return b.persona.Project.SellScrolls && m != nil && m.recipes != nil && !b.workshops() && !b.memberActive()
}

// saleScroll reports whether template t is a scroll the bot keeps for a
// sale (scrollSaleOn): a recipe scroll with a reference price, one of
// whose recipes makes a product of ProjectPolicy.SellGrade or above (its
// crystal_type, datapack.Datapack.Grades: a shot's or an Elixir's too,
// though neither crystallizes),
// that is not the open project's scroll.
func (b *Brain) saleScroll(t int32) bool {
	m := b.cfg.Travel
	if m == nil || m.recipes == nil {
		return false
	}
	ids, ok := b.recipeScrolls()[t]
	if !ok || m.prices[t] <= 0 || !b.scrollSaleOn() || t == b.projectScroll() {
		return false
	}
	return slices.ContainsFunc(ids, func(id int32) bool {
		g, graded := m.grades[m.recipes[id].Product.ItemID]
		return graded && int32(g) >= b.persona.Project.SellGrade
	})
}

// makesShot reports whether recipe id makes a player's shot (shotTable).
func (b *Brain) makesShot(id int32) bool {
	_, ok := b.shotTable()[b.cfg.Travel.recipes[id].Product.ItemID]
	return ok
}

// shotScroll reports whether recipe scroll t teaches a shot recipe
// (makesShot).
func (b *Brain) shotScroll(t int32) bool {
	return slices.ContainsFunc(b.recipeScrolls()[t], b.makesShot)
}

// saleScrolls are the templates of the carried sale scrolls, the shot
// recipes' first (shotScroll), then lowest first; a scroll kept aside for a
// party's workshop (craftAside, #1020) is not one.
func (b *Brain) saleScrolls() []int32 {
	var out []int32
	for _, it := range b.world.Inventory.Items {
		if t := it.TemplateID; it.Count > 0 && !slices.Contains(out, t) && b.saleScroll(t) && !b.craftAside(t) {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(x, y int32) int {
		return cmp.Or(boolCmp(b.shotScroll(y), b.shotScroll(x)), cmp.Compare(x, y))
	})
	return out
}

// postScrollSale posts a sale hand-over of a carried sale scroll
// (saleScrolls) once per town visit (handoverRun.post) and reports whether
// it did: the bot in a town of the board, the first in saleScrolls' order
// (a shot recipe's, then the lowest template) some workshop of the town
// may buy (saleOwners), so a scroll no one there
// takes never keeps another from its sale. The price is the scroll's
// reference price, over the merchant's buy-back, or for a scroll a
// workshop of the town wants on the board the want's price (scrollSale). A post naming a workshop
// with no listing in the town (one the roster names, out hunting or out of
// its store) waits saleRosterTTL instead of handoverPostTTL, the time it
// takes to come and claim it.
func (b *Brain) postScrollSale(now time.Time) bool {
	h := &b.hand
	if !h.post || !b.scrollSaleOn() {
		return false
	}
	town, ok := b.boardTown(now)
	if !ok {
		return false
	}
	self := b.world.Self.ObjectID
	for _, scroll := range b.saleScrolls() {
		owners, away, price := b.scrollSale(scroll, town, now)
		if len(owners) == 0 {
			continue
		}
		ttl := HandoverPostTTL
		if away {
			ttl = SaleRosterTTL
		}
		recipe := b.recipeScrolls()[scroll][0]
		id := b.cfg.Market.PostHandoverFor(self, recipe, town, owners, price, ttl, now)
		h.post, h.id, h.sent, h.failed, h.handed, h.sale, h.price = false, id, time.Time{}, false, 0, scroll, price
		b.cfg.log.Info("recipe scroll sale posted", "scroll", scroll, "price", price, "town", town, "owners", len(owners), "away", away)
		return true
	}
	return false
}

// saleTown is the town a supply trip takes the carried sale scrolls to
// (#920), the zero point for the trip's own town: the town the trip starts
// at (tripStart: where the bot's Scroll of Escape lands, else the town it
// walks to). It is another town of the board only when no workshop of the
// own town may buy any of them (saleOwners) and a workshop of that town
// may buy one whose price is over the gatekeepers' fare there (townFare,
// within Travel.MaxPrice), a fare the adena past the gear floor pays: the
// cheapest such fare. A bot with karma takes no gatekeeper. The carried
// items a customer sale may post (saleItems, DH6) count the same way: a
// town takes one whose buyers there (itemBuyers: a customer in any town, a
// workshop of that town) offer more than both the fare and what a merchant
// pays for it (merchantPays), the post's own floor. The sale adds no trip
// of its own but a found one's (demandFound, causeSale): ruleSupply asks
// otherwise only for a trip a restock or the load started, so a scroll is
// never what sends the bot to town, and once there the post
// (postScrollSale, postItemSale) holds it only when some buyer of that
// town may buy it.
func (b *Brain) saleTown(now time.Time) Point {
	r, m := b.cfg.Market, b.cfg.Travel
	if r == nil || m == nil || b.world.Self.Karma > 0 {
		return Point{}
	}
	var scrolls, items []int32
	if b.scrollSaleOn() {
		scrolls = b.saleScrolls()
	}
	if b.itemSaleOn() {
		items = b.saleItems()
	}
	near := b.tripStart()
	if len(scrolls)+len(items) == 0 || near == nil {
		return Point{}
	}
	home, inBoard := r.Town(*near)
	takes := func(town int, fare int64) bool {
		return slices.ContainsFunc(scrolls, func(t int32) bool {
			owners, _, price := b.scrollSale(t, town, now)
			return int64(price) > fare && len(owners) > 0
		}) || slices.ContainsFunc(items, func(t int32) bool {
			buyers, price := b.itemBuyers(t, town, now)
			return len(buyers) > 0 && price > max(fare, b.merchantPays(t))
		})
	}
	if inBoard && takes(home, -1) {
		return Point{}
	}
	left := int64(b.carried(adenaID)) - b.floor(tierGear)
	town, best := Point{}, int64(-1)
	for i := range r.Towns() {
		if inBoard && i == home {
			continue
		}
		at := r.TownPoint(i)
		fare, ok := b.townFare(*near, at)
		if ok && fare <= left && (best < 0 || fare < best) && takes(i, fare) {
			town, best = at, fare
		}
	}
	return town
}

// scrollSale is the sale of scroll in town at now (postScrollSale): the
// workshops it names (saleOwners), whether one of them has no listing in
// town, and its price. A scroll some of them want on the board (DH1) sells
// at the highest of their wants' prices to those whose want is that high;
// any other at its reference price to them all.
func (b *Brain) scrollSale(scroll int32, town int, now time.Time) (owners []int32, away bool, price int32) {
	owners, away = b.saleOwners(scroll, town, now)
	price = int32(b.cfg.Travel.prices[scroll])
	board := b.readBoard(now)
	wants := make(map[int32]int64)
	for _, w := range board.wants {
		if w.item == scroll && slices.Contains(owners, w.owner) {
			wants[w.owner] = max(wants[w.owner], w.price)
		}
	}
	if len(wants) == 0 {
		return owners, away, price
	}
	best := slices.Max(slices.Collect(maps.Values(wants)))
	owners = slices.DeleteFunc(owners, func(o int32) bool { return wants[o] < best })
	away = slices.ContainsFunc(owners, func(o int32) bool {
		return !slices.ContainsFunc(board.listings, func(l MarketListing) bool { return l.town == town && l.owner == o })
	})
	return owners, away, int32(min(best, math.MaxInt32))
}

// saleOwners are the owners, sorted, of the workshops of town other than
// the bot that name a Create Item level at most one below the lowest level
// of the recipes scroll teaches (a workshop's buysScroll level) and hold
// none of them: another bot's workshop listings in town that list no
// workshop row of them, and the board's roster entries of town (#1005), so a
// workshop with no store open, out hunting among them, is named too. A
// roster entry whose book has one of them, or that skips the scroll
// (rosterSkips), keeps its owner off the post, listed or not: it claims no
// such sale (#1611). away is set when one named has no listing in town. The
// post names them; each claims only a scroll it buys
// (buysScroll), so a post no one can take never holds the customer in town
// past its window (ruleHandover holds while it waits).
func (b *Brain) saleOwners(scroll int32, town int, now time.Time) (owners []int32, away bool) {
	m, self := b.cfg.Travel, b.world.Self.ObjectID
	recipes := b.recipeScrolls()[scroll]
	level := m.recipes[recipes[0]].Level
	for _, id := range recipes[1:] {
		level = min(level, m.recipes[id].Level)
	}
	taught := func(id int32) bool { return slices.Contains(recipes, id) }
	board := b.readBoard(now)
	var listed, holds []int32
	for _, l := range board.listings {
		if l.town != town || l.owner == self {
			continue
		}
		listed = append(listed, l.owner)
		if slices.ContainsFunc(l.craft, func(r MarketCraftRow) bool { return taught(r.recipe) }) {
			holds = append(holds, l.owner)
		}
	}
	for _, e := range board.roster {
		// One that knows the recipe, carries the scroll or had it
		// refused buys it on no sale (buysScroll): its listing names it
		// neither. A listing carries no book, so the roster's says what
		// a sell or buy store knows.
		if slices.ContainsFunc(e.book, taught) || e.town == town && slices.Contains(e.skip, scroll) {
			holds = append(holds, e.owner)
		}
	}
	buys := func(o, createItem int32) bool {
		return createItem > 0 && createItem+1 >= level && !slices.Contains(holds, o) && !slices.Contains(owners, o)
	}
	for _, l := range board.listings {
		if l.town == town && l.owner != self && buys(l.owner, l.createItem) {
			owners = append(owners, l.owner)
		}
	}
	for _, e := range board.roster {
		if e.town == town && e.owner != self && buys(e.owner, e.createItem) {
			owners = append(owners, e.owner)
			away = away || !slices.Contains(listed, e.owner)
		}
	}
	slices.Sort(owners)
	return owners, away
}

// buysScroll reports whether the workshop buys recipe scroll t on sale:
// it neither carries one nor had it refused, and one recipe it teaches is
// learnable now or at the next craft level (learnableBy), as its targets
// are; spareScroll keeps a scroll one level up until the craft reaches it.
func (b *Brain) buysScroll(t int32) bool {
	if b.carried(t) > 0 || b.ws.refused[t] {
		return false
	}
	return slices.ContainsFunc(b.recipeScrolls()[t], func(id int32) bool { return b.learnableBy(id, 1) })
}

// handoverOrder is the order in which the workshop tries the board's
// hand-overs hs (handoverClaim): the board's, oldest first, but while its
// book holds no shot recipe (makesShot) a sale of a shot recipe's scroll
// goes before every other post, so it never takes a gear scroll first.
func (b *Brain) handoverOrder(hs []MarketHandover) []MarketHandover {
	book := &b.world.Recipes
	if slices.ContainsFunc(book.Dwarven, b.makesShot) || slices.ContainsFunc(book.Common, b.makesShot) {
		return hs
	}
	shot := func(e MarketHandover) bool { return e.price > 0 && e.item == 0 && b.makesShot(e.recipe) }
	out := slices.Clone(hs)
	slices.SortStableFunc(out, func(x, y MarketHandover) int { return boolCmp(shot(y), shot(x)) })
	return out
}

// salePaid reports whether trade offer rows other are the sale's pay: one
// row of adena of at least price.
func salePaid(other []TradeItem, price int32) bool {
	return len(other) == 1 && other[0].TemplateID == adenaID && other[0].Count >= price
}
