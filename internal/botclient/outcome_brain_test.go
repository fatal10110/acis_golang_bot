package botclient

import (
	"encoding/json"
	"math/rand/v2"
	"strings"
	"testing"
)

// TestOutcomeQueueFor: a view stamps its brain on what is put through it, on the one channel and
// drop count of the queue; the queue itself stamps none; and a nil queue has no view, so that a
// bot with no -outcome-log still records nothing.
func TestOutcomeQueueFor(t *testing.T) {
	if got := (*OutcomeQueue)(nil).For("new"); got != nil {
		t.Fatalf("view of a nil queue = %v, want nil", got)
	}
	q := NewOutcomeQueue()
	q.Put(Outcome{Spot: "plain"})
	q.For(brainNamePresent).Put(Outcome{Spot: "a"})
	q.For(brainNameNew).Put(Outcome{Spot: "b", Brain: "stale"})
	var got []string
	for _, o := range drainOutcomes(q) {
		got = append(got, o.Spot+"="+o.Brain)
	}
	if want := "plain=,a=present,b=new"; strings.Join(got, ",") != want {
		t.Errorf("records = %v, want %s", got, want)
	}
	// A full queue drops through any view and counts on the queue's one counter.
	for range OutcomeQueueLen + 1 {
		q.For(brainNameNew).Put(Outcome{})
	}
	if q.Dropped() != 1 || q.For("x").Dropped() != 1 {
		t.Errorf("dropped = %d, want 1 on the queue and every view", q.Dropped())
	}
}

// TestSessionBrainStampsOutcomes: the queue a session's brain gets is the bot's own, stamped with the
// brain of the constructor the bot has (never a brain's own say), whichever brain puts the record.
func TestSessionBrainStampsOutcomes(t *testing.T) {
	for _, tt := range []struct {
		name    string
		session SessionBrainFunc
		want    string
	}{
		{"present", nil, brainNamePresent},
		{"new", stubSession, brainNameNew},
	} {
		t.Run(tt.name, func(t *testing.T) {
			q := NewOutcomeQueue()
			b := &Bot{brain: BrainConfig{Outcomes: q}, newSession: tt.session, rng: rand.New(rand.NewPCG(1, 2))}
			b.sessionBrain(BurstSkips{}).Outcomes.Put(Outcome{Spot: "s"})
			got := drainOutcomes(q)
			if len(got) != 1 || got[0].Brain != tt.want {
				t.Errorf("records = %+v, want one of brain %q", got, tt.want)
			}
		})
	}
	// No queue, no view: the brain's recording() stays off.
	b := &Bot{newSession: stubSession, rng: rand.New(rand.NewPCG(1, 2))}
	if got := b.sessionBrain(BurstSkips{}).Outcomes; got != nil {
		t.Errorf("session queue = %v with none configured, want nil", got)
	}
}

// TestOutcomeBrainJSON: the record names its brain when it has one, and a log line written before the
// field existed still decodes.
func TestOutcomeBrainJSON(t *testing.T) {
	b, err := json.Marshal(Outcome{Spot: "s", Brain: "new"})
	if err != nil || !strings.Contains(string(b), `"brain":"new"`) {
		t.Errorf("marshal = %s, %v; want brain new", b, err)
	}
	b, err = json.Marshal(Outcome{Spot: "s"})
	if err != nil || strings.Contains(string(b), "brain") {
		t.Errorf("marshal = %s, %v; want no brain key", b, err)
	}
	var o Outcome
	if err := json.Unmarshal([]byte(`{"start":"2026-12-01T10:00:00Z","spot":"old","x":1,"y":2,"class":10,"level":20,"role":"farmer","party":1}`), &o); err != nil || o.Spot != "old" || o.Brain != "" {
		t.Errorf("old line = %+v, %v; want spot old and no brain", o, err)
	}
}
