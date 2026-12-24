package botclient_test

// The specs of the player hunting on the new brain (the feature is
// internal/brain/feature_playerhunting.go and the package internal/brain/playerhunting, its notes
// docs/new-brain/playerhunting.md): the rule "hunt" (the flagged, karma and war players of its tier, PK
// mode's victim) and the rule "challenge" (the bot's own duel challenge and the whispered duel it
// answers), and the war enemy the hunter goes for after the panel's order.
func init() {
	registerSpecs(
		TestSpecChallengeAnswersAWhisperedDuel, TestSpecChallengeAsksAPlayerAtItsSpot, TestSpecChallengeBotsShareTheirHolds,
		TestSpecChallengeHeldBy1940EndsWhereTheBotMoved, TestSpecChallengeHeldBy1940ThenFree, TestSpecChallengeHoldsBack,
		TestSpecChallengeLeaderChallengesAPartyDuel, TestSpecChallengeNeedsASpot, TestSpecChallengePacing,
		TestSpecChallengeWaitsForTheMonstersToClear, TestSpecChallengeWhisperDroppedWhenReachedLate,
		TestSpecHuntAttacksFlaggedAndKarmaPlayersOfItsTier, TestSpecHuntAvoidsItsKillerForHalfAnHour,
		TestSpecHuntHoldsBack, TestSpecHuntNeedsItsModes, TestSpecHuntPKModeTakesOneVictimAnHour,
		TestSpecHuntPicksTheNearestPlayer, TestSpecHuntTakesAWarEnemy, TestSpecHuntWaitsForTheFightAndTheStandLevels,
		TestSpecOrderPvPAfterApply,
	)
}
