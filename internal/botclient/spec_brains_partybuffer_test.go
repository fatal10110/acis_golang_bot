package botclient_test

// The specs of the party buffer on the new brain (docs/new-brain.md section 2;
// the feature is internal/brain/feature_partybuffer.go): the rest a buffer takes
// for its next rebuff. The errands it holds back while it stays with its party
// (TestSpecOrderBufferStaysBeforeRules) need the party's slot, so they wait for
// the party feature.
func init() {
	registerSpecs(
		TestSpecRestRebuffLevel, TestSpecRestRebuffMembers, TestSpecRestRebuffPartyBuff, TestSpecRestRebuffSongs,
		TestSpecRestRebuffKeepsRows, TestSpecRestRebuffKeepsCombatRebuff, TestSpecRestRebuffKeepsHeal,
	)
}
