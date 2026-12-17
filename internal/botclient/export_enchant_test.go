package botclient

// The enchant specs' seam: game data with the gear templates of the white-box
// tests and a gatekeeper, which is what puts a bot in town.

// EnchantTravel is game data with the gear templates of the gear tests
// (gearTemplates) and one gatekeeper at gatekeeper, so the bot is in town
// within StoreTownRadius of it. It has no merchant, trainer or maker: no rule
// but the enchant's has an errand to run.
func EnchantTravel(gatekeeper Point) *TravelMap {
	gear, shopGear := indexGear(gearTemplates, nil)
	return &TravelMap{
		gear: gear, shopGear: shopGear,
		gatekeepers: []Gatekeeper{{npcID: GatekeeperNPC, at: gatekeeper}},
	}
}
