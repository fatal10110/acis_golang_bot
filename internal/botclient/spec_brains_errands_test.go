package botclient_test

// The rows of the errand tables (spec_errand_table2_test.go) on the new brain: each
// registers once the feature its tags name is on it.
func init() {
	registerSpecs(
		TestSpecErrandPartyInvitationClassChange,
		TestSpecErrandTradeRequestClassChange,
		TestSpecErrandStatusClassChange,
		TestSpecErrandHoldsInTownClassChange,
		TestSpecErrandPartyInvitationGear,
		TestSpecErrandTradeRequestGear,
		TestSpecErrandStatusGear,
		TestSpecErrandHoldsInTownGear,
		TestSpecErrandHoldsInTownValuables,
		TestSpecErrandHoldsInTownCraft,
		TestSpecErrandHoldsInTownWorkshop,
	)
}
