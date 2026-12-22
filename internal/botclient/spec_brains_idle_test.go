package botclient_test

// The specs of the idle feature on the new brain (docs/new-brain.md section 2;
// the feature is internal/brain/feature_idle.go). TestSpecTownHopIdleDrift and
// TestSpecRestHoldsAgainstIdle carry the tags of other features and register
// with them.
func init() {
	registerSpecs(TestSpecHunterIdleStandsUp, TestSpecHunterIdle)
}
