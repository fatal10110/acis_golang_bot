package botclient

// WhisperIsCommand reports whether a whisper's text is a command the bot's
// orders take (the grammar of parseCommand), the check chat's whisper reply
// makes before it answers one: a join is no command for a bot with no party
// slot (slotted), nor a duel for a persona that takes none (takesDuels), and
// both are chat then. A command is never answered by chat.
func WhisperIsCommand(text string, slotted, takesDuels bool) bool {
	cmd, ok := parseCommand(text)
	if !ok {
		return false
	}
	return !(cmd.kind == cmdJoin && !slotted || cmd.kind == cmdDuel && !takesDuels)
}
