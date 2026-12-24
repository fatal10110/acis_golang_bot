package botclient_test

// The specs of the party's PvP on the new brain (the feature is internal/brain/feature_partypvp.go
// and the package internal/brain/partypvp, its notes docs/new-brain/partypvp.md): the party's enemy
// set, the enemy healer first, the pull on the attacker of a weak member, the assist on the leader's
// target, the bot's healer behind the leader, the self buffs against archers and the healer's
// shield on its patients.
//
// TestSpecPartyPvPNoPartyFightInADuel is tagged partypvp and duels: it waited for the duels
// feature and registers here, the second of the two to land.
func init() {
	registerSpecs(
		TestSpecPartyPvPFightsWhoHitsAMember, TestSpecPartyPvPEnemyHealerFirst, TestSpecPartyPvPPullsOnTheAttackerOfAWeakMember,
		TestSpecPartyPvPAssistsTheLeader, TestSpecPartyPvPNoPartyFightInADuel, TestSpecPartyPvPHealerStandsBehindTheLeader,
		TestSpecPartyPvPSelfBuffAgainstArchers, TestSpecPartyPvPHealerShieldsItsPatients, TestSpecPartyPvPFightsOnlyWhomItMay,
		TestSpecPartyPvPForgetsTheEnemyAfterTheWindow,
	)
}
