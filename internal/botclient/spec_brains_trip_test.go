package botclient_test

// The specs of the gatekeeper trip the new brain passes: the ones whose
// "Features:" tags are all on it, played through rule "travel" with the hooks
// of the features not written yet off (a bot with no party, town hops, supply
// trip, gear, market or project behind it). The others register with the last
// feature they name.
//
// The hunter's rows of the errand tables (spec_errands_test.go) are here: its
// gatekeeper trip is the one errand the new brain holds, read through the errand
// fact (docs/new-brain/errand.md). Its trade rows wait for trade, whose absence
// declines every request and proves nothing.
func init() {
	registerSpecs(
		TestSpecHunterTripToItsSpot,
		TestSpecHunterTripNeedsTheFare,
		TestSpecHunterTripGivesUp,
		TestSpecErrandPartyInvitationHunter,
		TestSpecErrandStatusHunter,
	)
}
