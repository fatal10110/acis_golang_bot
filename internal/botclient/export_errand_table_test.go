package botclient

// The errand tables' seam (table (d)): a gatekeeper on a map that has none.

// AddGatekeeper spawns a gatekeeper with no destination on m at at, which puts
// a bot within StoreTownRadius of it in town: the town a member of a player's
// party holds its errand in. It changes no other behavior of the map the
// errand rounds, the craft cycles and the workshop orders play on.
func AddGatekeeper(m *TravelMap, at Point) {
	m.gatekeepers = append(m.gatekeepers, Gatekeeper{npcID: GatekeeperNPC, at: at})
}
