package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// SaleShotRcp is the shot recipe of SaleShotTravel.
const SaleShotRcp int32 = 20

// SaleShotTravel is StoreWorkshopTravel with ShotStockWeapon and the recipe of
// its shot, Soulshot D at a reference price of 10, as a learned target (#1777).
func SaleShotTravel() *TravelMap {
	m := StoreWorkshopTravel()
	SetShotStockWeapon(m)
	m.recipes[SaleShotRcp] = datapack.Recipe{
		ID: SaleShotRcp, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 3}}, Product: datapack.Ingredient{ItemID: 1463, Count: 156},
	}
	m.craftItems = indexCraftItems(m.recipes)
	m.prices[1463] = 10
	return m
}
