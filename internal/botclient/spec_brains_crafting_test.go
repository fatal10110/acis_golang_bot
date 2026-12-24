package botclient_test

// The specs of the clan crafter on the new brain (the feature is internal/brain/feature_crafting.go,
// its notes docs/new-brain/crafting.md): the cycle, the recipes it learns, the craft orders, the
// crystallizing of the gear it withdraws and the errands an order or a rest meets.
func init() {
	registerSpecs(
		TestSpecCraftOrderDelivered, TestSpecCraftOrders, TestSpecCraftOrdersAnswers,
		TestSpecCrafterAborts, TestSpecCrafterAnswers, TestSpecCrafterBreaker, TestSpecCrafterClaimLapses,
		TestSpecCrafterCrystallizeTooLow, TestSpecCrafterCrystallizes, TestSpecCrafterCycle,
		TestSpecCrafterFillsFromBag, TestSpecCrafterFillsFromWarehouse, TestSpecCrafterLeavesMembersCredit,
		TestSpecCrafterLearnsPlannedScroll, TestSpecCrafterOpensBook, TestSpecCrafterPublishesShotGrades,
		TestSpecCrafterWalksToKeeper, TestSpecCrafterWeightGuard,
		TestSpecErrandPartyInvitationCraft, TestSpecErrandStatusCraft, TestSpecErrandTradeRequestCraft,
		TestSpecRecipeInCombat, TestSpecRecipeKnownBook, TestSpecRecipeLearn, TestSpecRecipeNoScroll,
		TestSpecRecipeOpenRefused, TestSpecRecipeOpenTimeout, TestSpecRecipeRefused, TestSpecRecipeSubclass,
		TestSpecRecipeTimeout, TestSpecRestCrafter, TestSpecRestPartyCraftRest,
	)
}
