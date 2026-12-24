package botclient_test

// The specs of the duels on the new brain (the feature is internal/brain/feature_duels.go and the
// package internal/brain/duels, its notes docs/new-brain/duels.md): the row "duel" that declines the
// challenge a persona that takes no duels is asked, answers the one it takes, and fights the duel
// from its first window to its end, the party duels of a leader and of a member, the hunter's decline
// and the exclusive state of a duel.
//
// The answer a persona that takes duels gives is the player hunting's (the D71 interface answerDuel),
// so TestSpecDuelAnswersByWhatTheBotMayDo, which is tagged duels alone, runs with both features on.
func init() {
	registerSpecs(
		TestSpecDuelAnswersByWhatTheBotMayDo, TestSpecDuelDeclinedWithoutTheMode, TestSpecDuelEndedByTheResult,
		TestSpecDuelFightsFromTheFirstWindow, TestSpecDuelHeldBy1940ThenFree, TestSpecDuelHoldsWithoutAnOpponent,
		TestSpecDuelLostEndDropsTheDuel, TestSpecDuelOneExplained1940HoldsNothing, TestSpecDuelPartyLeaderAnswers,
		TestSpecDuelPartyMemberDefeated, TestSpecDuelPartyMemberFightsTheOtherSide, TestSpecHunterDeclinesADuel,
		TestSpecStateDuel,
	)
}
