package botclient_test

// The specs of the siege on the new brain (the feature is internal/brain/feature_siege.go and the
// package internal/brain/siege, its notes docs/new-brain/siege.md): the walk out of a running
// battlefield, the lists of the bot's side, the fight against the other side, the deaths, the
// block's end and the spots and walks that keep out of a running battlefield; the two kernel specs
// that need the siege's lists (the bypass gate and the late write) register here.
func init() {
	registerSpecs(
		TestSpecSiegeAsksTheListOfItsSide, TestSpecSiegeBlockLapsesAfterTwoHours,
		TestSpecSiegeCarriedBotAsksNoList, TestSpecSiegeDeathsKeepTheBotInUntilTheFifth,
		TestSpecSiegeDefenderFightsAttackers, TestSpecSiegeEndOpensTheBattlefield,
		TestSpecSiegeFightsTheOtherSide, TestSpecSiegeFindsItsCastleInTheLists,
		TestSpecSiegeKeepsSpotsOutOfARunningBattlefield, TestSpecSiegeLeaveIsAlwaysOn,
		TestSpecSiegeLeaveWalksOutOfARunningBattlefield,
		TestSpecSiegeLeavesWhenNoListHoldsItsClan, TestSpecSiegeLeavingBotFightsBack,
		TestSpecSiegeLeftNoticeOpensTheBattlefield, TestSpecSiegeListsKeepTheBypassGate,
		TestSpecSiegeNeverFightsItsOwnSideBack, TestSpecSiegeNoWayOutLetsTheLaterRulesRun,
		TestSpecSiegeTakesNoPartWithoutAWayToItsBattlefield, TestSpecSiegeTakingPartLeavesAClanHall,
		TestSpecSiegeWaitsFiveSecondsForTheLastList, TestSpecSiegeWalkGoesRoundARunningBattlefield,
		TestSpecGateHoldsWhenTheWriteIsLate,
	)
}
