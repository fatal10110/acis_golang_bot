package botclient

import (
	"maps"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The seam of the Crystal C supply's specs (spec_crafting_supply_test.go): a
// workshop's game data with a target that takes a Crystal C, and list 1001's
// dual that crystallizes into them (crystal_sources_test.go).

// The Crystal C supply's cast: the C-grade dual list 1001 makes of two D-grade
// swords a spawned merchant sells and CraftCDualCrystalD Crystal D, the
// crystals it gives when crystallized, and the recipe that wants them.
const (
	CraftCSword        = csCrimson
	CraftCDual         = csCrimsonDue
	CraftCDualCrystalD = 54
	CraftCRecipe       = csCRcp
	CraftCCrystals     = crystalC
	// CraftCMerchant sells the swords at CraftCShopList's price, spawned at
	// (5000, 0).
	CraftCMerchant   = gearMerchant
	CraftCShopList   = 1
	CraftCSwordPrice = 1063700
)

// CraftCrystalCTravel is WorkshopTravel with a target recipe taking an ore and
// a Crystal C, and list 1001 of two C duals, each made of two D-grade swords a
// spawned merchant sells (the cheaper per Crystal C is CraftCDual) and Crystal
// D, at blacksmith 30526 spawned at (3000, 0). The dual is worth crystallizing
// by a Crystallize 2 workshop.
func CraftCrystalCTravel() *TravelMap {
	m := WorkshopTravel(nil)
	m.recipes = maps.Clone(m.recipes)
	m.recipes[csCRcp] = datapack.Recipe{
		ID: csCRcp, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 1}, {ItemID: crystalC, Count: 1}}, Product: datapack.Ingredient{ItemID: csCItem, Count: 1},
	}
	m.craftItems = indexCraftItems(m.recipes)
	m.prices[csCItem], m.prices[crystalC], m.prices[crystalD] = 5000, 3000, 650
	m.gear = maps.Clone(m.gear)
	m.gear[csCItem] = GearItem{part: partHead, grade: 2}
	m.gear[csCrimson] = GearItem{part: partRHand, kind: "SWORD", grade: 1}
	m.gear[csSword2] = GearItem{part: partRHand, kind: "SWORD", grade: 1}
	m.gear[csCrimsonDue] = GearItem{part: partLRHand, kind: kindDual, grade: 2}
	m.gear[csDual2] = GearItem{part: partLRHand, kind: kindDual, grade: 2}
	m.crystals = map[int32]crystalYield{
		csCrimson: {grade: 1, crystal: crystalD, count: 1758}, csSword2: {grade: 1, crystal: crystalD, count: 2000},
		csCrimsonDue: {grade: 2, crystal: crystalC, count: 784}, csDual2: {grade: 2, crystal: crystalC, count: 1148},
	}
	m.prices[csCrimson], m.prices[csSword2], m.prices[csCrimsonDue], m.prices[csDual2] = 967000, 1100000, 1960000, 2900000
	m.spawns = map[int32][]Point{dualSmith: {{X: 3000}}, gearMerchant: {{X: 5000}}}
	m.shops, m.cheapest = indexShops([]datapack.BuyList{{ID: CraftCShopList, NPCID: gearMerchant, Products: []datapack.Product{
		{ItemID: csCrimson, Price: CraftCSwordPrice}, {ItemID: csSword2, Price: 1600000},
	}}})
	m.spawnedSold = spawnedSold(m.shops, m.spawns)
	row := func(product, weapon int32, crystals int) datapack.MultisellRow {
		return datapack.MultisellRow{
			Ingredients: []datapack.MultisellItem{{ItemID: weapon, Count: 1}, {ItemID: weapon, Count: 1}, {ItemID: crystalD, Count: crystals}, {ItemID: adenaID, Count: 94250, TaxIngredient: true}},
			Products:    []datapack.MultisellItem{{ItemID: product, Count: 1}},
		}
	}
	list := &multisellList{
		name: dualList, id: dualListID, rows: []datapack.MultisellRow{row(csCrimsonDue, csCrimson, CraftCDualCrystalD), row(csDual2, csSword2, 178)},
		reach: []MultisellReach{{npc: dualSmith, bypasses: []string{"Link common/duals_01.htm", "multisell 1001"}}},
	}
	m.multisells = map[int32][]MultisellSource{csCrimsonDue: {{list: list, entry: 0}}, csDual2: {{list: list, entry: 1}}}
	m.dualGear = indexExchangeGear(m.multisells, m.gear, dualList)
	return m
}

// CraftCShown is list 1001 as the server shows it at no tax: the Crimson Sword
// dual first, so its row id is 1.
func CraftCShown() MultiSellList {
	return MultiSellList{ListID: dualListID, Page: 1, Finished: true, Entries: []MultiSellEntry{
		{ID: 1, Products: []MultiSellItem{{ItemID: csCrimsonDue, Count: 1}}, Ingredients: []MultiSellItem{msIn(csCrimson, 1), msIn(csCrimson, 1), msIn(crystalD, CraftCDualCrystalD)}},
		{ID: 2, Products: []MultiSellItem{{ItemID: csDual2, Count: 1}}, Ingredients: []MultiSellItem{msIn(csSword2, 1), msIn(csSword2, 1), msIn(crystalD, 178)}},
	}}
}

// The Crystal D supply's cast (crystal_supply.go): the D-grade boots a
// spawned merchant sells, 38 Crystal D for 22,990, and Soulshot D, the target
// whose chain takes a Crystal D a craft.
const (
	CraftDBoots      = csBoots
	CraftDBootsPrice = 22990
	CraftDRecipe     = 20
)

// CraftDGearTravel is CraftCrystalCTravel with Soulshot D's recipe (Create Item
// 2, a Crystal D a craft) and the merchant selling D-grade boots, whose 38
// Crystal D are worth more than their 15,000: the workshop short of Crystal D
// buys them to crystallize.
func CraftDGearTravel() *TravelMap {
	m := CraftCrystalCTravel()
	m.recipes[20] = shotRecipes[20]
	m.craftItems = indexCraftItems(m.recipes)
	m.crystals[csBoots] = crystalYield{grade: 1, crystal: crystalD, count: 38}
	m.prices[csBoots], m.prices[soulshotD], m.prices[soulOre] = 15000, 10, 250
	m.gear[csBoots] = GearItem{part: partFeet, grade: 1}
	m.shops, m.cheapest = indexShops([]datapack.BuyList{{ID: CraftCShopList, NPCID: gearMerchant, Products: []datapack.Product{
		{ItemID: csBoots, Price: CraftDBootsPrice},
	}}})
	m.spawnedSold = spawnedSold(m.shops, m.spawns)
	return m
}
