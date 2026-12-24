package botclient_test

// The specs of the trade on the new brain (the feature is internal/brain/feature_trade.go, its notes
// docs/new-brain/trade.md): the sale the bot makes to the player who asks, an exempt partner's trade,
// the request an errand under way declines, and the prompts' own answer to a trade request.
//
// The specs whose features are not all on the new brain wait: the hand-over's (market, workshop,
// project, store), the valuables' and the crafting loot's. The fares' and the crafting gift's
// (party, trade, "fares") wait for the party's own fares, which set the trade's hooks.
func init() {
	registerSpecs(
		TestSpecErrandTradeRequestDyes, TestSpecErrandTradeRequestEnchant, TestSpecErrandTradeRequestExchange, TestSpecErrandTradeRequestHunter,
		TestSpecErrandTradeRequestNewbie, TestSpecErrandTradeRequestShadow, TestSpecErrandTradeRequestShop, TestSpecErrandTradeRequestSigns, TestSpecErrandTradeRequestSupply,
		TestSpecErrandTradeRequestTrainer, TestSpecErrandTradeRequestWarehouse, TestSpecSessionPrompts, TestSpecStateBotParty, TestSpecTradeAnswers,
		TestSpecTradeCancelForgotten, TestSpecTradeCancelledByServer, TestSpecTradeCancels,
		TestSpecTradeExemptConfirmsAfterPartner, TestSpecTradeExemptLoad, TestSpecTradeExemptRange,
		TestSpecTradeRange, TestSpecTradeRangeOutOfSight, TestSpecTradeSale, TestSpecTradeTimeout,
	)
}
