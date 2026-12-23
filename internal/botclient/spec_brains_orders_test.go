package botclient_test

// The specs of the panel orders feature the new brain passes: those tagged
// orders alone, with the kernel, combat or spots, and TestSpecTownRotationOrder, which
// registers with the town hops in spec_brains_townhops_test.go (the feature is
// internal/brain/orders, entered by internal/brain/feature_orders.go). The two
// that name the outcome, TestSpecOrderStayAfterApply and
// TestSpecOrderStayDeathBeforeSpotLeave, register in spec_brains_outcome_test.go.
//
// Not registered, by the tag the new brain lacks:
//   - store, market, crafting: the session spec of spec_session_test.go that names
//     orders (TestSpecSessionReleasesAtEachEnd).
//   - party: TestSpecRestCommanderHit of spec_rest_test.go, the party's
//     orders specs of spec_feature_switches_test.go.
func init() {
	registerSpecs(
		TestSpecHunterRefusesPartyOrders,
		TestSpecHunterStayStops,
		TestSpecHunterStayStillFightsBack,
		TestSpecHunterGoesToASpot,
		TestSpecHunterLogsOutOnOrder,
		TestSpecSessionEndsWith,
	)
}
