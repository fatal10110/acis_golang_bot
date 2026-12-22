package botclient_test

// The specs of the spoil feature on the new brain (docs/new-brain.md section 2;
// the feature is internal/brain/feature_spoil.go). The three after the first
// carry combat too and wait for spoil: each casts Spoil or Sweeper. The combat
// feature's file leaves them to the feature written last (spec_brains_combat_test.go).
func init() {
	registerSpecs(TestSpecHunterSpoilSweeps, TestSpecOrderSpoilBeforeCastRefused, TestSpecOrderStandCasterBeforeCastEnd, TestSpecOrderSendBeforeRecord)
}
