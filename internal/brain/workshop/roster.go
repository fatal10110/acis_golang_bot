package workshop

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// publishRoster keeps the workshop's roster entry on the market board (#1005,
// docs/crafter-market.md 7.5), so a scroll sale names it with no store of it open: the board town
// it stands in, else the board town of the town nearest to it (where its trip home lands), its
// Create Item level, its book's recipes and the scrolls it buys on no sale (rosterSkips). It goes
// to the board only when it changed (the book compared in place), and off it with no Create Item
// or no board town; the board drops it when the bot stops (StoreRegistry.Leave).
func (w *Workshop) publishRoster(now time.Time) {
	r, self := w.d.Cfg.Market, w.d.World.Self.ObjectID
	if r == nil || self == 0 {
		return
	}
	var e botclient.RosterEntry
	e.SetOwner(self)
	// The new brain's workshop reads the drive's board (Market.driveAsk); the present brain's does not.
	e.SetReadsDrive(true)
	e.SetCreateItem(view.CraftLevel(w.d.World, true))
	town, ok := w.d.Trade.BoardTown(now)
	if !ok {
		if t := w.nearestTown(w.d.World.Self.Position(now)); t != nil {
			town, ok = r.Town(*t)
		}
	}
	ok = ok && e.CreateItem() > 0
	w.publishStock(now, ok)
	book := &w.d.World.Recipes
	if ok {
		e.SetTown(town)
		e.SetSkip(w.rosterSkips(now))
	}
	if ok == w.rostered && (!ok || w.roster.SameHead(&e) && w.roster.BookIs(book.Dwarven, book.Common)) {
		return
	}
	if ok {
		e.SetBook(slices.Concat(book.Dwarven, book.Common))
		r.SetRoster(self, &e)
	} else {
		r.SetRoster(self, nil)
	}
	w.roster, w.rostered = e, ok
}

// publishStock keeps a rostered workshop's craft stock (stockCounts) on the market board beside
// its roster entry for the demand ledger (DH3), computed once per demandGap and sent only when it
// changed; off the roster it goes. The board drops it when the bot stops.
func (w *Workshop) publishStock(now time.Time, rostered bool) {
	r, self := w.d.Cfg.Market, w.d.World.Self.ObjectID
	if !rostered {
		if w.stock != nil {
			r.SetStock(self, nil)
		}
		w.stock, w.stockNext = nil, time.Time{}
		return
	}
	if now.Before(w.stockNext) {
		return
	}
	w.stockNext = now.Add(demandGap)
	if st := w.stockCounts(); !slices.EqualFunc(st, w.stock, func(a, b botclient.StockCount) bool { return a == b }) {
		r.SetStock(self, st)
		w.stock = st
	}
}

// stockCounts is the workshop's craft stock by item: its crafting stock and its private
// warehouse's craft items, as the hunt's shortfall plans with them.
func (w *Workshop) stockCounts() []botclient.StockCount {
	stock := view.CraftStock(w.d.World, w.d.Persona, w.d.Cfg.Travel)
	for _, r := range w.errand().Private().Contents {
		if w.d.Cfg.Travel.CraftItems()[r.TemplateID] {
			stock[r.TemplateID] += int64(r.Count)
		}
	}
	var out []botclient.StockCount
	for _, id := range slices.Sorted(maps.Keys(stock)) {
		if n := stock[id]; n > 0 {
			var c botclient.StockCount
			c.SetItem(id)
			c.SetCount(n)
			out = append(out, c)
		}
	}
	return out
}

// rosterSkips are the recipe scroll templates, sorted, the workshop buys on no sale whatever it
// teaches: one it carries (kept for its next Create Item level, or not yet registered), one
// whose registration was refused this session and one its shelf takes no recipe of
// (passedScrolls), so that no seller of either brain names it for one. Nil for none.
func (w *Workshop) rosterSkips(now time.Time) []int32 {
	scrolls := w.scrollsOf()
	skip := slices.Clone(w.passedScrolls(now))
	for t, refused := range w.refused {
		if refused {
			skip = append(skip, t)
		}
	}
	for _, it := range w.d.World.Inventory.Items {
		if _, ok := scrolls[it.TemplateID]; ok && it.Count > 0 {
			skip = append(skip, it.TemplateID)
		}
	}
	slices.Sort(skip)
	return slices.Compact(skip)
}

