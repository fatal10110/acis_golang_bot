package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The multisell specs' seam (spec_multisell_test.go): the game data of the
// shadow rental and of the dual exchange (list 1001), the pages of their
// merchants and the carried items their histories name. The data is a
// TravelMap the external package cannot build.

// The shadow rental's cast: merchant 30084, who makes the shadow sword and
// the shadow dual for levels 40 to 45 at 87600 adena and a 4380 tax.
const (
	ShadowMerchantNPC  = shadowNPC
	ShadowMerchantObj  = shadowObj
	ShadowPrice        = shadowPrice
	ShadowTax          = shadowTax
	ShadowBand         = shadowBand
	MultisellExpertise = expertiseSkill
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
	return withShadowList(msGearTravel(shadowTemplates), Point{X: 3000})
}

// ShadowTown is the rental's game data on the towns of m, a map built from a
// datapack: merchant 30084 and its list spawned at npc. The gear templates
// are the rental's, and m's own merchants sell none of them, so no gear goal
// comes before the rental.
func ShadowTown(m *TravelMap, npc Point) *TravelMap {
	m.gear, m.shopGear = indexGear(msTemplatesWith(shadowTemplates), m.cheapest)
	return withShadowList(m, npc)
}

// WithoutMultisell takes the multisell feature out of the bot's persona.
func WithoutMultisell(cfg *BrainConfig) {
	cfg.Persona.Features = DefaultPersona().Features &^ featureSet(FeatureMultisell)
}

// withShadowList is m with merchant 30084 at npc and its list of the shadow weapons.
func withShadowList(m *TravelMap, npc Point) *TravelMap {
	list := &multisellList{
		name: "319463001", id: shadowListID, applyTaxes: true,
		rows:  []datapack.MultisellRow{shadowRow(shadowDual), shadowRow(shadowSword)},
		reach: []MultisellReach{{npc: shadowNPC, bypasses: []string{"Multisell_Shadow", "multisell 319463001"}, minLevel: 40, maxLevel: 45}},
	}
	m.multisells = map[int32][]MultisellSource{shadowDual: {{list: list, entry: 0}}, shadowSword: {{list: list, entry: 1}}}
	m.shadows, m.shadowWeapons = indexShadows(msTemplatesWith(shadowTemplates)), indexShadowWeapons(shadowTemplates)
	m.spawns[shadowNPC] = []Point{npc}
	return m
}

// The dual exchange's cast: blacksmith 30526, who makes the D dual from two
// Artisan's Swords and 145 Crystal D, and list 1001's C dual.
const (
	DualSmithNPC           = dualSmith
	DualSmithObj           = dualObj
	DualCrystals           = dualCrystals
	DualLevel              = dualLevel
	MultisellArtisansSword = artisansSword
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
	return withDualList(msGearTravel(dualTemplates), Point{X: 3000})
}

// DualTown is the exchange's game data on the towns of m, as ShadowTown is
// the rental's: blacksmith 30526 and list 1001 spawned at npc.
func DualTown(m *TravelMap, npc Point) *TravelMap {
	m.gear, m.shopGear = indexGear(msTemplatesWith(dualTemplates), m.cheapest)
	return withDualList(m, npc)
}

// withDualList is m with blacksmith 30526 at npc and its list 1001.
func withDualList(m *TravelMap, npc Point) *TravelMap {
	list := &multisellList{
		name: dualList, id: dualListID, rows: dualRows(),
		reach: []MultisellReach{{npc: dualSmith, bypasses: []string{"Link common/duals_01.htm", "multisell 1001"}}},
	}
	m.multisells = map[int32][]MultisellSource{dualSword: {{list: list, entry: 0}}, dualSwordC: {{list: list, entry: 1}}}
	m.dualGear = indexExchangeGear(m.multisells, m.gear, dualList)
	m.spawns[dualSmith] = []Point{npc}
	return m
}

// msTemplatesWith is the gear tests' templates and extra.
func msTemplatesWith(extra map[int32]datapack.Item) map[int32]datapack.Item {
	all := make(map[int32]datapack.Item, len(gearTemplates)+len(extra))
	for _, src := range []map[int32]datapack.Item{gearTemplates, extra} {
		for id, it := range src {
			all[id] = it
		}
	}
	return all
}

// msGearTravel is merchant 30001 (list 1, gearShop) spawned at (5000, 0) and
// the gear templates with extra, indexed.
func msGearTravel(extra map[int32]datapack.Item) *TravelMap {
	shops, cheapest := indexShops([]datapack.BuyList{{ID: 1, NPCID: gearMerchant, Products: gearShop}})
	spawns := map[int32][]Point{gearMerchant: {{X: 5000}}}
	gear, shopGear := indexGear(msTemplatesWith(extra), cheapest)
	return &TravelMap{spawns: spawns, shops: shops, cheapest: cheapest, spawnedSold: spawnedSold(shops, spawns), gear: gear, shopGear: shopGear}
}

// The luxury exchange's cast: Galladucci (merchant 30097), whose list
// 300974001 makes the C sword from 5 Crystal C and 25 Crystal D, for a bot
// carrying the crystals.
const (
	LuxuryMerchantNPC = luxuryMerchant
	LuxuryMerchantObj = luxuryObj
	LuxuryCrystalsC   = luxuryC
	LuxuryCrystalsD   = luxuryD
)

// LuxuryPage is the merchant's first page, linking the list, LuxuryShown the
// list as shown with c Crystal C in the row, and LuxuryMade the sword it
// makes.
var (
	LuxuryPage = luxuryPage
	LuxuryMade = Item{ObjectID: 631, TemplateID: cSword, Count: 1, BodySlot: partRHand}
)

func LuxuryShown(c int32) MultiSellList { return luxuryShown(c) }

// LuxuryCrystalC is n Crystal C carried.
func LuxuryCrystalC(n int32) Item { return crystalCStack(n) }

// LuxuryTravel is game data of the luxury exchange: DualTravel's, the
// crystals' reference prices (a carried crystal costs half of one), and
// Galladucci at (3000, 0) with list 300974001.
func LuxuryTravel() *TravelMap {
	m := DualTravel()
	m.prices = crystalRefs
	row := datapack.MultisellRow{
		Ingredients: []datapack.MultisellItem{{ItemID: crystalC, Count: luxuryC}, {ItemID: crystalD, Count: luxuryD}},
		Products:    []datapack.MultisellItem{{ItemID: cSword, Count: 1}},
	}
	list := &multisellList{
		name: luxuryLists[0], id: luxuryListID, rows: []datapack.MultisellRow{row},
		reach: []MultisellReach{{npc: luxuryMerchant, bypasses: []string{"multisell " + luxuryLists[0]}}},
	}
	m.multisells[cSword] = []MultisellSource{{list: list}}
	m.luxuryGear = indexExchangeGear(m.multisells, m.gear, luxuryLists...)
	m.spawns[luxuryMerchant] = []Point{{X: 3000}}
	return m
}
