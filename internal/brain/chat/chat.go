// Package chat holds the whisper reply of the new brain (docs/new-brain.md
// section 1, layer 1; #1157), the port of botclient's chat.go from chatReply
// on: the canned reply to a whisper (ChatPolicy), scheduled when the whisper
// is heard and sent by rule "chat" once its time has come and the chat gate
// lets it go.
//
// The line's channel, its sender and the commands a whisper may be are
// filtered by whoever hears the line (the orders' heard, docs/brain-crossings.md
// c1: orders calls Heard); this package takes a whisper that is no command.
//
// Everything is owned by the brain's goroutine and nothing here starts a
// goroutine or sends: Rule returns the Say2 Tell and the kernel's one send
// (the frame pacer and the writer) sends it and tells Sent. Pacing: one Say2
// Tell per chat gap through the frame bucket, the replies within ChatPolicy's
// caps (ChatLog); whispers have no server gate (acis_golang
// network/chat.go chatTell). Every exported method is safe on a nil receiver
// and answers as a chat that is off.
package chat

import (
	"math/rand/v2"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
)

// Chat is one session's whisper reply. The policy and the log are the
// persona's and the bot's own; the reply waiting is the session's.
type Chat struct {
	policy  *botclient.ChatPolicy
	log     *botclient.ChatLog
	markers botnames.Markers
	rng     *rand.Rand

	// allow says whether the chat gate lets a whisper go at now; nil: it
	// does (the kernel's send checks the gate again at the write).
	allow func(now time.Time) bool
	// whisper and whisperSent are valuables' responder (docs/new-brain.md
	// section 5, "Every upward pair": chat to valuables): the earliest due
	// reply of its own, composed at now unless the canned one (due at the
	// given time, zero for none) is earlier, and the count of the reply it
	// wrote once sent. Nil with valuables off: the canned reply alone.
	whisper     func(now, canned time.Time) (botclient.Action, bool)
	whisperSent func(now time.Time) bool

	// The responder owns its own queue: whisper forgets its last offer at each
	// call (the present ruleChat cleared whispers.out first at every
	// decision), so a reply held at the write leaves no mark for whisperSent.

	// reply is the Say2 Tell waiting for its time, to is the sender's
	// object id. One waits at a time: a whisper heard meanwhile gets none.
	reply botclient.Action
	to    int32
	// alarm's At is when the reply is due; it brings a decision forward to At
	// until one runs there; past it the regular tick retries a reply the
	// chat gate held.
	alarm kit.Alarm
}

// New returns the whisper reply of a bot with policy p, whose replies the log
// counts, and which answers no name markers mark. rng draws the line and the
// delay; allow is the chat gate, nil for none.
func New(p *botclient.ChatPolicy, log *botclient.ChatLog, markers botnames.Markers, rng *rand.Rand, allow func(now time.Time) bool) *Chat {
	return &Chat{policy: p, log: log, markers: markers, rng: rng, allow: allow}
}

// SetResponder gives the chat valuables' whisper responder. whisper is the
// ruleWhisper of the present brain, whisperSent its count of a reply that
// went out: it reports whether the reply was the responder's. Nil, the
// default, is no responder.
func (c *Chat) SetResponder(whisper func(now, canned time.Time) (botclient.Action, bool), whisperSent func(now time.Time) bool) {
	if c == nil {
		return
	}
	c.whisper, c.whisperSent = whisper, whisperSent
}

// Heard schedules a reply at now to a whisper that is no command: none to a
// sender whose name carries the bot marker, none while another waits, none
// past the caps.
func (c *Chat) Heard(e botclient.CreatureSay, now time.Time) {
	if c == nil {
		return
	}
	p := c.policy
	if len(p.Replies) == 0 || p.Total <= 0 || e.Name == "" || c.reply.Kind() != botclient.ActHold ||
		c.markers.Marks(e.Name) || !c.log.Allows(e.ObjectID, now, p) {
		return
	}
	c.reply = Reply(e.Name, p.Replies[c.rng.IntN(len(p.Replies))])
	c.to = e.ObjectID
	c.alarm = kit.Alarm{At: now.Add(c.delay()), Armed: true}
}

// Reply is the Say2 Tell whispering text to the player named target. It passes
// the chat gate like every whisper.
func Reply(target, text string) botclient.Action {
	var a botclient.Action
	a.SetKind(botclient.ActChatReply)
	a.SetPayload(botwire.EncodeSay2Tell(target, text))
	return a
}

// delay is a uniform delay in the policy's DelayMin-DelayMax, drawn from the
// rng once whatever the bounds.
func (c *Chat) delay() time.Duration {
	lo, hi := c.policy.DelayMin, c.policy.DelayMax
	return lo + time.Duration(c.rng.Int64N(int64(max(hi-lo, 0))+1))
}

// Rule is rule "chat": it sends the waiting whisper reply once due and the
// chat gate lets it go, and passes until then: the canned one or the
// responder's, the earliest due first.
func (c *Chat) Rule(now time.Time) (botclient.Action, bool) {
	if c == nil {
		return botclient.Action{}, false
	}
	if c.allow != nil && !c.allow(now) {
		return botclient.Action{}, false
	}
	var canned time.Time
	if c.reply.Kind() != botclient.ActHold && !now.Before(c.alarm.At) {
		canned = c.alarm.At
	}
	if c.whisper != nil {
		if a, ok := c.whisper(now, canned); ok {
			return a, true
		}
	}
	if canned.IsZero() {
		return botclient.Action{}, false
	}
	return c.reply, true
}

// Sent counts the reply sent at now and frees its slot: the responder's in
// its round's caps, the canned one in the log.
func (c *Chat) Sent(now time.Time) {
	if c == nil {
		return
	}
	if c.whisperSent != nil && c.whisperSent(now) {
		return
	}
	c.log.Record(c.to, now, c.policy)
	c.reply, c.to, c.alarm = botclient.Action{}, 0, kit.Alarm{}
}

// Due is when the reply is due and whether its alarm still brings a decision
// forward: the kernel's wake source.
func (c *Chat) Due() (time.Time, bool) {
	if c == nil {
		return time.Time{}, false
	}
	return c.alarm.Due()
}

// Spend disarms the alarm once its time has come.
func (c *Chat) Spend(now time.Time) {
	if c == nil {
		return
	}
	c.alarm.Spend(now)
}
