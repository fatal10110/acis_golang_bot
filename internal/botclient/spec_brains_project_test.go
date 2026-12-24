package botclient_test

// The specs of the recipe project and the recipe scroll sale on the new brain (the feature is
// internal/brain/feature_project.go, its notes docs/new-brain/project.md): the project's start, its
// play time, its replacement, its abandonment and its end, the private warehouse's deposits and
// withdrawals for it, the scroll sale's posts, wants and trades, and what the shop keeps for the
// recipes. TestSpecInspection and TestSpecSwitchFeatureOff carry the workshop too: the workshop landed
// first (#1524), so this lane registers them.
func init() {
	registerSpecs(
		TestSpecProjectAbandoned, TestSpecProjectDeposits, TestSpecProjectMaxAge, TestSpecProjectOutgrown,
		TestSpecProjectPlayed, TestSpecProjectReplace, TestSpecProjectRestored, TestSpecProjectScrollLost,
		TestSpecProjectStart, TestSpecProjectWithdraws, TestSpecScrollSalePostWaits, TestSpecScrollSalePosts,
		TestSpecScrollSaleTrade, TestSpecScrollSaleTradeCancels, TestSpecScrollSaleWant, TestSpecShopKeepsForRecipes,
		TestSpecInspection, TestSpecSwitchFeatureOff,
	)
}
