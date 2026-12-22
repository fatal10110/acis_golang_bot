package botclient_test

// The specs of the death penalty feature on the new brain (docs/new-brain.md
// section 2; the feature is internal/brain/feature_deathpenalty.go): the hunter
// reads a Scroll: Recovery of its band while it has a penalty level, keeps it
// out of the cases it must not, and the two specs of the penalty's records,
// which carry the death feature's handlers (the penalty's log after the world
// applies the level, the death's record).
func init() {
	registerSpecs(
		TestSpecHunterReadsRecoveryScroll, TestSpecHunterKeepsTheScroll,
		TestSpecOrderPenaltyLogAfterApply, TestSpecDeathRecord,
	)
}
