package workshop

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// input is the planner's own-stock input (view.WorkshopInput) over inventory and stock.
func (w *Workshop) input(inventory, stock map[int32]int64) craftplan.Input {
	return view.WorkshopInput(w.d.World, w.d.Persona, w.d.Cfg.Travel, inventory, stock)
}

// Gear is the targets' candidate products (craftplan.Targets): the travel map's weapons and armor,
// any grade (D57 Q7), each weighted 1 plus the market board's demand pieces naming it, and the
// shots no spawned merchant sells (view.WorkshopShot), weighted 1. It is the workshop's
// Hooks.WorkshopGear of the spots and the market. Off: none.
func (w *Workshop) Gear() map[int32]int64 {
	if !w.workshops() {
		return nil
	}
	m := w.d.Cfg.Travel
	gear := make(map[int32]int64, len(m.Gear()))
	for id := range m.Gear() {
		gear[id] = 1
	}
	for id := range view.ShotTable(m) {
		if view.WorkshopShot(m, id) {
			gear[id] = 1
		}
	}
	for _, d := range w.d.Market.Board(w.now()).Demand() {
		if _, ok := gear[d.Item()]; ok {
			gear[d.Item()]++
		}
	}
	return gear
}

// keepSets are the keep hook's sets, computed again when the book or a craft level changed: for
// every learned target, the materials of its chain planned from no stock, so the base ones are
// its shortfall (workshopKeep).
func (w *Workshop) keepSets(now time.Time) keepSets {
	m, book := w.d.Cfg.Travel, &w.d.World.Recipes
	key := keepKey{
		book:         view.BookSum(book),
		dwarvenLevel: view.CraftLevel(w.d.World, true), commonLevel: view.CraftLevel(w.d.World, false),
	}
	if w.planned && w.planKey == key {
		return w.keep
	}
	w.planned, w.planKey = true, key
	k := keepSets{materials: make(map[int32]bool), base: make(map[int32]bool), products: make(map[int32]bool), crystals: make(map[int32]int64)}
	in := w.input(map[int32]int64{}, map[int32]int64{})
	for _, t := range craftplan.Targets(in, w.Gear()) {
		if !t.Learned {
			continue
		}
		k.products[t.Product] = true
		need, ok := craftplan.Shortfall(in, craftplan.DefaultConfig(), t.Recipe, 1)
		if !ok {
			continue
		}
		for _, g := range need.Lacks {
			if g.ItemID != adenaID {
				k.materials[g.ItemID], k.base[g.ItemID] = true, true
			}
			if soldCrystal(g.ItemID) {
				k.crystals[g.ItemID] += int64(g.Count)
			}
		}
		for _, s := range need.Steps {
			for _, g := range m.Recipes()[s.Recipe].Materials {
				if g.ItemID != adenaID {
					k.materials[g.ItemID] = true
				}
			}
		}
	}
	w.keep = k
	return k
}

// soldCrystal reports whether template t is Crystal D or C, the crystals the workshop sells.
func soldCrystal(t int32) bool { return t == botclient.CrystalD || t == botclient.CrystalC }

// scrollsOf maps each recipe scroll template to the recipes it teaches, built on first use.
func (w *Workshop) scrollsOf() map[int32][]int32 {
	if w.scrolls == nil {
		w.scrolls = make(map[int32][]int32)
		recipes := w.d.Cfg.Travel.Recipes()
		for _, id := range slices.Sorted(maps.Keys(recipes)) {
			if s := recipes[id].ScrollID; s != 0 {
				w.scrolls[s] = append(w.scrolls[s], id)
			}
		}
	}
	return w.scrolls
}

// recipeScroll reports whether template t is a recipe scroll of the travel map.
func (w *Workshop) recipeScroll(t int32) bool {
	_, ok := w.scrollsOf()[t]
	return ok
}

// keptHold is the workshop's keep hook's answer for item it but for the gear it keeps to
// crystallize (crystalLoot): the persona's own hook's (holds), kept as well by hold.
func (w *Workshop) keptHold(world *botclient.World, it Item) Hold {
	var h Hold
	if w.holds != nil {
		h = w.holds(world, it)
	}
	h.Keep = h.Keep || w.hold(it)
	return h
}

// hold is the workshop's keep hook (docs/crafter-market.md section 2): every recipe scroll,
// learnable or not (one it cannot register is stock to sell, D57 Q5), every material of a learned
// target's chain, the learned targets' products until listed or released to crystallize
// (crafting's Released), and Crystal D and C (soldCrystal), which a target's chain takes or the
// sell store lists, so neither the merchant's sale (junk) nor the overweight drop gives them
// away.
func (w *Workshop) hold(it Item) bool {
	if !w.workshops() || w.d.Cfg.Travel.Recipes() == nil {
		return false
	}
	t := it.TemplateID
	k := w.keepSets(w.now())
	return soldCrystal(t) || w.recipeScroll(t) || k.materials[t] || k.products[t] && !w.d.Crafting.Released(it)
}

// crystalLoot reports whether the workshop's keep hook keeps gear item it for the craft step to
// crystallize (#948): its crystals worth more than it at the bot's Crystallize level and no
// customer asking for it on the market board. The hook keeps it so neither the merchant's sale of
// junk, a store sale nor the overweight drop takes the looted D-grade piece before the town
// spell's craft step, which crystallizes it unless the gear errand wears it next (unwantedGear).
// A planned exchange's gear ingredient (the Crystal C batch's swords, #982) is kept for the
// exchange, not to crystallize.
func (w *Workshop) crystalLoot(it Item) bool {
	return w.crystalWorth(it) && !w.d.Multisell.Keeps(it.TemplateID)
}

