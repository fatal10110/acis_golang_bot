package botclient

// AddKeeper spawns a warehouse keeper on m at at.
func AddKeeper(m *TravelMap, at Point) {
	m.keepers = map[int32]bool{keeperNPC: true}
	m.spawns[keeperNPC] = []Point{at}
}

// FixtureProjectTravel is the game data of the recipe project's tests
// (projRecipes), and ProjectScroll the carried scroll of its margin recipe.
func FixtureProjectTravel() *TravelMap {
	return &TravelMap{recipes: projRecipes, prices: projPrices}
}

// ProjectScroll is the scroll of FixtureProjectTravel's margin recipe.
const ProjectScroll = projScroll
