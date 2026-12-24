package botclient_test

// The specs of the private store on the new brain (the feature is internal/brain/feature_store.go, its notes
// docs/new-brain/store.md): the opening and its rows and title, the failed and refused openings, the holds, the
// deadline and the unsold loot's lowered prices, the attack and the call that quit it, the price trades read, and
// the errands, the status and the bot's state that read a store.
//
// The workshop's specs (store, workshop) and the ones that name the market, the project and the duels wait for
// their features.
func init() {
	registerSpecs(
		TestSpecErrandPartyInvitationStore, TestSpecErrandStatusStore, TestSpecStateStore,
		TestSpecStoreAnotherOwnersList, TestSpecStoreAttacked, TestSpecStoreAttackedAfterItClosed, TestSpecStoreClosedByTheServer,
		TestSpecStoreDeadline, TestSpecStoreForgetsASoldTemplatesPrice, TestSpecStoreForgetsWhatIsNoLongerCarried,
		TestSpecStoreHolds, TestSpecStoreLeavesOnACall, TestSpecStoreOpeningFails, TestSpecStoreOpens,
		TestSpecStoreRelistsWhatTheServerKept, TestSpecStoreRepricesUnsold, TestSpecStoreRows, TestSpecStoreSoldInPartKeepsItsPrice,
		TestSpecStoreTitle, TestSpecStoreWaitsForTheTownVisit, TestSpecTradeStorePrice,
	)
}
