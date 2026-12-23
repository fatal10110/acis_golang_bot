package botclient_test

// The specs of the class change on the new brain (docs/new-brain.md section 2;
// the feature is internal/brain/feature_classchange.go): the ones whose
// "Features:" tags are all on it. The olympiad's nobleDue is a hook that stays
// off until olympiad lands, so the four specs that play Olympiad
// (TestSpecClassChangeNoble, ...NobleBeforeProfession, ...NobleDue and
// ...GMSetClass, which ends at the noble link) are tagged classchange and
// olympiad, and register with olympiad; TestSpecClassChangeTransfer is tagged
// training and registers with it (spec_brains_training_test.go).
func init() {
	registerSpecs(
		TestSpecClassChangeDue,
		TestSpecClassChangePersonaTable,
		TestSpecClassChangeSpawnWalk,
		TestSpecClassChangeNotRoy,
		TestSpecClassChangeNotAtSpawn,
		TestSpecClassChangeBackOff,
		TestSpecClassChangeBackOffEndsWithNewClass,
		TestSpecClassChangeWaitsForPages,
		TestSpecClassChangeHolds,
	)
}
