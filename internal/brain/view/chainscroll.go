package view

import (
	"maps"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// ChainScrolls are the recipes of the intermediates a gear recipe lacks that the workshop could
// learn (#1580): an item that is a direct material of recipe (Crafted Leather and High Grade Suede
// of the Mithril Boots), that need (craftplan.Shortfall of recipe from in's stock) lists in its
// Lacks, and that a recipe of in.Recipes the book does not hold makes. The recipe unlocks it when
// the planner, handed the book with that recipe added, no longer lacks the item (its craft level,
// its success rate and the max MP are the planner's own); a recipe that does not stays out, so a
// scroll the workshop cannot use is never wanted. One level only: what that recipe's own materials
// lack (the Cord and the Leather of the Crafted Leather) are base materials, not scrolls.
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
	ids := slices.Sorted(maps.Keys(in.Recipes))
	var out []craftplan.Target
	for _, g := range need.Lacks {
		if !direct[g.ItemID] {
			continue
		}
		for _, id := range ids {
			r := in.Recipes[id]
			if r.Product.ItemID != g.ItemID {
				continue
			}
			with := in
			with.Book = append(slices.Clone(in.Book), id)
			after, ok := craftplan.Shortfall(with, cfg, recipe, 1)
			if !ok || after.Exhausted || slices.ContainsFunc(after.Lacks, func(l datapack.Ingredient) bool { return l.ItemID == g.ItemID }) {
				continue
			}
			out = append(out, craftplan.Target{Product: g.ItemID, Recipe: id, Scroll: r.ScrollID, Value: int64(in.Prices[g.ItemID]) * int64(g.Count)})
			break
		}
	}
	return out
}
