package goal

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func TestRule(t *testing.T) {
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: 1}, t0)
	var emote botclient.Action
	emote.SetKind(botclient.ActEmote)
	tests := []struct {
		name string
		goal func(*botclient.World, time.Time) (botclient.Action, bool)
		want botclient.ActionKind
		ok   bool
	}{
		{"no goal", nil, botclient.ActHold, false},
		{"an action", func(*botclient.World, time.Time) (botclient.Action, bool) { return emote, true }, botclient.ActEmote, true},
		{"a goal that passes", func(*botclient.World, time.Time) (botclient.Action, bool) { return botclient.Action{}, false }, botclient.ActHold, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := botclient.Persona{Goal: tt.goal}
			a, ok := New(w, &p).Rule(t0)
			if ok != tt.ok || a.Kind() != tt.want {
				t.Errorf("Rule = %v %t, want %v %t", a.Kind(), ok, tt.want, tt.ok)
			}
		})
	}
}

// TestNilReceivers calls each exported method on a nil receiver: it answers as
// no goal.
func TestNilReceivers(t *testing.T) {
	var g *Goal
	if a, ok := g.Rule(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("a nil Goal matched: %v %t", a.Kind(), ok)
	}
}
