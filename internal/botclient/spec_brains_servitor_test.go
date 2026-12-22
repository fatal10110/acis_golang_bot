package botclient_test

// The specs of the servitor feature the new brain passes: the four of
// spec_hunter_servitor_test.go, tagged servitor alone.
//
// Not registered, by the tag the new brain lacks: party, in
// TestSpecRestPartyGapSummonsNothing (rest, party, servitor), which waits for
// the party feature.
func init() {
	registerSpecs(
		TestSpecHunterServitorSummons,
		TestSpecHunterServitorSummonsAgain,
		TestSpecHunterServitorHeals,
		TestSpecHunterServitorGuards,
	)
}
