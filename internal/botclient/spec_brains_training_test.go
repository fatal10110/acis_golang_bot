package botclient_test

// The specs of the trainer on the new brain (docs/new-brain.md section 2; the
// feature is internal/brain/feature_training.go): the ones whose "Features:" tags
// are all on it now that training has landed, whichever file they live in:
// the trainer's page and its stop records (spec_shared_test.go,
// spec_trainer_stop_test.go), the learn of the combat toggles, the gatekeeper hop
// (training and trip), its give-up record, the order's karma filter before the rule
// (with pvp, kernel and guard), the status's errand (with status), the class
// change's transfer (classchange and training) and the shop's spellbook specs
// (shop and training: the shop landed first, so this feature registers them).
//
// What stays out waits for another feature: the party's invitation and the trade
// request to a trainer's visit, the holds in town (party, supplytrip), the states
// of the duel, the store and the bot party, and the switch of every errand's
// feature off.
func init() {
	registerSpecs(
		TestSpecTrainerPageOpensSkillList,
		TestSpecTrainerWalkStopRecord,
		TestSpecTrainerTalkStopRecord,
		TestSpecToggleLearn,
		TestSpecTrainerHop,
		TestSpecTrainerHopNotTaken,
		TestSpecTrainerGiveUpRecord, TestSpecErrandGiveUpRecord,
		TestSpecOrderKarmaFilterBeforeRules,
		TestSpecErrandStatusTrainer,
		TestSpecClassChangeTransfer,
		TestSpecShopBuysSpellbook,
		TestSpecShopSellsTheSpellbookAfterTheLearn,
		TestSpecShopSellsAnUnwantedSpellbook,
		TestSpecShopSpellbookNotBought,
	)
}
