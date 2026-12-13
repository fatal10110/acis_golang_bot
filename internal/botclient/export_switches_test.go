package botclient

// FixtureProjectTravel is the game data of the recipe project's tests
// (projRecipes), and ProjectScroll the carried scroll of its margin recipe.
func FixtureProjectTravel() *TravelMap {
	return &TravelMap{recipes: projRecipes, prices: projPrices}
}

// ProjectScroll is the scroll of FixtureProjectTravel's margin recipe.
const ProjectScroll = projScroll
