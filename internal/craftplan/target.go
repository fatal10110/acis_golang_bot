package craftplan

import (
	"cmp"
	"maps"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Target is a product a crafter outside a clan aims at
// (docs/crafter-market.md, section 2).
type Target struct {
	Product int32
	// Recipe makes Product and Scroll is that recipe's scroll.
	Recipe, Scroll int32
	// Learned reports Recipe is in the book. A target not learned is a
	// recipe target: Scroll is what to hunt or buy.
	Learned bool
	// Value is one craft's worth: Product's reference price times the
	// count the recipe makes times its demand weight.
	Value int64
}

// Targets lists, best value first, every product of gear made by a recipe
// whose level the crafter's craft level reaches now or at its next level.
// gear maps each candidate product (the caller's weapon and armor
// templates, and the shots it sells; craftplan has no item kinds) to its demand weight from the
// market board, 1 for a product nobody asks for. A product made by several
// recipes is one target: a recipe in the book first, then the surer one,
// then the lower id.
func Targets(in Input, gear map[int32]int64) []Target {
	book := map[int32]bool{}
	for _, id := range in.Book {
		book[id] = true
	}
	best := map[int32]Target{}
	rate := map[int32]int32{}
	for _, id := range slices.Sorted(maps.Keys(in.Recipes)) {
		r := in.Recipes[id]
		weight, ok := gear[r.Product.ItemID]
		lvl := in.CommonLevel
		if r.Dwarven {
			lvl = in.DwarvenLevel
		}
		if !ok || lvl <= 0 || r.Level > lvl+1 || r.SuccessRate <= 0 || r.Product.Count <= 0 {
			continue
		}
		t := Target{
			Product: r.Product.ItemID, Recipe: r.ID, Scroll: r.ScrollID, Learned: book[r.ID],
			Value: int64(in.Prices[r.Product.ItemID]) * int64(r.Product.Count) * weight,
		}
		old, seen := best[t.Product]
		if seen && (old.Learned && !t.Learned || old.Learned == t.Learned && rate[t.Product] >= r.SuccessRate) {
			continue
		}
		best[t.Product], rate[t.Product] = t, r.SuccessRate
	}
	out := slices.Collect(maps.Values(best))
	slices.SortFunc(out, func(a, b Target) int {
		return cmp.Or(cmp.Compare(b.Value, a.Value), cmp.Compare(a.Product, b.Product))
	})
	return out
}

// Need is a chain's demand on the stock.
type Need struct {
	// Steps run in order, bottom-up, as a Chain's: every intermediate the
	// stock does not hold is crafted from below.
	Steps []Step
	// Takes is what the chain uses of the stock (inventory, then the
	// warehouse or Stock), by item id.
	Takes []datapack.Ingredient
	// Lacks is the shortfall: the base materials the stock does not hold,
	// by item id. A base material is an item no 100 % recipe of the book
	// at its craft level makes.
	Lacks []datapack.Ingredient
	// Work is the nodes the plan visited; Exhausted reports it stopped at
	// Config.MaxWork, with Steps, Takes and Lacks incomplete.
	Work      int
	Exhausted bool
}

// Shortfall plans times crafts of recipe from the stock, the way Build
// resolves a chain (intermediates crafted from below, a step yielding more
// than its need crediting the leftover), but records what nothing covers
// instead of failing. The top step is recipe whether or not it is in the
// book; the steps under it are the 100 % recipes in.Book holds at
// in.DwarvenLevel and in.CommonLevel within in.MaxMP, so a workshop's
// book and levels plan its customer's chain. Items without a reference
// price are used as an order's chain uses them; adena is never taken
// (D19), only listed in Lacks. It returns false for a recipe not in
// in.Recipes or times under 1.
func Shortfall(in Input, cfg Config, recipe int32, times int64) (Need, bool) {
	r, ok := in.Recipes[recipe]
	if !ok || times < 1 {
		return Need{}, false
	}
	p := newPlanner(in, cfg)
	p.short = true
	e, _ := p.chain(r, times, true)
	takes := maps.Clone(p.pool.invUsed)
	for id, n := range p.pool.whUsed {
		takes[id] += n
	}
	return Need{
		Steps: e.chain.Steps, Takes: ingredients(takes), Lacks: ingredients(p.pool.lack),
		Work: p.work, Exhausted: p.exhausted,
	}, true
}
