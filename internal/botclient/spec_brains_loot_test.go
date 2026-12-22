package botclient_test

// The specs of the loot feature the new brain passes: those tagged loot alone
// or with the kernel, combat and rest (docs/new-brain.md section 2; the feature
// is internal/brain/feature_loot.go).
//
// The ground-pile specs (TestSpecGroundLog...) built the present brain with
// botclient.LoggingBrain. Their builder takes the brain the spec runs on, as
// newLogged does (spec_orders_death_test.go): on the new brain the logger is
// the configuration's, set where the driver builds the brain. The builder
// only, the assertions are the ones they had.
//
// Not registered, by the tag the new brain lacks:
//   - party: TestSpecLootTwoBotsTakeDifferentItems and the TestSpecPartyDrop
//     specs, which build the present brain for a party of bots.
//   - gear: TestSpecGroundLootTakesBetterGear.
//   - the specs tagged with many features (TestSpecStateDuel, TestSpecStateStore,
//     TestSpecStateBotParty).
func init() {
	registerSpecs(
		TestSpecLootPassesOverClaimedItem,
		TestSpecLootPassesOverClaimedDrop,
		TestSpecGroundLootTakesItsKillFirst,
		TestSpecLootKeepsClaimWhileAfterItem,
		TestSpecLootFreesGivenUpItem,
		TestSpecLootLeavesItemTakenOver,
		TestSpecLootStoppedBotsClaimLapses,
		TestSpecLootPickedUpItemLosesItsClaim,
		TestSpecGroundLootByPolicy,
		TestSpecGroundLootStopsAtTheLoadCap,
		TestSpecGroundLootWaitsOutTheLock,
		TestSpecHunterLootTakesItsKill,
		TestSpecHunterLootGround,
		TestSpecHunterLootStopsWhenLoaded,
		TestSpecHunterOverweightDrops,
		TestSpecHunterOverweightSheds,
		TestSpecLootTakesBackLapsedClaim,
		TestSpecLootTakesBackItemTakenOver,
		TestSpecLootLapsedClaimWaitsOutOfRadius,
		TestSpecGroundLogOverThreshold,
		TestSpecGroundLogSpacing,
		TestSpecGroundLogSpacingAcrossSessions,
		TestSpecRestWaitsForTheStance,
	)
}
