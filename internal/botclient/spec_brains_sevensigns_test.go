package botclient_test

// The specs of the Seven Signs member on the new brain (docs/new-brain.md
// section 2; the feature is internal/brain/feature_sevensigns.go): the visit to
// the Dusk Priestess, its links and its priest stop, played through rule "signs"
// with the trip and spots of the brain wired to what the visit read.
//
// TestSpecSignsFarms is not listed: it reads Status.SignsEvents, which the market's
// demand fields write (status.Hooks.Demand), so it is tagged sevensigns and market
// and falls due with the market feature.
func init() {
	registerSpecs(
		TestSpecSignsAcceptedRests,
		TestSpecSignsVote,
		TestSpecSignsAnswersRest,
		TestSpecSignsUnansweredShun,
		TestSpecSignsVisitStarts,
		TestSpecSignsNotInCombat,
		TestSpecSignsPriestStop,
		TestSpecSignsPriestPages,
		TestSpecSignsPriestSilentDrop,
		TestSpecSignsPriestListID,
		TestSpecSignsHeldLinksDoNotCount,
		TestSpecSignsLinksCapped,
	)
}
