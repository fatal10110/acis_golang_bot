package botclient_test

// The specs of the PvP guards the new brain passes: the world model and the
// fight rule (TestSpecFirstDecisionToFightBack is the one spec tagged pvp that
// needs nothing else), and the guards, the break-off and the karma
// (TestSpecHunterGuardEscapesTheCast and TestSpecHunterGuardStopsTheAttack play
// the rule "guard", TestSpecOrderGuardBeforeFightCount reads the sent hooks
// guardSent and fightSent, TestSpecOrderKarmaBeforeApply the handler "karma",
// which counts a death to a player by who hit the bot before the Die clears the
// attackers). The duel ground, the CP stock and the mix table have no spec of
// their own: the specs that play the duel ground are tagged duels, which is not
// due until that feature lands.
//
// Retagged, comment only, so that they register with the feature they need:
//   - playerhunting: TestSpecOrderPvPAfterApply asks whether the hunter goes
//     for a war enemy (the rule "hunt"), which only that feature plays (the
//     war mark it drops with the bot's clan is this feature's: the package's
//     TestWarMarkEndsWithTheClan holds it).
//   - TestSpecOrderKarmaFilterBeforeRules is tagged training as well: at karma
//     0 it wants the bot to click the trainer, the row "train" of the training
//     feature, so it registers with that feature (spec_brains_training_test.go).
func init() {
	registerSpecs(
		TestSpecFirstDecisionToFightBack,
		TestSpecHunterGuardEscapesTheCast, TestSpecHunterGuardStopsTheAttack, TestSpecOrderGuardBeforeFightCount,
		TestSpecOrderKarmaBeforeApply,
	)
}
