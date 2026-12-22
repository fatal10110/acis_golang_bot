package botclient_test

// The specs of the death feature on the new brain (docs/new-brain.md section 2;
// the feature is internal/brain/feature_death.go): the dead hunter's restart in
// the village and its answer to a resurrection, the death's record and the
// orders around it (the record before the spot is given up and before the
// world clears the attackers, the entered-dead mark before the record, the
// trail after the HP it samples), and the session's restart and entry as a
// dead character, and the stay record's death to a monster (the Die clears the
// attackers its killer is read from, and the entered-dead mark skips a death
// of an earlier session). TestSpecOrderKarmaBeforeApply (tagged death, combat, pvp, guard) is
// registered with the pvp specs: it counts a death to a player, which pvp's karma
// part writes.
func init() {
	registerSpecs(
		TestSpecHunterDeathRestartsInTheVillage, TestSpecHunterDeathAsksAgain, TestSpecHunterDeathAcceptsResurrection,
		TestSpecOrderDeathLogBeforeSpotLeave, TestSpecOrderEnteredDeadBeforeDeathRecord,
		TestSpecOrderDeathLogBeforeApply, TestSpecOrderTrailAfterApply,
		TestSpecResurrectionReceivedIsLogged, TestSpecSessionDeathRestarts, TestSpecSessionDeathWithNoVillage,
		TestSpecSessionEnterDead, TestSpecSpotTableMonsterDeath,
	)
}
