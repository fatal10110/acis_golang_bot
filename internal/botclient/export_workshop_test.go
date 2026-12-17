package botclient

// The workshop specs' seam: the game data of the workshop tests (wsRecipes)
// and the names of what a spec reads frames with.

// The recipes of WorkshopTravel (workshop_test.go): a sword made of two ore, a
// helm made of three gems, and a shield whose recipe is level 5.
const (
	WorkshopSword    = wsSword
	WorkshopHelm     = wsHelm
	WorkshopShield   = wsShield
	WorkshopOre      = wsOre
	WorkshopGem      = wsGem
	WorkshopSwordRcp = wsSwordRcp
	WorkshopHelmRcp  = wsHelmRcp
	// WorkshopHelmScroll and WorkshopShieldScroll teach the helm's recipe and
	// the shield's, which Create Item 1 cannot register.
	WorkshopHelmScroll   = wsHelmScroll
	WorkshopShieldScroll = wsShieldScroll
)

// WorkshopTravel is the game data of the workshop tests: the three recipes
// with the gear they make and the reference prices of their products and
// materials. A keeper of the private warehouse is spawned at keeper when it
// is not nil.
func WorkshopTravel(keeper *Point) *TravelMap {
	m := &TravelMap{
		recipes: wsRecipes, craftItems: indexCraftItems(wsRecipes),
		gear:   map[int32]gearItem{wsSword: {}, wsHelm: {}, wsShield: {}},
		prices: map[int32]int32{wsSword: 5000, wsHelm: 3000, wsShield: 9000, wsOre: 10, wsGem: 20, wsStone: 5},
	}
	if keeper != nil {
		m.keepers, m.spawns = map[int32]bool{keeperNPC: true}, map[int32][]Point{keeperNPC: {*keeper}}
	}
	return m
}

// WorkshopCrystalTravel is WorkshopTravel with the crystallize tests' gear
// (CraftWeapon, a D weapon whose crystals are worth more than it).
func WorkshopCrystalTravel() *TravelMap {
	m, cz := WorkshopTravel(nil), czMap()
	m.crystals, m.weights = cz.crystals, cz.weights
	for id, p := range cz.prices {
		m.prices[id] = p
	}
	return m
}
