package botclient_test

// The specs of the chat feature on the new brain (docs/new-brain.md section 2;
// the feature is internal/brain/feature_chat.go).
func init() {
	registerSpecs(TestSpecHunterChatReplies, TestSpecHunterChatAnswersASenderOnce)
}
