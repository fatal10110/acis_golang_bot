package botclient_test

// The specs of the party-matching rooms on the new brain (the feature is
// internal/brain/feature_partyrooms.go, its notes docs/new-brain/partyrooms.md): the rooms a
// support bot lists, enters and leaves, the invitation to one and the errand specs that
// call both the party and the rooms.
func init() {
	registerSpecs(
		TestSpecErrandPartyInvitationShop, TestSpecErrandPartyInvitationSupply,
		TestSpecErrandPartyInvitationTrainer, TestSpecPartyRoomClosedLeavesWaitingList, TestSpecPartyRoomFill,
		TestSpecPartyRoomFillAsBotsEnter, TestSpecPartyRoomGivesUpAndRetries,
		TestSpecPartyRoomIgnoresOtherMessages, TestSpecPartyRoomInPartyWithdrawsAtEnd,
		TestSpecPartyRoomInviteAccepted, TestSpecPartyRoomInviteAnsweredOnWaitingList,
		TestSpecPartyRoomInviteDeclined, TestSpecPartyRoomInviteNoListTurn,
		TestSpecPartyRoomInviteNoPartyInvitation, TestSpecPartyRoomInviteWhileAsked,
		TestSpecPartyRoomListPacingAcrossBots, TestSpecPartyRoomListsNotOnErrand, TestSpecPartyRoomListsOnItsCadence,
		TestSpecPartyRoomListsOnlyWhileFree, TestSpecPartyRoomPicksARoom, TestSpecPartyRoomRefusedJoin,
		TestSpecPartyRoomStrandedFromFirstWakeListsAtOnce, TestSpecPartyRoomStrandedListsAtOnce,
		TestSpecPartyRoomStrandedListsOnItsCadenceAfterwards,
	)
}
