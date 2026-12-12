package botclient

import (
	"maps"
	"testing"
)

// The shared seam of game data: the travel map, whose fields a spec cannot
// write and whose constructor reads a datapack, and the navigation a walking
// spec needs.

// GatekeeperNPC is the npc id of the fixture map's gatekeeper.
const GatekeeperNPC int32 = 30006

// TrainerNPC is the npc id of a trainer the fixture map knows for a human
// mystic.
const TrainerNPC int32 = 30022

// FixtureTravelMap is the white-box fixture (testTravelMap): gatekeeper
// GatekeeperNPC at (2000, 0) with two destinations, and the mystics'
// trainers (testTrainers). Each call returns its own map, which a feature's
// seam may add to.
func FixtureTravelMap() *TravelMap {
	m := testTravelMap()
	m.trainers = maps.Clone(testTrainers)
	return m
}

// FixtureNav is the white-box navigation (testNav): open flat ground along
// the X axis from the world origin. A brain without navigation walks nowhere.
func FixtureNav(tb testing.TB) *Nav { return testNav(tb) }
