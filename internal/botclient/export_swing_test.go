package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The swing timing's seam: game data with a weapon of every swing kind, and
// the body part masks the worn and carried items of its specs need.

// The templates of SwingTravel: a one-hit sword, a dual sword, dual fists, a
// bow whose reuse is 1500 ms and a shirt to put on.
const (
	SwingSword        = shortSword
	DualSwordTemplate = dualSword
	SwingDualFists    = int32(8301)
	ShortBowTemplate  = shortBow
	SwingShirt        = squireShirt
)

// The body part masks of a two-handed weapon and of a chest armor.
const (
	BothHandsSlot = partLRHand
	ChestSlot     = partChest
)

// SwingTravel is game data with those templates.
func SwingTravel() *TravelMap {
	items := map[int32]datapack.Item{
		SwingSword:        gearTemplates[SwingSword],
		DualSwordTemplate: dualTemplates[DualSwordTemplate],
		SwingDualFists:    {ID: SwingDualFists, Type: "Weapon", BodyPart: "lrhand", Kind: "DUALFIST", Price: 1},
		ShortBowTemplate:  {ID: ShortBowTemplate, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Price: 768, Reuse: 1500 * time.Millisecond},
		SwingShirt:        gearTemplates[SwingShirt],
	}
	gear, shopGear := indexGear(items, nil)
	return &TravelMap{gear: gear, shopGear: shopGear, weapons: indexWeapons(items)}
}

// SwingFixtureTravel is FixtureTravelMap (a gatekeeper, the trainers) with the weapons of
// SwingTravel: the hunter's game data for a weapon of every swing kind.
func SwingFixtureTravel() *TravelMap {
	m := FixtureTravelMap()
	m.weapons = SwingTravel().weapons
	return m
}
