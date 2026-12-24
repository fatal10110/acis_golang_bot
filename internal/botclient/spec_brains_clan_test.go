package botclient_test

// The specs of the clan member option on the new brain (the feature is internal/brain/feature_clan.go,
// its notes docs/new-brain/clan.md): what a member keeps, deposits and withdraws at its supply trip's
// visit and the shot orders it posts.
func init() {
	registerSpecs(
		TestSpecClanDepositKept, TestSpecClanInactive, TestSpecClanNoShotOrderWithoutGrades, TestSpecClanShotOrder,
		TestSpecClanWithdrawOwned, TestSpecClanWithdrawUnanswered,
	)
}
