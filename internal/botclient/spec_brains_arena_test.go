package botclient_test

// The specs of the arena trip on the new brain (the feature is internal/brain/feature_arena.go and
// the package internal/brain/arena, its notes docs/new-brain/arena.md): the trip's timer and its
// conditions, the walk or the gatekeeper to the arena, the fight inside, the leave and the deaths
// that keep or end the trip, with the arena rows of the errand tables and the party channel's two
// arena specs.
//
// TestSpecArenaOutOfReachIsNoTrip was tagged "arena, walk": walk is a package of the kernel, not a
// feature (docs/new-brain.md section 2), so the tag could never be covered; it is retagged "arena"
// (the Features line only, no assertion), as the supply trip's four walk specs were.
func init() {
	registerSpecs(
		TestSpecArenaAttackedFightsBackByItsOwnRule, TestSpecArenaByGatekeeperNeedsTheWayBack,
		TestSpecArenaDeathsKeepTheTripUntilTheFifth, TestSpecArenaDoesNotFightBelowItsStandLevels,
		TestSpecArenaFightsPlayersOfItsTierInside, TestSpecArenaFightsTheNearestPlayer,
		TestSpecArenaFirstTripWaitsForItsDelay, TestSpecArenaGoesToTheNearestArena,
		TestSpecArenaLeaveEscapesACastInFlight, TestSpecArenaLeaveWalksBackAndRearms,
		TestSpecArenaLeavesAfterBeingAlone, TestSpecArenaLeavesAfterTheStay,
		TestSpecArenaMysticTakesTheGateToTheDeepestArena, TestSpecArenaNeedsTheBotFreeAndTheMode,
		TestSpecArenaOutOfReachIsNoTrip, TestSpecArenaOutOfTheMapTakesTheGateOnce, TestSpecArenaPicksByRow,
		TestSpecArenaSitsBelowItsStandLevelsAndStandsToFight, TestSpecArenaStaysWithCompany,
		TestSpecArenaStepsInBeforeItSits, TestSpecArenaTeleportEndsTheTrip, TestSpecArenaTripReleasesTheSpot,
		TestSpecErrandHoldsInTownArena, TestSpecErrandPartyInvitationArena, TestSpecErrandStatusArena,
		TestSpecErrandTradeRequestArena, TestSpecPartyChannelMateIsSparedInTheArena,
		TestSpecPartyChannelRefreshesInAnArena,
	)
}
