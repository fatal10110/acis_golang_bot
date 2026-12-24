package botclient_test

// The specs of the class change on the new brain (docs/new-brain.md section 2;
// the feature is internal/brain/feature_classchange.go): the ones whose
// "Features:" tags are all on it. The four specs that play Olympiad
// (TestSpecClassChangeNoble, ...NobleBeforeProfession, ...NobleDue and
// ...GMSetClass, which ends at the noble link) are tagged classchange and
// olympiad: the hook that asks for noblesse is the olympiad's, so they register
// with it (spec_brains_olympiad_test.go). TestSpecClassChangeTransfer is tagged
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
