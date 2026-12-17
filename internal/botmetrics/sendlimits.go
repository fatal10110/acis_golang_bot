package botmetrics

// SendLimit is one limit the session's send guard holds a bot's frames to
// (botclient's sendGuard): the frame bucket and the reuse gates. The guard
// only counts for now, so every count is a frame that went out anyway.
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

// zeroSendBreaches is Snapshot.SendLimitBreaches before any count.
func zeroSendBreaches() map[string]uint64 {
	m := make(map[string]uint64, SendLimits)
	for _, n := range sendLimitNames {
		m[n] = 0
	}
	return m
}
