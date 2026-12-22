package botclient_test

// The specs of the PvP guards' first third the new brain passes: the world
// model and the fight rule. TestSpecFirstDecisionToFightBack is the one spec
// tagged pvp that needs nothing else.
//
// Retagged, comment only, so that they register with the feature they need:
//   - guard (the second third of pvp: the guards, the break-off and the
//     karma, whose pvp-b entry adds the tag): TestSpecHunterGuardEscapesTheCast
//     and TestSpecHunterGuardStopsTheAttack play the rule "guard",
//     TestSpecOrderGuardBeforeFightCount reads the sent hooks guardSent and
//     fightSent, TestSpecOrderKarmaFilterBeforeRules the karma filter.
//   - playerhunting: TestSpecOrderPvPAfterApply asks whether the hunter goes
//     for a war enemy (the rule "hunt"), which only that feature plays (the
//     war mark it drops with the bot's clan is this feature's: the package's
//     TestWarMarkEndsWithTheClan holds it).
func init() {
	registerSpecs(
		TestSpecFirstDecisionToFightBack,
	)
}
