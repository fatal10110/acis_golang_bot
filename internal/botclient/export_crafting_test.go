package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The crafting specs' seam: the game data of the craft orders and the cycle's
// specs, and the names of what they read frames with.

// The products of CraftOrderTravel: Steel (the one recipe of RestCraftTravel)
// and Mithril Ore, a level 5 dwarven recipe whose book entry the bots lack.
const (
	CraftProduct     = restProduct
	CraftHighProduct = craftHighProduct
	CraftHighRecipe  = craftHighRecipe
	// CraftRecipeScroll is the scroll of RestRecipe, the Steel recipe.
	CraftRecipeScroll = restRecipeScrollID
)

const (
	craftHighProduct int32 = 1876
	craftHighRecipe  int32 = 9003
)

// CraftOrderTravel is RestCraftTravel with a second recipe, Mithril Ore, of
// Create Item level 5, and the names of both products, so a craft order
// ("craft steel 3") names an item the clan crafter can plan.
func CraftOrderTravel() *TravelMap {
	m := RestCraftTravel()
	m.recipes[craftHighRecipe] = datapack.Recipe{
		ID: craftHighRecipe, Level: 5, MPCost: 10, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: RestMaterial, Count: 1}}, Product: datapack.Ingredient{ItemID: craftHighProduct, Count: 1},
	}
	m.craftItems = indexCraftItems(m.recipes)
	m.products, m.itemNames = indexProductNames(m.recipes, nil, map[int32]datapack.EtcItem{
		restProduct: {ID: restProduct, Name: "Steel"}, craftHighProduct: {ID: craftHighProduct, Name: "Mithril Ore"},
	})
	return m
}

// The crystallizing's names: the skill whose level bounds the grade, the
// system message that answers a crystallize, and the gear of CraftCrystalTravel
// (a D weapon whose crystals are worth more than it) and its crystals.
const (
	CraftCrystallizeSkill = skillCrystallize
	CraftMsgCrystallized  = msgItemCrystallized
	// CraftMsgCrystallizeLevelTooLow is the answer to a crystallize the skill's
	// level does not allow.
	CraftMsgCrystallizeLevelTooLow = msgCrystallizeLevelTooLow
	CraftWeapon                    = czWeapon
	CraftCrystals                  = crystalD
	CraftCrystalCount              = 1170
)

// CraftCrystalTravel is CraftOrderTravel with the crystallize tests' gear: the
// D weapon CraftWeapon, whose CraftCrystalCount crystals are worth more than
// it, and a soulshot recipe that uses crystals, so they are craft items.
func CraftCrystalTravel() *TravelMap {
	m, cz := CraftOrderTravel(), czMap()
	m.crystals, m.weights = cz.crystals, cz.weights
	for id, p := range cz.prices {
		m.prices[id] = p
	}
	m.recipes[20] = shotRecipes[20]
	m.craftItems = indexCraftItems(m.recipes)
	return m
}

// CraftFarKeeperTravel is CraftOrderTravel with its warehouse keeper spawned
// x east, out of sight of a bot at the origin.
func CraftFarKeeperTravel(x int32) *TravelMap {
	m := CraftOrderTravel()
	m.spawns = map[int32][]Point{keeperNPC: {{X: x}}}
	return m
}
