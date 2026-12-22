package botclient_test

// The specs of the outcome (the spot stay record) the new brain passes: those
// whose "Features:" tags are all on it with the outcome, the spot table and
// the orders' stay (the feature is internal/brain/outcome, entered by
// internal/brain/feature_outcome.go). TestSpecOutcomeRecord, which also names
// the use meter, registers in spec_brains_usemeter_test.go.
//
// Not registered, by the tag the new brain lacks:
//   - death: TestSpecSpotTableMonsterDeath.
//   - party: TestSpecSpotTablePartyStay.
func init() {
	registerSpecs(
		TestSpecOutcomeRecordNames,
		TestSpecOrderStayAfterApply,
		TestSpecOrderStayDeathBeforeSpotLeave,
		TestSpecSpotTableFedDuringStay,
		TestSpecSpotTablePvPDeath,
		TestSpecSpotTableDeathWithoutAttacker,
		TestSpecSpotTableDeathWithTarget,
		TestSpecSpotTableNoDeathChangesNothing,
		TestSpecSpotTableClaim,
	)
}
