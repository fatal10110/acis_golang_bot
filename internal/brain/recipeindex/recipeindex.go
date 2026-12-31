// Package recipeindex holds what the new brain derives from a travel map's recipes and is the same
// for every bot: one index a process, built once and never written after (#1733). It holds nothing
// of a bot.
package recipeindex

import (
	"maps"
	"slices"
	"sync"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Index is a travel map's recipes by what a bot looks them up by. Every bot of the process reads the
// same map and slices: no reader writes to them.
type Index struct {
	// Scrolls maps each recipe scroll template to the recipes it teaches, in id order.
	Scrolls map[int32][]int32
	// IDs is every recipe id, in order.
	IDs []int32
	// Inters are the scrolls of the ungraded intermediates: every recipe such a scroll teaches
	// makes a product with no crystal grade that is no weapon or armor, as the Crafted Leather
	// or the Mithril Alloy is.
	Inters map[int32]bool
}

// last is the index built last, of travel: a process has one travel map, so it is built once. mu
// guards both.
var (
	mu     sync.Mutex
	travel *botclient.TravelMap
	last   *Index
)

// Of is the index of tm's recipes. It is safe for concurrent use.
func Of(tm *botclient.TravelMap) *Index {
	mu.Lock()
	defer mu.Unlock()
	if last == nil || travel != tm {
		last, travel = build(tm.Recipes(), tm.Grades(), tm.Equipment()), tm
	}
	return last
}

// build is the index of recipes, grades the crystal grades of the item templates that have one and
// equipment the templates that are a weapon or armor. Its slices are clipped, so a reader's append
// does not write into what the others read.
func build(recipes map[int32]datapack.Recipe, grades map[int32]int, equipment map[int32]bool) *Index {
	x := &Index{Scrolls: make(map[int32][]int32), IDs: slices.Clip(slices.Sorted(maps.Keys(recipes))), Inters: make(map[int32]bool)}
	for _, id := range x.IDs {
		if s := recipes[id].ScrollID; s != 0 {
			x.Scrolls[s] = append(x.Scrolls[s], id)
		}
	}
	for s, ids := range x.Scrolls {
		x.Scrolls[s] = slices.Clip(ids)
		if !slices.ContainsFunc(ids, func(id int32) bool {
			p := recipes[id].Product.ItemID
			_, graded := grades[p]
			return graded || equipment[p]
		}) {
			x.Inters[s] = true
		}
	}
	return x
}
