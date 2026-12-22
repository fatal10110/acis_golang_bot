package chat

import (
	"bytes"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

const sender int32 = 0x20000001

func policy() botclient.ChatPolicy {
	return botclient.ChatPolicy{
		Replies:   []string{"hey"},
		DelayMin:  3 * time.Second,
		DelayMax:  12 * time.Second,
		PerSender: 10 * time.Minute,
		Total:     2,
		Window:    time.Hour,
	}
}

func rng() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

func whisper(name string, id int32) botclient.CreatureSay {
	return botclient.CreatureSay{ObjectID: id, Type: botwire.ChatTell, Name: name, Text: "hi"}
}

func newChat(p *botclient.ChatPolicy, log *botclient.ChatLog) *Chat {
	return New(p, log, botnames.Markers{botnames.DefaultMarker}, rng(), nil)
}

func TestHeardSchedulesTheReply(t *testing.T) {
	p := policy()
	c := newChat(&p, botclient.NewChatLog())
	c.Heard(whisper("Alden", sender), t0)
	at, armed := c.Due()
	if !armed || at.Before(t0.Add(p.DelayMin)) || at.After(t0.Add(p.DelayMax)) {
		t.Fatalf("due %v armed %t, want within %v-%v of the whisper", at, armed, p.DelayMin, p.DelayMax)
	}
	if a, ok := c.Rule(at.Add(-time.Nanosecond)); ok || a.Kind() != botclient.ActHold {
		t.Errorf("the rule matched before the reply was due: %v %t", a.Kind(), ok)
	}
	a, ok := c.Rule(at)
	if !ok || a.Kind() != botclient.ActChatReply || !bytes.Equal(a.Payload(), botwire.EncodeSay2Tell("Alden", "hey")) {
		t.Fatalf("the rule at the due time = %v %q %t, want the whisper to Alden", a.Kind(), a.Payload(), ok)
	}
	c.Spend(at)
	if _, armed := c.Due(); armed {
		t.Error("the alarm is armed after it was spent")
	}
	// The gate holding the reply: the rule still has it next time.
	if _, ok := c.Rule(at.Add(time.Second)); !ok {
		t.Error("the reply was lost after its alarm was spent")
	}
}

func TestHeardRefusals(t *testing.T) {
	tests := []struct {
		name string
		mod  func(p *botclient.ChatPolicy)
		say  botclient.CreatureSay
	}{
		{"no lines", func(p *botclient.ChatPolicy) { p.Replies = nil }, whisper("Alden", sender)},
		{"no total", func(p *botclient.ChatPolicy) { p.Total = 0 }, whisper("Alden", sender)},
		{"no name", func(*botclient.ChatPolicy) {}, whisper("", sender)},
		{"a bot's name", func(*botclient.ChatPolicy) {}, whisper("AldenBot", sender)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := policy()
			tt.mod(&p)
			c := newChat(&p, botclient.NewChatLog())
			c.Heard(tt.say, t0)
			if _, armed := c.Due(); armed {
				t.Error("a reply was scheduled")
			}
			if _, ok := c.Rule(t0.Add(time.Hour)); ok {
				t.Error("the rule matched with no reply scheduled")
			}
		})
	}
}

func TestOneWaitsAtATime(t *testing.T) {
	p := policy()
	c := newChat(&p, botclient.NewChatLog())
	c.Heard(whisper("Alden", sender), t0)
	first, _ := c.Due()
	c.Heard(whisper("Brenna", sender+1), t0.Add(time.Second))
	if at, _ := c.Due(); !at.Equal(first) {
		t.Errorf("a second whisper moved the alarm from %v to %v", first, at)
	}
	a, _ := c.Rule(first)
	if !bytes.Equal(a.Payload(), botwire.EncodeSay2Tell("Alden", "hey")) {
		t.Errorf("the waiting reply is not Alden's: %q", a.Payload())
	}
}

func TestSentCountsTheReplyAndFreesTheSlot(t *testing.T) {
	p := policy()
	log := botclient.NewChatLog()
	c := newChat(&p, log)
	c.Heard(whisper("Alden", sender), t0)
	at, _ := c.Due()
	c.Spend(at)
	c.Sent(at)
	if _, ok := c.Rule(at.Add(time.Hour)); ok {
		t.Error("the reply stayed after it was sent")
	}
	// The sender is answered once per PerSender, another sender is not held
	// by it, and the total caps the rest.
	c.Heard(whisper("Alden", sender), at.Add(time.Minute))
	if _, armed := c.Due(); armed {
		t.Error("the same sender was answered again within PerSender")
	}
	c.Heard(whisper("Brenna", sender+1), at.Add(time.Minute))
	b, armed := c.Due()
	if !armed {
		t.Fatal("another sender was not answered")
	}
	c.Spend(b)
	c.Sent(b)
	c.Heard(whisper("Corin", sender+2), b.Add(time.Minute))
	if _, armed := c.Due(); armed {
		t.Error("a reply past Total was scheduled")
	}
}

