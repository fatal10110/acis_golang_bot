package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The armor intermediates spec's seam (spec_armor_intermediates_test.go, #1580): the Crafted
// Leather's recipe (41 of the shipped datapack, Create Item 4, 40 MP: four Cord, four Leather and
// four Coal) and its scroll, beside ArmorChainTravel's Mithril Boots.
const (
	ArmorLeatherRecipe int32 = 41
	ArmorLeatherScroll int32 = 2148
	ArmorCord          int32 = 1884
	ArmorPlainLeather  int32 = 1882
	ArmorCoal          int32 = 1870
)

// ArmorIntermediatesTravel is ArmorChainTravel with the recipe of the Crafted Leather.
func ArmorIntermediatesTravel() *TravelMap {
	m := ArmorChainTravel()
	m.recipes[ArmorLeatherRecipe] = datapack.Recipe{
		ID: ArmorLeatherRecipe, ScrollID: ArmorLeatherScroll, Level: 4, MPCost: 40, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: ArmorCord, Count: 4}, {ItemID: ArmorPlainLeather, Count: 4}, {ItemID: ArmorCoal, Count: 4}},
		Product:   datapack.Ingredient{ItemID: ArmorLeather, Count: 1},
	}
	m.craftItems = indexCraftItems(m.recipes)
	m.prices[ArmorCord], m.prices[ArmorPlainLeather], m.prices[ArmorCoal] = 325, 900, 30
	return m
}

// BoardWantPrice is the highest price a workshop wants item at on r at now, 0 for none.
func BoardWantPrice(r *StoreRegistry, item int32, now time.Time) int64 {
	v, _ := r.Snapshot(0, now)
	var most int64
	for _, w := range v.wants {
		if w.item == item {
			most = max(most, w.price)
		}
	}
	return most
}
