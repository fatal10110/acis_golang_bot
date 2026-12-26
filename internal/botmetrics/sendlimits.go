package botmetrics

// SendLimit is one limit the session's send guard holds a bot's frames to
// (botclient's sendGuard): the frame bucket and the reuse gates. A breach is
// a frame past the count line, which went out anyway; a stop is a frame past
// the wider stop line, which the guard dropped and which ended the bot.
type SendLimit uint8

const (
	// SendFrames is the frame bucket: more frames than the guard's bucket
	// holds.
	SendFrames SendLimit = iota
	SendEmote
	SendChat
	SendBypass
	SendDrop
	SendCraft
	SendMultiSell
	// SendLimits is how many limits there are.
	SendLimits
)

// sendLimitNames are the Snapshot.SendLimitBreaches keys, by SendLimit.
var sendLimitNames = [SendLimits]string{
	SendFrames: "frames", SendEmote: "emote", SendChat: "chat", SendBypass: "bypass",
	SendDrop: "drop", SendCraft: "craft", SendMultiSell: "multisell",
}

// SendLimitName is l's key in Snapshot.SendLimitBreaches.
func SendLimitName(l SendLimit) string { return sendLimitNames[l] }

// SendLimitBreach records a frame the bot wrote past limit l.
func (b *Bot) SendLimitBreach(l SendLimit) {
	if b != nil && l < SendLimits {
		b.sendBreaches[l].Add(1)
	}
}

// SendLimitStop records that the guard stopped this bot at limit l. A guard
// stops a bot once, so one bot adds at most one.
func (b *Bot) SendLimitStop(l SendLimit) {
	if b != nil && l < SendLimits {
		b.sendStops[l].Add(1)
	}
}

// zeroSendBreaches is Snapshot.SendLimitBreaches, and SendLimitStops, before
// any count.
func zeroSendBreaches() map[string]uint64 {
	m := make(map[string]uint64, SendLimits)
	for _, n := range sendLimitNames {
		m[n] = 0
	}
	return m
}
