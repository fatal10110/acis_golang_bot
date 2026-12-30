package botclient

import "maps"

// The kept-weapon specs' seam: the workshop's game data beside the rental's, so that a
// shadow sword worn keeps the permanent weapon carried for it.

// addShadowBeside is AddShadowGear keeping the gear m already holds.
func addShadowBeside(m *TravelMap) {
	own := m.gear
	AddShadowGear(m)
	maps.Copy(m.gear, own)
}

// KeptWeaponCrystalTravel is WorkshopCrystalTravel with the rental's gear, the permanent C
// sword (ShadowCSword) worth crystallizing as CraftWeapon is.
func KeptWeaponCrystalTravel() *TravelMap {
	m := WorkshopCrystalTravel()
	addShadowBeside(m)
	m.crystals[cSword], m.prices[cSword] = m.crystals[czWeapon], m.prices[czWeapon]
	return m
}

// KeptWeaponStoreTravel is StoreWorkshopTravel with the rental's gear, the workshop's sword a
// C weapon of the C sword's stats.
func KeptWeaponStoreTravel() *TravelMap {
	m := StoreWorkshopTravel()
	addShadowBeside(m)
	sword := m.gear[cSword]
	sword.tmpl.ID = wsSword
	m.gear[wsSword] = sword
	return m
}

// KeptWeaponCrystalCTravel is CraftCrystalCTravel with the rental's gear.
func KeptWeaponCrystalCTravel() *TravelMap {
	m := CraftCrystalCTravel()
	addShadowBeside(m)
	return m
}
