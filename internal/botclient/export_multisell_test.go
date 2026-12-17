package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The multisell specs' seam (spec_multisell_test.go): the game data of the
// shadow rental and of the dual exchange (list 1001), the pages of their
// merchants and the carried items their histories name. The data is a
// TravelMap the external package cannot build.

// The shadow rental's cast: merchant 30084, who makes the shadow sword and
// the shadow dual for levels 40 to 45 at 87600 adena and a 4380 tax.
const (
	ShadowMerchantNPC = shadowNPC
	ShadowMerchantObj = shadowObj
	ShadowSword       = shadowSword
	ShadowPrice       = shadowPrice
	ShadowTax         = shadowTax
	ShadowBand        = shadowBand
	ExpertiseID       = expertiseSkill
)

// The pages of the shadow merchant: its first page, the Multisell_Shadow page
// of levels 40 to 45, and the list 319463001 as the server shows it at tax.
var (
	ShadowPage     = shadowPage
	ShadowBandPage = shadowBandPage
)

// ShadowList is list 319463001 as shown with tax adena of castle tax.
func ShadowList(tax int32) MultiSellList { return shadowList(tax) }

// The weapons of the rental specs: the Artisan's Sword (D, the merchant 30001
// sells it), a long sword below it, a permanent C sword (an upgrade no
// merchant sells) and a great C sword above the shadow one.
const (
	ShadowLongSword  = longSword
	ShadowCSword     = cSword
	ShadowGreatSword = cGreatSword
)

// ShadowWorn is the shadow sword worn with mana minutes left; ShadowSpare one
// carried, not worn.
func ShadowWorn(mana int32) Item { return wornShadow(mana) }
func ShadowSpare() Item          { return spareShadow() }

// ShadowTravel is game data of the rental: the gear templates and merchant
// 30001 (its gearShop, the Artisan's Sword the best weapon it sells) at
// (5000, 0), and merchant 30084 at (3000, 0) with its list.
func ShadowTravel() *TravelMap {
	m := gearTravel(shadowTemplates)
	list := &multisellList{
		name: "319463001", id: shadowListID, applyTaxes: true,
		rows:  []datapack.MultisellRow{shadowRow(shadowDual), shadowRow(shadowSword)},
		reach: []MultisellReach{{npc: shadowNPC, bypasses: []string{"Multisell_Shadow", "multisell 319463001"}, minLevel: 40, maxLevel: 45}},
	}
	m.multisells = map[int32][]MultisellSource{shadowDual: {{list: list, entry: 0}}, shadowSword: {{list: list, entry: 1}}}
	m.shadows, m.shadowWeapons = indexShadows(gearTemplatesWith(shadowTemplates)), indexShadowWeapons(shadowTemplates)
	m.spawns[shadowNPC] = []Point{{X: 3000}}
	return m
}

// The dual exchange's cast: blacksmith 30526, who makes the D dual from two
// Artisan's Swords and 145 Crystal D, and list 1001's C dual.
const (
	DualSmithNPC    = dualSmith
	DualSmithObj    = dualObj
	DualSword       = dualSword
	DualCrystalItem = crystalD
	DualCrystals    = dualCrystals
	DualLevel       = dualLevel
	ArtisansSword   = artisansSword
)

// The pages of the blacksmith: its first page and duals_01.htm.
var (
	DualPage     = dualPage
	DualLinkPage = dualLinkPage
)

// DualShown is list 1001 as shown, the D dual asking crystals Crystal D.
func DualShown(crystals int32) MultiSellList { return dualShown(crystals) }

// DualSwords are two Artisan's Swords carried, DualCrystalStack n Crystal D,
// and DualMade the D dual the exchange makes.
var DualSwords = []Item{dualArtisan1, dualArtisan2}

func DualCrystalStack(n int32) Item { return dualCrystalStack(n) }

var DualMade = Item{ObjectID: 630, TemplateID: dualSword, Count: 1, BodySlot: partLRHand}

// DualTravel is game data of the exchange: the gear templates and merchant
// 30001 at (5000, 0), and blacksmith 30526 at (3000, 0) with list 1001.
func DualTravel() *TravelMap {
	m := gearTravel(dualTemplates)
	list := &multisellList{
		name: dualList, id: dualListID, rows: dualRows(),
		reach: []MultisellReach{{npc: dualSmith, bypasses: []string{"Link common/duals_01.htm", "multisell 1001"}}},
	}
	m.multisells = map[int32][]MultisellSource{dualSword: {{list: list, entry: 0}}, dualSwordC: {{list: list, entry: 1}}}
	m.dualGear = indexExchangeGear(m.multisells, m.gear, dualList)
	m.spawns[dualSmith] = []Point{{X: 3000}}
	return m
}

// gearTemplatesWith is the gear tests' templates and extra.
func gearTemplatesWith(extra map[int32]datapack.Item) map[int32]datapack.Item {
	all := make(map[int32]datapack.Item, len(gearTemplates)+len(extra))
	for _, src := range []map[int32]datapack.Item{gearTemplates, extra} {
		for id, it := range src {
			all[id] = it
		}
	}
	return all
}

// gearTravel is merchant 30001 (list 1, gearShop) spawned at (5000, 0) and
// the gear templates with extra, indexed.
func gearTravel(extra map[int32]datapack.Item) *TravelMap {
	shops, cheapest := indexShops([]datapack.BuyList{{ID: 1, NPCID: gearMerchant, Products: gearShop}})
	spawns := map[int32][]Point{gearMerchant: {{X: 5000}}}
	gear, shopGear := indexGear(gearTemplatesWith(extra), cheapest)
	return &TravelMap{spawns: spawns, shops: shops, cheapest: cheapest, spawnedSold: spawnedSold(shops, spawns), gear: gear, shopGear: shopGear}
}
