package botclient

// The shared seam of names: the numbers and ids specs bound a time by or
// read a frame with. A feature's own names go in its seam file.

// The bot's operational send limits (pacing.go).
const (
	FrameRate      = frameRate
	FrameBurst     = frameBurst
	EmoteGap       = emoteGap
	ChatGap        = chatGap
	BypassGap      = bypassGap
	DropGap        = dropGap
	CraftGap       = craftGap
	MultiSellGap   = multiSellGap
	KeepaliveAfter = keepaliveAfter
)

// ClassHumanMystic is the class the trainer's prefix plays.
const ClassHumanMystic = classHumanMystic
