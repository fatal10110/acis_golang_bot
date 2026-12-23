package botclient_test

// The specs of the shop's visit the new brain passes: the ones whose
// "Features:" tags are all on it (kernel, the hunter's features and shop), played
// through rule "shop" with the hooks of the features not written yet off (a bot
// with no gear, market, multisell, supply trip or training behind it). The others
// register with the last feature they name: the specs of the gear goal's
// merchant (gear), the trainer's books (registered with training, which landed
// second: spec_brains_training_test.go), the party's raise scrolls
// (party) and the supply trip's and the trade's errand rows.
//
// The shop's row of the errand tables (spec_errands_test.go) is here: its visit is
// an errand the new brain holds, read through the errand fact
// (docs/new-brain/errand.md).
func init() {
	registerSpecs(
		TestSpecShopVisit,
		TestSpecShopDue,
		TestSpecShopGivesUp,
		TestSpecShopKeepsWhatItsHookKeeps,
		TestSpecShopGoesOnForWantsSoldElsewhere,
		TestSpecShopTeleported,
		TestSpecShopRetryAfterTeleport,
		TestSpecShopRetryKeptOnATripLanding,
		TestSpecShopSellerChoice,
		TestSpecShopSellLinkCase,
		TestSpecShopPageWithNothingToAsk,
		TestSpecShopSaleAnswer,
		TestSpecShopWantsBudget,
		TestSpecShopWantsDue,
		TestSpecShopWantsExtras,
		TestSpecShopWantsReagents,
		TestSpecShopWantsCastNeedsTheReagent,
		TestSpecShopWantsReagentsAreNoJunk,
		TestSpecShopWantsArrows,
		TestSpecShopWantsKeepSet,
		TestSpecShopWantsBuffPotion,
		TestSpecErrandStatusShop,
	)
}
