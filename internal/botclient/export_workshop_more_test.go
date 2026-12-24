package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The workshop stock and board specs' seam (spec_workshop_more_test.go): the
// names of what the stock request moves.

// WorkshopStone is a stone no recipe of WorkshopTravel takes.
const WorkshopStone = wsStone

// WorkshopTownTravel is WorkshopTravel with its keeper spawned 300 east of the
// origin and a gatekeeper at (400, 0), the town a supply trip on foot ends
// within reach of (the town of MarketChainTownTravel).
func WorkshopTownTravel() *TravelMap {
	m := WorkshopTravel(&Point{X: 300})
	m.gatekeepers = []Gatekeeper{{npcID: townGK, at: Point{X: 400}}}
	m.restarts = regionMap(0)
	return m
}

// WorkshopSpotX is the x of the spot of WorkshopSpots, out of the town the
// gatekeeper of WorkshopTownTravel is at (StoreTownRadius).
const WorkshopSpotX = 5000

// WorkshopSpots is a spot of level 13 to 17 at WorkshopSpotX, the farm of a
// workshop of level 15 on its hunting spell.
func WorkshopSpots() *SpotRegistry {
	return NewSpotRegistry([]datapack.Spot{testSpot("workshop", WorkshopSpotX, 0, 13, 17, 9)}, 1)
}
