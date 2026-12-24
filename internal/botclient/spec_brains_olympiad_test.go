package botclient_test

// The specs of the Olympiad on the new brain (the feature is internal/brain/feature_olympiad.go and
// the package internal/brain/olympiad, its notes docs/new-brain/olympiad.md): the registration at
// the Grand Olympiad Manager and its answers, the wait on the waiting list and the match with its
// drawn opponent.
//
// The four specs of the class change that play Olympiad (TestSpecClassChangeNoble, ...NobleBeforeProfession,
// ...NobleDue and ...GMSetClass) are tagged classchange and olympiad: the olympiad's NobleDue is the
// hook that asks the master for noblesse, so they register here, where the hook is set.
func init() {
	registerSpecs(
		TestSpecOlympiadRegistersAtTheManager, TestSpecOlympiadWaitsThenUnregisters, TestSpecOlympiadRefusalStopsTheDay,
		TestSpecOlympiadRefusalPage, TestSpecOlympiadNoAnswer, TestSpecOlympiadPageWithoutTheLink,
		TestSpecOlympiadRegistersOnlyWhereTheServerTakesIt, TestSpecOlympiadFightsTheDrawnOpponent,
		TestSpecOlympiadControlFlaggedAttackerOutsideAMatch, TestSpecOlympiadHoldsUntilTheMatchEnds,
		TestSpecOlympiadStaleCallLapses, TestSpecOlympiadShotsBackOn,
		TestSpecClassChangeNoble, TestSpecClassChangeNobleBeforeProfession, TestSpecClassChangeNobleDue,
		TestSpecClassChangeGMSetClass,
	)
}
