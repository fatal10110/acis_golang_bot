package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The rest rule's seam: the skills and the class its specs play, and the
// travel map of a clan crafter, whose craft starts a rest itself.

// The skills of the support kit the rest specs give a persona, the toggles
// the sit switches off first and Relax, and the class that has Soul Cry.
const (
	SkillWindStrike = skillWindStrike
	SkillChillFlame = skillChillFlame
	SkillLifeDrain  = skillLifeDrain
	SkillBattleHeal = skillBattleHeal
	SkillRelax      = skillRelax
	SkillSoulCry    = skillSoulCry
	ClassOrcMystic  = classOrcMystic
	ClanWarehouse   = clanWarehouseType
)

// The one recipe of RestCraftTravel: it makes an item of RestMaterial
// for RestRecipeMP MP.
const (
	RestRecipe         int32 = 9001
	RestMaterial       int32 = 1869
	restProduct        int32 = 1880
	RestRecipeMP       int32 = 40
	restRecipeScrollID int32 = 9002
)

// RestCraftTravel is the game data of a clan crafter with that one recipe
// and a warehouse keeper spawned 300 east.
func RestCraftTravel() *TravelMap {
	recipes := map[int32]datapack.Recipe{RestRecipe: {
		ID: RestRecipe, ScrollID: restRecipeScrollID, Level: 1, MPCost: RestRecipeMP, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: RestMaterial, Count: 2}}, Product: datapack.Ingredient{ItemID: restProduct, Count: 1},
	}}
	return &TravelMap{
		spawns: map[int32][]Point{keeperNPC: {{X: 300}}}, keepers: map[int32]bool{keeperNPC: true},
		recipes: recipes, craftItems: indexCraftItems(recipes), prices: map[int32]int32{RestMaterial: 10, restProduct: 100},
	}
}