// crystalWorth is crystalLoot but for the planned exchange: gear item it's crystals worth more
// than it at the bot's Crystallize level and no customer asking for it on the market board.
func (w *Workshop) crystalWorth(it Item) bool {
	if !w.workshops() {
		return false
	}
	if _, ok := w.d.Cfg.Travel.WorthCrystallizing(it.TemplateID, w.d.World.Skills[skillCrystallize].Level); !ok {
		return false
	}
	return !slices.ContainsFunc(w.d.Market.Board(w.now()).Demand(), func(d botclient.MarketDemand) bool { return d.Item() == it.TemplateID })
}

// unwantedGear reports whether the workshop crystallizes gear item it (docs/crafter-market.md
// section 1, step 2): gear its keep hook keeps to crystallize (crystalLoot: D-grade from the
// Artisan on, C-grade from the Warsmith on, and no customer asking for it on the market board)
// that nothing else keeps (keptHold: a learned target's product or material, a scroll, the
// persona's own hook), the gear errand does not wear next and the bot does not hold to fall
// back to (gear's KeepsFallback, one carried object: the other copies are crystallized).
func (w *Workshop) unwantedGear(it Item) bool {
	return w.crystalLoot(it) && !w.keptHold(w.d.World, it).Keep && !w.d.Gear.WearsNext(it) && !w.d.Gear.KeepsFallback(it)
}

// learnable reports whether the bot can register recipe id: not in the book, its craft at the
// recipe's level or above, a place left on its page.
func (w *Workshop) learnable(id int32) bool {
	return view.Learnable(w.d.World, w.d.Cfg.Travel.Recipes(), id)
}

// Learn is the workshop's recipe scroll for rule "recipe", 0 for none: a carried scroll of a recipe
// not in the book whose level its craft reaches, with room on its page or one it can make by deleting
// a recipe (view.Shelf.MakesRoom, #1614), and not refused this session. The scroll a recipe was just
// deleted for comes first, then one of a recipe something the workshops wait for needs (waited),
// then the lowest template. last is the errand's last attempt: a lasting refusal marks its scroll
// refused; a passing one (the book open refused mid-cast, the book locked by an open manufacture
// store) leaves it to the errand's next attempt, after learnRetry. It is crafting's
// Hooks.WorkshopLearn. Off: 0.
func (w *Workshop) Learn(last botclient.LearnResult) int32 {
	if !w.workshops() || w.d.Cfg.Travel.Recipes() == nil {
		return 0
	}
	if last.Outcome == botclient.LearnRefused && last.Scroll != 0 && slices.Contains(learnLasting, last.Msg) {
		if w.refused == nil {
			w.refused = make(map[int32]bool)
		}
		w.refused[last.Scroll] = true
	}
	scrolls := w.scrollsOf()
	carried := make(map[int32]bool)
	for _, it := range w.d.World.Inventory.Items {
		if _, ok := scrolls[it.TemplateID]; ok && !w.refused[it.TemplateID] {
			carried[it.TemplateID] = true
		}
	}
	var shelf view.Shelf
	read := false
	registrable := func(id int32) bool {
		if w.learnable(id) {
			return true
		}
		if w.d.World.Recipes.Has(id) {
			return false
		}
		if !read {
			shelf, read = w.Shelf(), true
		}
		return shelf.MakesRoom(id)
	}
	var can []int32
	for _, s := range slices.Sorted(maps.Keys(carried)) {
		if slices.ContainsFunc(scrolls[s], registrable) {
			can = append(can, s)
		}
	}
	switch {
	case len(can) == 0:
		return 0
	case slices.Contains(can, w.roomScroll):
		return w.roomScroll
	case len(can) == 1:
		return can[0]
	}
	return w.waitedFirst(can)
}

// BuysScroll reports whether the workshop buys recipe scroll t on sale (trade's
// Hooks.BuysScroll): it neither carries one nor had it refused, and one recipe it teaches is taken by
// its shelf (Shelf: enough others do not know it, #1614) and learnable now or at the next craft level
// (view.LearnableBy), as its targets are, or learnable now by deleting a recipe; the sell
// store keeps a scroll one level up until the craft reaches it. The present brain's buysScroll
// sits in scrollsale.go beside the project's, but reads only the workshop's own state (the
// refused scrolls and the recipes' scrolls), so it is the workshop's here. Off: false.
func (w *Workshop) BuysScroll(t int32) bool {
	if !w.workshops() || w.d.Cfg.Travel.Recipes() == nil {
		return false
	}
	if view.Carried(w.d.World, t) > 0 || w.refused[t] {
		return false
	}
	shelf := w.Shelf()
	return slices.ContainsFunc(w.scrollsOf()[t], func(id int32) bool {
		return shelf.Takes(id) && (shelf.MakesRoom(id) || view.LearnableBy(w.d.World, w.d.Cfg.Travel.Recipes(), id, 1))
	})
}

// Shelf is the workshop's book against the board's roster (view.Shelf): the recipes whose scroll it
// wants, hunts and buys (market's and spots' Hooks.Shelf), on a full page those it makes room for by
// deleting a recipe it does not keep (kept, read once per demandGap). Off, and without a board, it
// takes every recipe.
func (w *Workshop) Shelf() view.Shelf {
	if !w.workshops() || w.d.Cfg.Market == nil {
		return view.Shelf{}
	}
	now := w.now()
	return w.makingRoom(view.NewShelf(w.d.World, w.d.Cfg.Travel, w.d.Market.Board(now).Roster()), now, false)
}
