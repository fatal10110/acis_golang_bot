package botclient

import "time"

// The ground loot's seam: another bot's claim of a ground item, and the game
// data that tells a raid boss and weighs one weapon against another.

// Claim is bot's claim of ground item id at now, and reports whether bot
// holds it.
func (c *GroundClaims) Claim(id, bot int32, now time.Time) bool { return c.claim(id, bot, now) }

// RaidTravel is game data in which the NPC template npcID is a raid boss.
func RaidTravel(npcID int32) *TravelMap {
	return &TravelMap{bosses: map[int32]bool{npcID: true}}
}

// The two weapons of GearTravel, the second the better one.
const (
	GearShortSword = shortSword
	GearLongSword  = longSword
)

// GearTravel is game data with the templates of the gear fixtures, so a
// weapon on the ground can be weighed against the one worn.
func GearTravel() *TravelMap {
	gear, shopGear := indexGear(gearTemplates, nil)
	return &TravelMap{gear: gear, shopGear: shopGear}
}
