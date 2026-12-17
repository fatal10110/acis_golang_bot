package botclient

import "maps"

// The gear specs' seam: game data with every piece the gear tests wear.

// GearSpecTravel is game data with the gear tests' templates: the weapons and
// armor of gearTemplates, the shields, jewelry and class pieces of the slot
// tests, and the bows and arrows of the arrow tests. It has no merchant: the
// gear errand wears what the bot carries.
func GearSpecTravel() *TravelMap {
	items := maps.Clone(slotTemplates)
	maps.Copy(items, arrowTemplates)
	gear, shopGear := indexGear(items, nil)
	return &TravelMap{gear: gear, shopGear: shopGear, arrows: indexArrows(items)}
}
