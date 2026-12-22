package botclient

// What the new brain's orders package takes from kept code that stays
// unexported here (docs/new-brain.md section 6): the grammar of the whispered
// commands, the standing order of the panel's link and the two frames the
// orders send. Wrappers and names, no logic of their own.

// WhisperKind is the kind of a whispered command (commandKind): what a Tell's
// command asks.
type WhisperKind = commandKind

// The whispered commands (parseCommand's grammar).
const (
	WhisperFollow   = cmdFollow
	WhisperAssist   = cmdAssist
	WhisperStay     = cmdStay
	WhisperGo       = cmdGo
	WhisperInviteMe = cmdInviteMe
	WhisperLeave    = cmdLeave
	WhisperLogout   = cmdLogout
	WhisperCraft    = cmdCraft
	WhisperJoin     = cmdJoin
	WhisperDuel     = cmdDuel
	WhisperAbandon  = cmdAbandon
)

// ChatClan is the Say2 channel of clan chat (chatClan): a craft order may be
// said in it.
const ChatClan = chatClan

// The words of the bot's whispered replies (command.go).
const (
	// InviteMeText answers an invite me the bot cannot take (inviteMeText).
	InviteMeText = inviteMeText
	// ReplyNoSpots, ReplyUnknownSpot and ReplySpotFull answer a go it cannot
	// carry out.
	ReplyNoSpots     = replyNoSpots
	ReplyUnknownSpot = replyUnknownSpot
	ReplySpotFull    = replySpotFull
)

// Kind returns the kind of a whispered command.
func (c command) Kind() WhisperKind { return c.kind }

// Spot returns the spot a "go" names, "" for any other command.
func (c command) Spot() string { return c.spot }

// ParseTell reads text, whispered by the player sender named name, as a
// command (parseCommand): ok is false for text that is no command.
func ParseTell(sender int32, name, text string) (t Tell, ok bool) {
	cmd, ok := parseCommand(text)
	if !ok {
		return Tell{}, false
	}
	return Tell{sender: sender, name: name, cmd: cmd}, true
}

// Cmd returns the command of a standing order.
func (s standing) Cmd() Command { return s.cmd }

// ID returns the object id of the player a standing follow or assist names, 0
// until it was seen.
func (s standing) ID() int32 { return s.id }

// Stand makes cmd, with the player id it names (0 for none or one not seen
// yet), the link's standing order.
func (b *botLink) Stand(cmd Command, id int32) { b.order = standing{cmd: cmd, id: id} }

// TellAction whispers text to the player named target (tellAction).
func TellAction(target, text string) Action { return tellAction(target, text) }

// MoveAction walks to to from from (moveAction); to == from stops a walk.
func MoveAction(to, from Point) Action { return moveAction(to, from) }

// AttachLink gives cfg a panel link, as a Bot does for its session's brain,
// and CommandMail is the mailbox entry Bot.Command sends for c: seams for the
// tests of a brain that has no Bot to ask. The answer is read on Mail.Answer.
func (b *BrainConfig) AttachLink() {
	b.link = &botLink{mail: make(chan Mail, mailboxSize)}
	b.link.board.Store(Status{})
}

// CommandMail is the mailbox entry for the panel command c; queued is set for
// one that came while no session ran.
func CommandMail(c Command, queued bool) Mail {
	return Mail{cmd: c, queued: queued, answer: make(chan error, 1)}
}
