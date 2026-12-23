package botclient_test

// The specs of the town hops on the new brain (docs/new-brain.md section 2; the
// feature is internal/brain/feature_townhops.go): the twelve specs tagged
// townhops, whose other tags are trip, idle, spots and orders. The hop's frames
// are rule "travel"'s; the spell, the fare, the gatekeeper and the destination
// are decided by the feature's PlanHop, and the rotation by its Rotate.
func init() {
	registerSpecs(
		TestSpecTownHop,
		TestSpecTownHopFare,
		TestSpecTownHopReach,
		TestSpecTownHopNever,
		TestSpecTownHopDestinations,
		TestSpecTownHopAffordableDestination,
		TestSpecTownHopRefused,
		TestSpecTownHopIdleDrift,
		TestSpecTownRotation,
		TestSpecTownRotationHop,
		TestSpecTownRotationOrder,
		TestSpecTownPersonaHops,
	)
}
