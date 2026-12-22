package botclient_test

// The specs of the party claims the new brain passes: the partyclaim package
// alone. The specs that answer an invitation through rule prompt are tagged
// prompts too, and register with that feature.
func init() {
	registerSpecs(
		TestSpecPartyClaimPendingSurvivesTheWindow,
		TestSpecPartyClaimTakenEndsWithParty,
		TestSpecPartyClaimTakenKeptInParty,
		TestSpecPartyClaimTakenLapses,
		TestSpecPartyClaimTakenReleasedOnStop,
	)
}
