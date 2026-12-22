package botclient_test

// The specs of the combat feature the new brain passes: the specs tagged
// combat alone. TestSpecOrderStandCasterBeforeCastEnd casts Spoil and
// TestSpecOrderSendBeforeRecord answers prompts and casts Spoil, so their tags
// name those features and they register with the last of them.
func init() {
	registerSpecs(
		TestSpecDrinksPotionGained,
		TestSpecHunterGoal,
		TestSpecHunterCombatDrinksAPotion,
		TestSpecHunterCombatDrinksWhenCrowded,
		TestSpecHunterCombatFightsBack,
		TestSpecHunterCombatFightsFlaggedPlayers,
		TestSpecHunterCombatHealsItself,
		TestSpecHunterCombatPicksTheHardestHitter,
		TestSpecHunterCombatRunsAtCriticalHP,
		TestSpecHunterCombatRunsWhenOutnumbered,
		TestSpecHunterCombatStandsUp,
		TestSpecOrderOnceCastBeforeCastEnd,
		TestSpecToggleCover,
	)
}
