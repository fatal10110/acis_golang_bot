package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The chain depth spec's seam (spec_chain_depth_test.go, #1593): the recipes of the Leather (25 of
// the shipped datapack: six Animal Skin) and of the Cord (26: twenty of it from two Steel and 25
// Thread), and their scrolls, under ArmorIntermediatesTravel's Crafted Leather.
const (
	ArmorLeatherMatScroll int32 = 1814
	ArmorCordScroll       int32 = 1817
)

// ArmorChainDepthTravel is ArmorIntermediatesTravel with those two recipes.
func ArmorChainDepthTravel() *TravelMap {
	m := ArmorIntermediatesTravel()
	m.recipes[25] = datapack.Recipe{
		ID: 25, ScrollID: ArmorLeatherMatScroll, Level: 1, MPCost: 15, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: 1867, Count: 6}}, Product: datapack.Ingredient{ItemID: ArmorPlainLeather, Count: 1},
	}
	m.recipes[26] = datapack.Recipe{
		ID: 26, ScrollID: ArmorCordScroll, Level: 2, MPCost: 30, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: 1880, Count: 2}, {ItemID: 1868, Count: 25}}, Product: datapack.Ingredient{ItemID: ArmorCord, Count: 20},
	}
	m.craftItems = indexCraftItems(m.recipes)
	return m
}
