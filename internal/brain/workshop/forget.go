package workshop

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// Room in a full recipe book (#1614, owner decision 2026-12-28; docs/new-brain/workshop.md). A
// workshop with a full page deletes a recipe EnoughKnowers other workshops or more know, to learn a
// short one it lacks or an intermediate its book waits for that no monster gives: one deletion for one learn, the scroll in the bag first. What it never deletes
// is keptRecipes; which one goes, the board's registry says under its lock
// (StoreRegistry.HoldForget), so that two workshops never delete a recipe on the same count.
//
// Pacing: the destroy frame is the recipe errand's (crafting's rule "recipe"). The server has no
// flood gate for RequestRecipeBookDestroy, so the bounds are the frame pacer, one frame per answer
// (crafting's recipeReplyTimeout), learnRetry after an attempt that added nothing, and a page with a
// free place, which asks for no other deletion.

// rosterSettle is how long after its session's start a workshop deletes nothing (#1653): the roster
// counts only the books published so far, so a recipe many know looks short while the fleet logs in
// under its pacing. The home run of 2026-12-28 logged its workshops in over 5 minutes.
const rosterSettle = 10 * time.Minute

// forgetting is the deletion Room asked for: the recipe to learn in the freed place and how many
// other workshops know the recipe that goes.
type forgetting struct {
	recipe  int32
	knowers int
}

// keptCache is keptRecipes' last reading: the book and craft levels it was read at, when it is read
// again, and the recipes.
type keptCache struct {
	book            uint64
	dwarven, common int32
	next            time.Time
	ids             map[int32]bool
}

// keptNow is keptRecipes at now: read again once demandGap passed, when the book or a craft level
// changed, or at once when fresh is set.
func (w *Workshop) keptNow(now time.Time, fresh bool) map[int32]bool {
	c := &w.kept
	book, dwarven, common := view.BookSum(&w.d.World.Recipes), view.CraftLevel(w.d.World, true), view.CraftLevel(w.d.World, false)
	if fresh || c.ids == nil || !now.Before(c.next) || book != c.book || dwarven != c.dwarven || common != c.common {
		*c = keptCache{book: book, dwarven: dwarven, common: common, next: now.Add(demandGap), ids: w.keptRecipes(now)}
	}
	return c.ids
}

// keptRecipes are the recipes of the book never deleted: a shot the workshop sells from; an
// intermediate no other recipe of the book makes, of the whole chain (view.ChainItems) of a recipe
// of the book, of the bot's own project, of a hand-over or of the board's demand, so that no chain
// loses a step; the best crafts learned gear targets, the pieces the craft step makes first; a
// recipe one of whose own parts the workshop holds, a piece being collected; the bot's own project's
// recipe; the recipe of a project's hand-over on the board; and what the board's demand names. The
// chain of the recipe being learned stays too (view.Shelf.VictimsFor).
func (w *Workshop) keptRecipes(now time.Time) map[int32]bool {
	m := w.d.Cfg.Travel
	recipes := m.Recipes()
	book := slices.Concat(w.d.World.Recipes.Dwarven, w.d.World.Recipes.Common)
	kept := make(map[int32]bool)
	makers := make(map[int32]int)
	for _, id := range book {
		makers[recipes[id].Product.ItemID]++
	}
	// The recipes whose whole chain stays.
	roots := slices.Clone(book)
	held := view.CraftStock(w.d.World, w.d.Persona, m)
	for _, r := range w.errand().Private().Contents {
		held[r.TemplateID] += int64(r.Count)
	}
	parts := w.partItems()
	for _, id := range book {
		if view.WorkshopShot(m, recipes[id].Product.ItemID) {
			kept[id] = true
		}
		for _, g := range recipes[id].Materials {
			if parts[g.ItemID] && held[g.ItemID] > 0 {
				kept[id] = true
			}
		}
	}
	n := 0
	for _, t := range craftplan.Targets(w.input(map[int32]int64{}, map[int32]int64{}), w.Gear()) {
		if n == crafts {
			break
		}
		if t.Learned && !view.WorkshopShot(m, t.Product) {
			kept[t.Recipe] = true
			n++
		}
	}
	if f := w.hooks.ProjectRecipe; f != nil {
		kept[f()] = true
		roots = append(roots, f())
	}
	board := w.d.Market.Board(now)
	for _, h := range board.Handovers() {
		// A sale post (a price) is a scroll on its way to a workshop, no order for the recipe.
		if h.Item() == 0 && h.Price() <= 0 {
			kept[h.Recipe()] = true
			roots = append(roots, h.Recipe())
		}
	}
	for _, d := range board.Demand() {
		kept[d.Recipe()] = true
		roots = append(append(roots, d.Recipe()), w.madeByProduct()[d.Item()]...)
		for _, id := range book {
			if recipes[id].Product.ItemID == d.Item() {
				kept[id] = true
			}
		}
	}
	chain := view.ChainItems(recipes, w.madeByProduct(), roots...)
	for _, id := range book {
		if p := recipes[id].Product.ItemID; chain[p] && makers[p] == 1 {
			kept[id] = true
		}
	}
	return kept
}

// madeByProduct lists the travel map's recipes by product, built on first use.
func (w *Workshop) madeByProduct() map[int32][]int32 {
	if w.madeBy == nil {
		w.madeBy = make(map[int32][]int32)
		for id, r := range w.d.Cfg.Travel.Recipes() {
			w.madeBy[r.Product.ItemID] = append(w.madeBy[r.Product.ItemID], id)
		}
	}
	return w.madeBy
}

