package botclient_test

// The specs of the corpse feature on the new brain (docs/new-brain.md section 2;
// the feature is internal/brain/feature_corpse.go): the hunter's drain of its
// kill's corpse, and the two order specs that carry the corpse with combat or
// spoil (the corpse reads the refusal before castOutcome and the mark before
// spoil forgets it).
func init() {
	registerSpecs(TestSpecHunterCorpseDrains, TestSpecOrderCorpseBeforeCastRefused, TestSpecOrderCorpseBeforeSpoilOnDie)
}
