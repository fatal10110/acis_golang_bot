package botclient_test

// The specs of the party's fares and its crafting hand-over on the new brain (the feature is
// internal/brain/feature_party.go with the tag "fares", its notes docs/new-brain/party-fares.md): the
// fare a leader calls and a giver hands over by a trade, the hand-over of the crafting items a member
// owes its keeper, the give-ups of both and the order of their handlers before the world applies an
// event, and the carry trip the fares wait for.
//
// The crafting loot's specs (spec_party_loot_test.go) joined the registered ones with the crafting (#1497): the
// seven whose tags are all covered; the rest wait for the workshop, market, shop and loot's own tags.
func init() {
	registerSpecs(
		TestSpecCraftGiveGiveUp, TestSpecFareGiveUp, TestSpecOrderCraftGiveBeforeApply, TestSpecOrderFareBeforeApply,
		TestSpecPartyCarryTrip, TestSpecPartyFareCall, TestSpecPartyFareFails, TestSpecPartyFareGiverGates,
		TestSpecPartyFareGiverLeaves, TestSpecPartyFareGiverUnseenReceiver, TestSpecPartyFareGiverUnseenAtReportedPlace,
		TestSpecCraftGiveWalksToTheReceiversLastPlace, TestSpecPartyFareHandOver,
		TestSpecPartyLootAsideAfterFailedHandOver, TestSpecPartyLootAsideIsNotSold, TestSpecPartyLootGiverCancels, TestSpecPartyLootGiverCloses,
		TestSpecPartyLootHandOverFails, TestSpecPartyLootHandsOverToWorkshop, TestSpecPartyLootLeavesCraftingForWorkshop,
		TestSpecPartyFareReceiver, TestSpecPartyFareTradeRange,
	)
}
