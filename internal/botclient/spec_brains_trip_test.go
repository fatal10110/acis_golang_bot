package botclient_test

// The specs of the gatekeeper trip the new brain passes: the ones whose
// "Features:" tags are all on it, played through rule "travel" with the hooks
// of the features not written yet off (a bot with no party, town hops, supply
// trip, gear, market or project behind it). The others register with the last
// feature they name.
func init() {
	registerSpecs(
		TestSpecHunterTripToItsSpot,
		TestSpecHunterTripNeedsTheFare,
		TestSpecHunterTripGivesUp,
	)
}
