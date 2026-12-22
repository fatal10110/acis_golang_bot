package botclient_test

// The specs of the prompts feature on the new brain (docs/new-brain.md section
// 2; the feature is internal/brain/feature_prompts.go). The specs that answer
// a duel challenge, a trade or a resurrection are tagged with the features
// that do (duels and pvp, trade, death) and are listed with those.
func init() {
	registerSpecs(TestSpecHunterDeclinesPrompts, TestSpecSessionLogoutRefused)
}
