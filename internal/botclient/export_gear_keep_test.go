package botclient

// AddShadowGear puts the rental specs' gear and shadow weapon templates on m, with no
// merchant that rents them: a shadow sword worn weighs as the weapon carried for it.
func AddShadowGear(m *TravelMap) {
	m.gear, m.shopGear = indexGear(msTemplatesWith(shadowTemplates), m.cheapest)
	m.shadows, m.shadowWeapons = indexShadows(msTemplatesWith(shadowTemplates)), indexShadowWeapons(shadowTemplates)
}