// partItems are the parts of the travel map's recipes, built on first use: a material the recipes of
// one product alone take, that no recipe makes and no spawned merchant sells.
func (w *Workshop) partItems() map[int32]bool {
	if w.parts != nil {
		return w.parts
	}
	m := w.d.Cfg.Travel
	of, made := make(map[int32]int32), make(map[int32]bool)
	for _, r := range m.Recipes() {
		made[r.Product.ItemID] = true
		for _, g := range r.Materials {
			// The one product that takes it, -1 once a second one does.
			if p, ok := of[g.ItemID]; ok && p != r.Product.ItemID {
				of[g.ItemID] = -1
			} else {
				of[g.ItemID] = r.Product.ItemID
			}
		}
	}
	w.parts = make(map[int32]bool)
	for item, p := range of {
		if p != -1 && item != adenaID && !made[item] && !m.SpawnedSold()[item] {
			w.parts[item] = true
		}
	}
	return w.parts
}

// given reports whether a monster drops or spoils item (view.Shelf.Given). The travel map's drops
// are read on first use.
func (w *Workshop) given(item int32) bool {
	if w.dropped == nil {
		w.dropped = make(map[int32]bool)
		for _, drops := range w.d.Cfg.Travel.Drops() {
			for _, x := range drops {
				w.dropped[x.Item()] = true
			}
		}
	}
	return w.dropped[item]
}

// newShelf is the workshop's book against the board's roster at now, before its deletions.
func (w *Workshop) newShelf(now time.Time) view.Shelf {
	return view.NewShelf(w.d.World, w.d.Cfg.Travel, w.d.Market.Board(now).Roster()).Given(w.given)
}

// makingRoom is shelf with the deletions of a full page (view.Shelf.MakingRoom), over the recipes
// kept at now; fresh reads them anew. Before the roster settled (rosterSettle) it has none, so a full
// page takes no scroll: none is bought, wanted, hunted or deleted for.
func (w *Workshop) makingRoom(shelf view.Shelf, now time.Time, fresh bool) view.Shelf {
	if now.Before(w.settled) || !shelf.Full(true) && !shelf.Full(false) {
		return shelf
	}
	var kept map[int32]bool
	return shelf.MakingRoom(func(id int32) bool {
		if kept == nil {
			kept = w.keptNow(now, fresh)
		}
		return kept[id]
	}, w.madeByProduct())
}

// Room is asked before the scroll is used, the book's pages known (crafting's Hooks.WorkshopRoom):
// the recipe to delete first, on the dwarven (else common) page, so that the page has a place for
// the scroll's recipe, 0 when it needs none. ok false: the page is full and nothing may go now (the
// make loop runs, no recipe is left to delete, or others hold the deletions), so the scroll is not
// used and stays. A recipe it names is held on the board until Forgot, or until the workshop's
// roster entry lacks it. Off: none needed.
func (w *Workshop) Room(scroll int32) (victim int32, dwarven, ok bool) {
	if !w.workshops() || w.d.Cfg.Travel.Recipes() == nil {
		return 0, false, true
	}
	recipes, ids := w.d.Cfg.Travel.Recipes(), w.scrollsOf()[scroll]
	if slices.ContainsFunc(ids, w.learnable) {
		return 0, false, true
	}
	full := func(id int32) bool {
		r, book := recipes[id], &w.d.World.Recipes
		lvl := view.CraftLevel(w.d.World, r.Dwarven)
		return !book.Has(id) && lvl > 0 && r.Level <= lvl && view.PageFull(w.d.World, recipes, slices.Concat(book.Dwarven, book.Common), r.Dwarven)
	}
	if reg := w.d.Cfg.Market; reg != nil {
		now := w.now()
		shelf := w.makingRoom(w.newShelf(now), now, true)
		for _, id := range ids {
			// The make loop's plan is of the book as it was: nothing goes under it.
			if !shelf.MakesRoom(id) || w.d.Crafting.Own() {
				continue
			}
			on := recipes[id].Dwarven
			v, knowers := reg.HoldForget(w.d.World.Self.ObjectID, shelf.VictimsFor(id), view.EnoughKnowers, now)
			if v != 0 {
				w.forget = forgetting{recipe: id, knowers: knowers}
				return v, on, true
			}
		}
	}
	return 0, false, !slices.ContainsFunc(ids, full)
}

// Forgot tells how the deletion Room asked for went (crafting's Hooks.WorkshopForgot): gone, the
// server's page lacks victim, so the roster entry is published at once and the scroll is learned
// first; else the recipe stayed, or no frame went, and the hold ends. Off: nothing.
func (w *Workshop) Forgot(victim, scroll int32, gone bool) {
	if !w.workshops() || w.d.Cfg.Market == nil {
		return
	}
	if !gone {
		w.d.Cfg.Market.ReleaseForget(w.d.World.Self.ObjectID)
		return
	}
	w.roomScroll = scroll
	w.info("workshop recipe deleted", "recipe", victim, "known_by", w.forget.knowers, "learning", w.forget.recipe, "scroll", scroll)
	w.publishRoster(w.now())
}

// waitedFirst is the scroll of can, sorted, to learn first: the first that teaches a recipe whose
// product something the workshops wait for (a material a target of the C grade or better of this one
// lacks, Waits, or an item wanted on the board), else the first.
func (w *Workshop) waitedFirst(can []int32) int32 {
	waited := make(map[int32]bool)
	for _, wt := range w.Waits() {
		for _, g := range wt.Lacks {
			waited[g.ItemID] = true
		}
	}
	for item := range w.d.Market.Board(w.now()).HuntTotals() {
		waited[item] = true
	}
	recipes := w.d.Cfg.Travel.Recipes()
	for _, s := range can {
		if slices.ContainsFunc(w.scrollsOf()[s], func(id int32) bool { return waited[recipes[id].Product.ItemID] }) {
			return s
		}
	}
	return can[0]
}
