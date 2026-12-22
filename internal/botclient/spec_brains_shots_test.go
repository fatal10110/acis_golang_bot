package botclient_test

// The specs of the shots feature on the new brain (docs/new-brain.md section 2;
// the feature is internal/brain/feature_shots.go): the auto use of the shots the
// wielded weapon charges, turned on once, asked again when unanswered, and turned
// off when the weapon leaves the hand.
func init() {
	registerSpecs(TestSpecHunterShotsTurnOn, TestSpecHunterShotsAsksAgain, TestSpecHunterShotsTurnOff)
}
