package brain

import (
	"bytes"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// chatRig is a brain with the chat feature and the orders, whose heard hands the
// chat its whispers, a persona with one reply line, and the arms the spec
// driver steps.
func chatRig(t *testing.T) *arms {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Rand = rand.New(rand.NewPCG(1, 2))
	cfg.Persona.Features = 1<<botclient.FeatureChat | 1<<botclient.FeaturePanelOrders
	cfg.Persona.Chat = botclient.ChatPolicy{
		Replies: []string{"hey"}, DelayMin: 3 * time.Second, DelayMax: 5 * time.Second,
		PerSender: 10 * time.Minute, Total: 5, Window: time.Hour,
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	var table []featureEntry
	for _, e := range features() {
		if e.place == "chat" || e.place == "orders" {
			table = append(table, e)
		}
	}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, table)
	r.b.Start(t0)
	return &arms{r: r, now: t0}
}

// replies plays the brain for the given time after the line was heard, and
// counts the whispers it sent to name.
func (a *arms) replies(t *testing.T, name string, play time.Duration) int {
	t.Helper()
	end := a.now.Add(play)
	for a.r.b.Due().Before(end) {
		if _, stop, err := a.wake(t); stop || err != nil {
			t.Fatalf("the brain ended: %v", err)
		}
	}
	a.r.out.mu.Lock()
	defer a.r.out.mu.Unlock()
	n := 0
	for _, f := range a.r.out.frames {
		if bytes.Equal(f, botwire.EncodeSay2Tell(name, "hey")) {
			n++
		}
	}
	return n
}

// TestChatHeardFiltersTheLine holds the orders' heard to the filters of the
// present Brain.heard: only another player's whisper that is no command gets the
// chat's reply. (It held the chat's own shim of them until the orders landed.)
func TestChatHeardFiltersTheLine(t *testing.T) {
	const other = int32(0x20000001)
	tests := []struct {
		name string
		say  botclient.CreatureSay
		want int
	}{
		{"a player's whisper", botclient.CreatureSay{ObjectID: other, Type: botwire.ChatTell, Name: "Alden", Text: "hi"}, 1},
		{"a command", botclient.CreatureSay{ObjectID: other, Type: botwire.ChatTell, Name: "Alden", Text: "follow"}, 0},
		{"a join with no slot is chat", botclient.CreatureSay{ObjectID: other, Type: botwire.ChatTell, Name: "Alden", Text: "join"}, 1},
		{"a duel for a bot that takes none is chat", botclient.CreatureSay{ObjectID: other, Type: botwire.ChatTell, Name: "Alden", Text: "duel"}, 1},
		{"the all channel", botclient.CreatureSay{ObjectID: other, Type: 0, Name: "Alden", Text: "hi"}, 0},
		{"the bot's own line", botclient.CreatureSay{ObjectID: self, Type: botwire.ChatTell, Name: "Bot", Text: "hi"}, 0},
		{"no sender", botclient.CreatureSay{Type: botwire.ChatTell, Name: "Alden", Text: "hi"}, 0},
		{"the echo of the bot's whisper", botclient.CreatureSay{ObjectID: other, Type: botwire.ChatTell, Name: "->Alden", Text: "hi"}, 0},
		{"another bot", botclient.CreatureSay{ObjectID: other, Type: botwire.ChatTell, Name: "AldenBot", Text: "hi"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := chatRig(t)
			if end, err := a.r.b.QueueArm([]botclient.Event{tt.say}, a.now); end || err != nil {
				t.Fatalf("the brain ended: %v", err)
			}
			if got := a.replies(t, tt.say.Name, 30*time.Second); got != tt.want {
				t.Errorf("%d replies, want %d", got, tt.want)
			}
		})
	}
}
