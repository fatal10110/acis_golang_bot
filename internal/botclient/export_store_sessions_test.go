package botclient

import (
	"math"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The store sessions' specs' seam (spec_store_sessions_test.go): game data the
// workshop's store kinds read, which no spec can build on its own.

// StoreRowsFirst is the first of the extra recipes of StoreRowsTravel: recipe
// StoreRowsFirst+i makes product StoreRowsFirst+100+i, worth 100 (i+1)
// adena. StoreRowsHigh is one more, a product worth 4000.
const (
	StoreRowsFirst int32 = 8000
	StoreRowsHigh  int32 = 8050
	// StoreRowsGear is the recipe of a piece of gear (a learned target) that
	// takes an intermediate, StoreRowsMid's product.
	StoreRowsGear int32 = 8060
	StoreRowsMid  int32 = 8061
)

// StoreRowsTravel is StoreWorkshopTravel with extra more recipes of ore, none
// of them gear (so none is a target), the products of StoreRowsFirst, and
// StoreRowsHigh's, worth more than the helm. The recipes and prices are the
// travel map's own.
func StoreRowsTravel(extra int) *TravelMap {
	m := StoreWorkshopTravel()
	add := func(id, product, price int32) {
		m.recipes[id] = datapack.Recipe{
			ID: id, Level: 1, SuccessRate: 100, Dwarven: true, MPCost: 10,
			Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 1}}, Product: datapack.Ingredient{ItemID: product, Count: 1},
		}
		m.prices[product] = price
	}
	for i := range int32(extra) {
		add(StoreRowsFirst+i, StoreRowsFirst+100+i, 100*(i+1))
	}
	add(StoreRowsHigh, StoreRowsHigh+100, 4000)
	add(StoreRowsMid, StoreRowsGear+100, 10)
	m.recipes[StoreRowsGear] = datapack.Recipe{
		ID: StoreRowsGear, Level: 1, SuccessRate: 100, Dwarven: true, MPCost: 10,
		Materials: []datapack.Ingredient{{ItemID: StoreRowsGear + 100, Count: 1}}, Product: datapack.Ingredient{ItemID: StoreRowsGear + 101, Count: 1},
	}
	m.prices[StoreRowsGear+101] = 2500
	m.gear[StoreRowsGear+101] = GearItem{}
	m.craftItems = indexCraftItems(m.recipes)
	return m
}

// The gear of StoreGearTravel beside CraftWeapon: a second D-grade piece, and
// one a spawned merchant sells; both 600 Crystal D for 300000.
const (
	StoreGearSecond   int32 = 9990
	StoreGearMerchant int32 = 9991
	StoreCWeapon            = czCWeapon
)

// StoreGearRcp is the recipe of StoreGearTravel that makes CraftWeapon, the D
// weapon whose crystals are worth more than it, from two ore.
const StoreGearRcp int32 = 8100

// StoreGearTravel is StoreWorkshopTravel with the crystallize tests' gear and
// crystals (CraftWeapon: 1170 Crystal D, worth crystalDPrice a crystal, and
// its price of 644000), the sword's recipe taking a Crystal D beside its ore,
// so a workshop holding none is short of Crystal D, and StoreGearRcp for the
// weapon. Ore, gems and the crystals stack.
func StoreGearTravel(crystalDPrice int32) *TravelMap {
	m, cz := StoreWorkshopTravel(), czMap()
	m.crystals, m.weights = cz.crystals, cz.weights
	for id, p := range cz.prices {
		m.prices[id] = p
	}
	m.prices[crystalD] = crystalDPrice
	sword := m.recipes[wsSwordRcp]
	sword.Materials = append(slices.Clone(sword.Materials), datapack.Ingredient{ItemID: crystalD, Count: 1})
	m.recipes[wsSwordRcp] = sword
	m.recipes[StoreGearRcp] = datapack.Recipe{
		ID: StoreGearRcp, Level: 1, SuccessRate: 100, Dwarven: true, MPCost: 10,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: czWeapon, Count: 1},
	}
	m.gear[czWeapon] = GearItem{}
	for _, t := range []int32{StoreGearSecond, StoreGearMerchant} {
		m.crystals[t] = crystalYield{grade: 1, crystal: crystalD, count: 600}
		m.prices[t] = 300000
	}
	m.spawnedSold = map[int32]bool{StoreGearMerchant: true}
	m.craftItems = indexCraftItems(m.recipes)
	m.stackable = map[int32]bool{wsOre: true, wsGem: true, crystalD: true, crystalC: true}
	return m
}

// StoreCrystalC is Crystal C's template, which the workshop sells whole.
const StoreCrystalC = crystalC

// ValuableFloorPrice is the price the store lists the fixture sword of
// FixtureRound at once the valuables policy p released it (docs/valuables/
// release.md): FloorPct of its reference price or the store's price of it at
// markup percent, the greater.
func ValuableFloorPrice(p ValuablePolicy, markup int) int64 {
	sc := FixtureRound().ValueScore(p, ledgerSword, 0)
	return max(int64(math.Ceil(sc.w*float64(p.FloorPct)/100)), int64(markupPrice(sc.ref, markup)))
}

// ValuablePriceText is the price as a whisper names it.
func ValuablePriceText(price int64) string { return priceText(price) }

// FixtureRoundLoot is FixtureRound that also prices the animal skin of
// SessionStoreGoods, loot a store lists (lootPrices' reference price of it).
func FixtureRoundLoot() *TravelMap {
	m := FixtureRound()
	m.prices[animalSkin] = lootPrices[animalSkin]
	return m
}

// DemandRecipe publishes customer's demand that names recipe and no item,
// which it pays pays for, as the demand of a recipe scroll does.
func (r *StoreRegistry) DemandRecipe(customer, recipe int32, pays int64) {
	r.SetDemand(customer, []DemandPiece{{recipe: recipe, most: pays, pays: pays}})
}

// WithKeeper is m with a keeper of the private warehouse spawned at at.
func (m *TravelMap) WithKeeper(at Point) *TravelMap {
	m.keepers, m.spawns = map[int32]bool{keeperNPC: true}, map[int32][]Point{keeperNPC: {at}}
	return m
}
