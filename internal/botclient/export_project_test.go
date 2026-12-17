package botclient

// The recipe project specs' seam: the game data of the project tests with the
// gear their gear projects are judged against, and the names of what it holds.

// The recipes, scrolls and items of the project tests (projRecipes): the
// margin recipe (ProjectScroll teaches it), the Falchion's and the Artisan's
// Sword's recipes, the parts they are made of, and the worn Long Sword the two
// swords are judged against.
const (
	ProjectRecipe        = projRecipe
	ProjectProduct       = projProduct
	ProjectPart          = projPart
	ProjectFalchionRcp   = falchRecipe
	ProjectFalchionScrl  = falchScroll
	ProjectArtisanRcp    = artisanRecipe
	ProjectArtisanScroll = artisanScroll
	ProjectLongSword     = longSword
	ProjectFalchion      = falchion
)

// ProjectGearTravel is FixtureProjectTravel with the gear of the gear tests,
// so a bot can judge a recipe whose product is a piece of gear against what it
// wears.
func ProjectGearTravel() *TravelMap {
	m := FixtureProjectTravel()
	m.gear, m.shopGear = indexGear(gearTemplates, nil)
	return m
}

// ProjectRecipeProduct is the product of recipe id of the project tests.
func ProjectRecipeProduct(id int32) int32 { return projRecipes[id].Product.ItemID }
