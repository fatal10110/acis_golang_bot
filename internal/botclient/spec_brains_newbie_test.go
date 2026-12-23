package botclient_test

// The specs of the Newbie Guide on the new brain (docs/new-brain.md section 2;
// the feature is internal/brain/feature_newbie.go): the eight specs tagged
// newbie, played through rule "newbie" with the party off, so that the guide is
// picked by the package's own loop, which takes no leash of a party.
func init() {
	registerSpecs(
		TestSpecNewbieBuffs,
		TestSpecNewbieIgnoresOtherPages,
		TestSpecNewbieWindow,
		TestSpecNewbieSpawnWalk,
		TestSpecNewbieWalksToGuide,
		TestSpecNewbieShunsGuide,
		TestSpecNewbieNotAtSpawn,
		TestSpecNewbieHolds,
	)
}
