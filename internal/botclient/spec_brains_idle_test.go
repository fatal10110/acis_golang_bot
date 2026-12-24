package botclient_test

// The specs of the idle feature on the new brain (docs/new-brain.md section 2;
// the feature is internal/brain/feature_idle.go). TestSpecTownHopIdleDrift
// registers with the town hops (spec_brains_townhops_test.go);
// TestSpecRestHoldsAgainstIdle carries the tags of another feature and registers
// with it.
func init() {
	registerSpecs(TestSpecHunterIdleStandsUp, TestSpecHunterIdle, TestSpecIdleDriftAtSpot)
}
