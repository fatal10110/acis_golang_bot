package botclient_test

// The specs of the Symbol Maker errand on the new brain (docs/new-brain.md section 2; the
// feature is internal/brain/feature_dyes.go): the thirteen specs tagged dyes alone and the
// three tagged dyes and shop (the shop is on the brain), registered unchanged. The three
// that read the shop (KeepsThePlannedDyesOutOfTheJunk, BoughtForTheSymbolsItPays,
// MakeTheShopVisitDue) play the dyes through the kernel's list of needs and the shop's
// PlannedDye hook, which the entry sets.
func init() {
	registerSpecs(
		TestSpecDyesBacksOff,
		TestSpecDyesBoughtForTheSymbolsItPays,
		TestSpecDyesDrawsTheTable,
		TestSpecDyesDrawsWhatTheModelValues,
		TestSpecDyesDrawsWhatTheWindowOffers,
		TestSpecDyesKeepsThePlannedDyesOutOfTheJunk,
		TestSpecDyesKeepsToTheMakersNearby,
		TestSpecDyesLeavesAFightAlone,
		TestSpecDyesMakeTheShopVisitDue,
		TestSpecDyesRemovalRefused,
		TestSpecDyesRemovesBeforeItDraws,
		TestSpecDyesSettlesOnTheAnswer,
		TestSpecDyesStartsWhenWorthIt,
		TestSpecDyesTeleported,
		TestSpecDyesWalksToAMakerOutOfSight,
		TestSpecDyesWearsThePersonasTable,
	)
}
