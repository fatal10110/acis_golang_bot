package botclient_test

// The specs of the valuables option on the new brain (the feature is internal/brain/feature_valuables.go,
// its notes docs/new-brain/valuables.md): the session's look, the round's ads, whispers, trade request
// and end, the budget and the cap, the errand rows of the round and the market chain's withdrawal that
// plays the look.
func init() {
	registerSpecs(
		TestSpecErrandPartyInvitationValuables, TestSpecErrandStatusValuables, TestSpecErrandTradeRequestValuables,
		TestSpecMarketChainWithdraw, TestSpecMarketChainWithdrawNoneCarried, TestSpecMarketChainWithdrawThenOrder,
		TestSpecOrderValuableSaleBeforeApply, TestSpecStoreValuables, TestSpecStoreValuablesBudget, TestSpecStoreValuablesBudgetSpent,
		TestSpecStoreValuablesLootBudget, TestSpecStoreValuablesNotYetOpen, TestSpecStoreValuablesSold, TestSpecStoreValuablesUnreleased,
		TestSpecValuablesAdBoard, TestSpecValuablesAdPacing, TestSpecValuablesAfterRound, TestSpecValuablesBudgetSpent,
		TestSpecValuablesCalledAway, TestSpecValuablesFirstLine, TestSpecValuablesFirstLineWait, TestSpecValuablesHaggle,
		TestSpecValuablesInvite, TestSpecValuablesKeeperMarked, TestSpecValuablesNoLook, TestSpecValuablesReplyCaps,
		TestSpecValuablesRoundCap, TestSpecValuablesRoundEnd, TestSpecValuablesTradeBudget, TestSpecValuablesTradeConfirm,
	)
}
