package botclient_test

// The specs of the farming feature on the new brain (docs/new-brain.md section
// 2; the feature is internal/brain/feature_farming.go): the hunter at its spot
// attacks the monsters it farms, the order of the death breaker before the world
// applies a Die (farming reads the breaker's marks), and the specs of rest that
// need a farmed spot (the rest levels, the plain hit, the wait for the fight),
// which rest's lane left for this one. TestSpecRestLevelsMemberKeepsRow and
// TestSpecRestPlainHitMeleePolicy are not registered: they carry the party.
func init() {
	registerSpecs(
		TestSpecHunterFarmsAtItsSpot, TestSpecOrderDeathBreakerBeforeApply,
		TestSpecRestLevelsNeed, TestSpecRestLevelsKeepsRows, TestSpecRestLevelsPersonaWins, TestSpecRestLevelsAtTheStart,
		TestSpecRestPlainHitFightsOn, TestSpecRestPlainHitSitsAsToday, TestSpecRestPlainHitHP, TestSpecRestWaitsForTheFight,
	)
}
