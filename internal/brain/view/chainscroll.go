package view

import (
	"maps"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// ChainScrolls are the recipes of the intermediates a gear recipe lacks that the workshop could
// learn (#1580, #1593): an item of need.Lacks (craftplan.Shortfall of recipe from in's stock) that
// is a material of recipe (the Crafted Leather and the High Grade Suede of the Mithril Boots), or a
// material of an intermediate under it that need.Steps crafts (the Cord and the Leather of the
// Crafted Leather, once its recipe is in the book), and that a recipe of in.Recipes the book does
// not hold makes. The recipe unlocks it when the planner, handed the book with that recipe added,
// no longer lacks the item (its craft level, its success rate and the max MP are the planner's
// own); a recipe that does not stays out, so a scroll the workshop cannot use is never wanted.
//
// Two levels and no deeper (the Steel of the Cord stays a material): each level asks for one more
// recipe, a place on the book page and MP a craft, for a lack worth less than the one above, and
// is only as good as the two recipes over it; what lies under stays a material to buy or to hunt.
//
// Each target is the recipe's, Learned false, its Value the intermediate's reference price times
// the count a craft of recipe lacks: what the scroll saves a buy of (none, for a product with no
// reference price or a recipe with no scroll: scrollWant asks for no such scroll), in the order of
// need.Lacks.
func ChainScrolls(in craftplan.Input, cfg craftplan.Config, recipe int32, need craftplan.Need) []craftplan.Target {
	top, ok := in.Recipes[recipe]
	if !ok {
		return nil
	}
	direct := make(map[int32]bool, len(top.Materials))
	for _, g := range top.Materials {
		direct[g.ItemID] = true
	}
	// wanted are the lacks of the two levels: direct, and what the plan's intermediates of direct
	// are made of.
	wanted := maps.Clone(direct)
	for _, st := range need.Steps {
		if r := in.Recipes[st.Recipe]; direct[r.Product.ItemID] {
			for _, g := range r.Materials {
				wanted[g.ItemID] = true
			}
		}
	}
	var out []craftplan.Target
	for _, g := range need.Lacks {
		if !wanted[g.ItemID] {
			continue
		}
		var ids []int32
		for id, r := range in.Recipes {
			if r.Product.ItemID == g.ItemID {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		for _, id := range ids {
			with := in
			with.Book = append(slices.Clone(in.Book), id)
			after, ok := craftplan.Shortfall(with, cfg, recipe, 1)
			if !ok || after.Exhausted || slices.ContainsFunc(after.Lacks, func(l datapack.Ingredient) bool { return l.ItemID == g.ItemID }) {
				continue
			}
			out = append(out, craftplan.Target{Product: g.ItemID, Recipe: id, Scroll: in.Recipes[id].ScrollID, Value: int64(in.Prices[g.ItemID]) * int64(g.Count)})
			break
		}
	}
	return out
}
