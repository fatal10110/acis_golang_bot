package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// SpareRecipe is a level 1 dwarven recipe no workshop of the store specs has in its book, taught by
// SpareScroll, of reference price SpareScrollPrice.
const (
	SpareRecipe      int32 = 999
	SpareScroll      int32 = 6999
	SpareScrollPrice int32 = 1000
)

// SpareScrollTravel is StoreWorkshopTravel with SpareRecipe.
func SpareScrollTravel() *TravelMap {
	m := StoreWorkshopTravel()
	m.recipes[SpareRecipe] = datapack.Recipe{
		ID: SpareRecipe, ScrollID: SpareScroll, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: WorkshopOre, Count: 1}}, Product: datapack.Ingredient{ItemID: 998, Count: 1},
	}
	m.prices[SpareScroll] = SpareScrollPrice
	return m
}
