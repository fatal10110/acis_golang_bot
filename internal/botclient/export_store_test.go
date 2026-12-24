package botclient

import "maps"

// The private store specs' seam (spec_store*_test.go): the system messages a
// customer's order sends the crafter of an open workshop, and the workshop's
// game data with the MP its crafts cost.

// The crafter's system messages of an order (network/recipe.go
// sendCraftNotices): made for a customer, several units made, and failed.
const (
	MsgWorkshopMade     = MsgS2CreatedForS1ForS3Adena
	MsgWorkshopMadeMany = MsgS2S3SCreatedForS1ForS4Adena
	MsgWorkshopFailed   = MsgCreationOfS2ForS1AtS3AdenaFail
)

// StoreWorkshopTravel is WorkshopTravel with the sword costing 40 MP a craft
// and the helm 30, which an idle workshop's MP is held against. The recipes
// are a copy: WorkshopTravel's are shared.
func StoreWorkshopTravel() *TravelMap {
	m := WorkshopTravel(nil)
	m.recipes = maps.Clone(wsRecipes)
	for id, mp := range map[int32]int32{wsSwordRcp: 40, wsHelmRcp: 30} {
		r := m.recipes[id]
		r.MPCost = mp
		m.recipes[id] = r
	}
	m.craftItems = indexCraftItems(m.recipes)
	return m
}
