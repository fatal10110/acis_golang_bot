package botclient_test

// The specs of the enchanting on the new brain (docs/new-brain.md section 2; the feature is
// internal/brain/feature_enchant.go): the nine specs tagged enchant alone, and the two that
// name the features it reads, WaitsForTheGear (enchant, gear: gear.md held it back until
// this feature) and KeepsTheScrollsOfTheGradeItWears (enchant, shop), registered unchanged.
func init() {
	registerSpecs(
		TestSpecEnchantAnswersAGoneTarget,
		TestSpecEnchantBacksOff,
		TestSpecEnchantChoosesTheScroll,
		TestSpecEnchantExchange,
		TestSpecEnchantKeepsTheScrollsOfTheGradeItWears,
		TestSpecEnchantOnlyInTown,
		TestSpecEnchantRunsOutOfScrolls,
		TestSpecEnchantStopsAtSafeLevel,
		TestSpecEnchantTakesThePieceInOrder,
		TestSpecEnchantWaitsForTheGear,
		TestSpecEnchantWaitsWhileBusy,
	)
}