// passedScrolls are the recipe scroll templates, sorted, that teach no recipe the workshop's shelf
// takes (view.Shelf.Takes): every scroll for a full book (#1614). The roster walk is bounded: they
// are computed again once demandGap passed, or at once when the book's pages or their room changed.
func (w *Workshop) passedScrolls(now time.Time) []int32 {
	c := &w.passed
	book := &w.d.World.Recipes
	dwarven, common := view.BookRoom(w.d.World)
	key := passedKey{book: view.BookSum(book), dwarven: dwarven, common: common}
	if key == c.key && now.Before(c.next) {
		return c.scrolls
	}
	c.key, c.next, c.scrolls, c.spare = key, now.Add(demandGap), nil, make(map[int32]bool)
	shelf := w.Shelf()
	useful := func(id int32) bool { return !shelf.Spare(id) }
	for t, recipes := range w.scrollsOf() {
		if !slices.ContainsFunc(recipes, shelf.Takes) {
			c.scrolls = append(c.scrolls, t)
		}
		if !slices.ContainsFunc(recipes, useful) {
			c.spare[t] = true
		}
	}
	slices.Sort(c.scrolls)
	return c.scrolls
}

// SpareScroll reports whether the book has no use for any recipe scroll t teaches (view.Shelf.Spare,
// #1614), so the sell store of products lists a carried one (store's SessionReads.SpareScroll).
// Read with passedScrolls, so as old as demandGap against the roster. Off: false.
func (w *Workshop) SpareScroll(t int32) bool {
	if !w.workshops() {
		return false
	}
	w.passedScrolls(w.now())
	return w.passed.spare[t]
}

// passedCache is passedScrolls' last reading: the book's pages and room it was read at (key), when
// it is read again (next), the scrolls, and those of them the sell store lists (SpareScroll).
type passedCache struct {
	key     passedKey
	next    time.Time
	scrolls []int32
	spare   map[int32]bool
}

// passedKey is the book (view.BookSum) and its pages' room passedScrolls was read at.
type passedKey struct {
	book            uint64
	dwarven, common int32
}

// Finds notes the tracked scrolls the workshop looted itself, every demand tick (market's
// Hooks.WorkshopFinds): its carried and warehoused count of one rising with no hand-over of its
// own claimed, nor one within demandGap (a hand-over's scroll is the seller's find, noted by the
// seller's claim). A non-workshop's finds are its found claims. Off: nothing.
func (w *Workshop) Finds(now time.Time) {
	if !w.workshops() || w.d.Cfg.Market == nil {
		return
	}
	held := make(map[int32]int32)
	for _, it := range w.d.World.Inventory.Items {
		if it.Count > 0 && w.d.Market.ScrollTracked(it.TemplateID) {
			held[it.TemplateID] += it.Count
		}
	}
	// The private warehouse counts only once its contents are known; the tick it becomes known is
	// a new baseline, or a scroll stored from an earlier session would read as a rise.
	private := w.errand().Private()
	if private.Known {
		for _, it := range private.Contents {
			if it.Count > 0 && w.d.Market.ScrollTracked(it.TemplateID) {
				held[it.TemplateID] += int32(it.Count)
			}
		}
	}
	if private.Known != w.whKnown {
		w.seen = false
	}
	w.whKnown = private.Known
	if w.d.Trade.Hand().Claim != 0 {
		w.handUntil = now.Add(demandGap)
	}
	if w.seen && !now.Before(w.handUntil) {
		for item, n := range held {
			if n > w.held[item] {
				w.d.Market.NoteFound(item, now)
			}
		}
	}
	w.held, w.seen = held, true
}
