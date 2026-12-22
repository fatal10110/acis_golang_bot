package botclient_test

// The specs of the spots the new brain passes: the ones whose "Features:" tags
// are all on it, played through rule "spot" with the hooks of the features not
// written yet off (a bot with no party, trip, market, outcome, supply trip or
// farming behind it). The others register with the last feature they name.
func init() {
	registerSpecs(
		TestSpecHunterRefusesMinions,
		TestSpecHunterRefusesNeighbors,
		TestSpecHunterFarmsFromTheShore,
		TestSpecHunterSpotClaims,
		TestSpecHunterSpotsAreNotShared,
		TestSpecHunterSpotWalksBack,
		TestSpecPassesOverClaimedSpot,
		TestSpecHunterSpotWaitsForTheFight,
	)
}