func TestTheChatGateHoldsTheReply(t *testing.T) {
	p := policy()
	open := false
	c := New(&p, botclient.NewChatLog(), botnames.Markers{botnames.DefaultMarker}, rng(), func(time.Time) bool { return open })
	c.Heard(whisper("Alden", sender), t0)
	at, _ := c.Due()
	if _, ok := c.Rule(at); ok {
		t.Fatal("the rule matched with the gate shut")
	}
	open = true
	if _, ok := c.Rule(at); !ok {
		t.Error("the rule did not match with the gate open")
	}
}

func TestResponder(t *testing.T) {
	p := policy()
	own := Reply("Alden", "price?")
	var gotCanned time.Time
	offered, sentCalls := true, 0
	responded := true
	c := newChat(&p, botclient.NewChatLog())
	c.SetResponder(func(_, canned time.Time) (botclient.Action, bool) {
		gotCanned = canned
		return own, offered
	}, func(time.Time) bool { sentCalls++; return responded })

	// No canned reply waits: the responder's goes, the canned time is zero.
	if a, ok := c.Rule(t0); !ok || !bytes.Equal(a.Payload(), own.Payload()) || !gotCanned.IsZero() {
		t.Fatalf("the responder's reply = %q %t canned %v", a.Payload(), ok, gotCanned)
	}
	// A canned one waiting and due is offered to the responder as its time.
	c.Heard(whisper("Alden", sender), t0)
	at, _ := c.Due()
	if a, ok := c.Rule(at); !ok || !bytes.Equal(a.Payload(), own.Payload()) || !gotCanned.Equal(at) {
		t.Errorf("with a canned reply due the responder's = %q %t canned %v, want it asked with %v", a.Payload(), ok, gotCanned, at)
	}
	// The responder with nothing to say leaves the canned one.
	offered = false
	if a, ok := c.Rule(at); !ok || bytes.Equal(a.Payload(), own.Payload()) {
		t.Errorf("the canned reply did not go when the responder had none: %q %t", a.Payload(), ok)
	}
	// The responder's reply sent does not spend the canned one.
	c.Sent(at)
	if sentCalls != 1 {
		t.Errorf("the responder was told %d times of a sent reply, want 1", sentCalls)
	}
	if _, ok := c.Rule(at); !ok {
		t.Error("the canned reply was freed by the responder's sent")
	}
	// Its own sent frees it.
	responded = false
	c.Sent(at)
	if _, ok := c.Rule(at); ok {
		t.Error("the canned reply stayed after it was sent")
	}
}

func TestDelayDrawsOnceWhateverTheBounds(t *testing.T) {
	for _, tt := range []struct{ min, max time.Duration }{{3 * time.Second, 12 * time.Second}, {5 * time.Second, 5 * time.Second}, {5 * time.Second, time.Second}} {
		p := policy()
		p.DelayMin, p.DelayMax = tt.min, tt.max
		a, b := newChat(&p, botclient.NewChatLog()), newChat(&p, botclient.NewChatLog())
		a.Heard(whisper("Alden", sender), t0)
		b.Heard(whisper("Alden", sender), t0)
		x, _ := a.Due()
		if d := x.Sub(t0); d < tt.min || d > max(tt.max, tt.min) {
			t.Errorf("delay %v outside %v-%v", d, tt.min, tt.max)
		}
		// The next draw is the same after the same history whatever the bounds.
		if a.rng.Uint64() != b.rng.Uint64() {
			t.Errorf("two chats with bounds %v-%v drew differently", tt.min, tt.max)
		}
	}
}

// TestNilReceivers calls each exported method on a nil receiver: it answers as
// a chat that is off.
func TestNilReceivers(t *testing.T) {
	var c *Chat
	c.SetResponder(nil, nil)
	c.Heard(whisper("Alden", sender), t0)
	if a, ok := c.Rule(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("a nil Chat matched: %v %t", a.Kind(), ok)
	}
	c.Sent(t0)
	if at, ok := c.Due(); ok || !at.IsZero() {
		t.Errorf("a nil Chat is due: %v %t", at, ok)
	}
	c.Spend(t0)
}
