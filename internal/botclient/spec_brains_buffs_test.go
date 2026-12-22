package botclient_test

// The specs of the buffs feature on the new brain (docs/new-brain.md section 2;
// the feature is internal/brain/feature_buffs.go): the hunter's rebuff, held for
// a fight, the song margin of its rebuff, and the buff potion it drinks.
func init() {
	registerSpecs(TestSpecHunterBuffsItself, TestSpecHunterBuffsWaitForTheFight, TestSpecHunterDrinksTheBuffPotion, TestSpecRebuffSongMargin, TestSpecHunterBuffPotionWaitsForItsSpot)
}
