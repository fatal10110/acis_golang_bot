package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The armor chain spec's seam (spec_armor_chain_test.go, #1574): Mithril Boots,
// recipe 96 of the shipped datapack, as the workshop's target, with the ids, counts and
// reference prices of recipes.xml and the items, and a merchant that sells the
// Gemstone D.
const (
	ArmorBoots      int32 = 62
	ArmorRecipe     int32 = 96
	ArmorScroll     int32 = 2203
	ArmorDesign     int32 = 1958
	ArmorLeather    int32 = 1894
	ArmorSuede      int32 = 1885
	ArmorGemstoneD  int32 = 2130
	ArmorCrystalD   int32 = 1458
	ArmorGemPrice   int32 = 1000
	ArmorMerchant         = gearMerchant
	ArmorShopList   int32 = 1
	ArmorKeeperX    int32 = 300
	armorBootsPrice int32 = 126000
)

// ArmorChainTravel is the game data of Mithril Boots alone: its recipe (Create
// Item 4, 138 MP, eight designs, eight Crafted Leather, a High Grade Suede, forty
// Crystal D and nine Gemstone D), the boots as the C-grade armor they are, and
// the merchant at (5000, 0) whose list sells the Gemstone D. The keeper of the
// private warehouse stands at ArmorKeeperX.
func ArmorChainTravel() *TravelMap {
	m := WorkshopTravel(&Point{X: ArmorKeeperX})
	m.recipes = map[int32]datapack.Recipe{ArmorRecipe: {
		ID: ArmorRecipe, ScrollID: ArmorScroll, Level: 4, MPCost: 138, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{
			{ItemID: ArmorDesign, Count: 8},
			{ItemID: ArmorLeather, Count: 8},
			{ItemID: ArmorSuede, Count: 1},
			{ItemID: crystalD, Count: 40},
			{ItemID: ArmorGemstoneD, Count: 9},
		},
		Product: datapack.Ingredient{ItemID: ArmorBoots, Count: 1},
	}}
	m.craftItems = indexCraftItems(m.recipes)
	m.gear = map[int32]GearItem{ArmorBoots: {part: partFeet, grade: 2}}
	m.prices = map[int32]int32{
		ArmorBoots: armorBootsPrice, ArmorDesign: 1120, ArmorLeather: 5700, ArmorSuede: 2400,
		crystalD: 650, ArmorGemstoneD: ArmorGemPrice,
	}
	m.spawns[gearMerchant] = []Point{{X: 5000}}
	m.shops, m.cheapest = indexShops([]datapack.BuyList{{ID: ArmorShopList, NPCID: gearMerchant, Products: []datapack.Product{
		{ItemID: ArmorGemstoneD, Price: ArmorGemPrice},
	}}})
	m.spawnedSold = spawnedSold(m.shops, m.spawns)
	return m
}
