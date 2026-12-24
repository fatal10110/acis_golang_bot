package botclient_test

// The specs of the market and of the demand hunts on the new brain (the feature is
// internal/brain/feature_market.go, its notes docs/new-brain/market.md and docs/new-brain/demand.md):
// the visits at other players' stores and workshops, the listing cache, the market board's
// listings, the orders and the chain, the customer sale's hand-over, the demand hunt and the demand
// party, and the market's rows of the errand specs. The tag "demand" is no package: its specs (the
// gear ledger's published pieces, the status' hunt orders) are the market's.
//
// The specs whose features are not all on the new brain wait: the valuables' chain withdrawal, the
// workshop's, the project's, the crafting's and the store's (docs/new-brain/demand.md lists them).
func init() {
	registerSpecs(
		TestSpecErrandHoldsInTownMarket, TestSpecErrandPartyCallMarket, TestSpecErrandPartyInvitationMarket,
		TestSpecErrandPartyInvitationWorkshop, TestSpecErrandStatusMarket, TestSpecErrandStatusWorkshop,
		TestSpecErrandTradeRequestMarket, TestSpecErrandTradeRequestWorkshop, TestSpecExchangeLuxuryBuysCrystalsFromAStore,
		TestSpecFollowDropsTheMarketVisitWhenTheLeaderLeaves, TestSpecGearLedgerPublishesTheArrowsItLacks, TestSpecGearLedgerPublishesTheScrollsItLacks,
		TestSpecHandoverSaleBuyerOutOfSight, TestSpecHandoverSaleCancels, TestSpecHandoverSaleFailures,
		TestSpecHandoverSaleHolder, TestSpecHandoverSaleItemGone, TestSpecHandoverSaleUnclaimed,
		TestSpecHandoverSaleWalks, TestSpecMarketBoardEndsKinds, TestSpecMarketBoardOrder,
		TestSpecMarketBoardOrderStart, TestSpecMarketBoardSale, TestSpecMarketBoardSaleStart,
		TestSpecMarketBoardTrip, TestSpecMarketBoardTripEnds, TestSpecMarketBoardTripStart,
		TestSpecMarketChainWithdrawNone, TestSpecMarketClickLimit,
		TestSpecMarketCooldownAfterPurchase, TestSpecMarketDemandFind, TestSpecMarketDemandLowerHold,
		TestSpecMarketDemandParty, TestSpecMarketDemandPartyRefused, TestSpecMarketDemandWalks,
		TestSpecMarketDemandWantWithdrawn, TestSpecMarketNearestStore, TestSpecMarketNoList,
		TestSpecMarketNoPurchaseAnswer, TestSpecMarketOrderEnds, TestSpecMarketOrderMPTimeout,
		TestSpecMarketOrderMax, TestSpecMarketOrderMissingGone, TestSpecMarketOrderMissingTwice,
		TestSpecMarketOrderNotEnoughMP, TestSpecMarketOrderPacing, TestSpecMarketOrderWaitsForMP,
		TestSpecMarketOrdersChain, TestSpecMarketPackagedList, TestSpecMarketPeekBuysStoreGear,
		TestSpecMarketPeekGap, TestSpecMarketRows, TestSpecMarketSale,
		TestSpecMarketSaleUnanswered, TestSpecMarketStandsUp, TestSpecMarketStoreChoice,
		TestSpecMarketStoreLost, TestSpecMarketVisitBuys, TestSpecMarketVisitStarts,
		TestSpecMarketWalksUp, TestSpecOrderHandoverBeforeApply, TestSpecSignsFarms,
		TestSpecPartyLootBoardHandOverCancels, TestSpecPartyLootBoardHandOverTrade, TestSpecPartyLootBoardPostLapses,
		TestSpecPartyLootPostsTheKeptOre, TestSpecStatusOrders,
	)
}
