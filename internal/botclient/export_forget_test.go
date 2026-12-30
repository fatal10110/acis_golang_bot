package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// ArmorOldRecipe is a recipe of ArmorForgetTravel whose product nothing takes: one a workshop may
// delete from its book.
const ArmorOldRecipe int32 = 7

// ArmorForgetTravel is ArmorIntermediatesTravel with ArmorOldRecipe beside its recipes.
func ArmorForgetTravel() *TravelMap {
	m := ArmorIntermediatesTravel()
	m.recipes[ArmorOldRecipe] = datapack.Recipe{
		ID: ArmorOldRecipe, ScrollID: 7777, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: ArmorCoal, Count: 1}},
		Product:   datapack.Ingredient{ItemID: 7778, Count: 1},
	}
	m.craftItems = indexCraftItems(m.recipes)
	return m
}

// ArmorForgetDroppedTravel is ArmorForgetTravel with a monster that drops the Crafted Leather, so
// that the book never waits for its recipe.
func ArmorForgetDroppedTravel() *TravelMap {
	m := ArmorForgetTravel()
	if m.drops == nil {
		m.drops = make(map[int32][]ItemDrop)
	}
	m.drops[1] = append(m.drops[1], ItemDrop{item: ArmorLeather, each: 0.1})
	return m
}
