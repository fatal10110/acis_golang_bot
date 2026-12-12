package botclient

import (
	"maps"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// TestBrainCountsRulesByPreset runs one decision of two brains of different
// presets: each counts its rule under its own preset.
func TestBrainCountsRulesByPreset(t *testing.T) {
	presets := []string{"farmer", "town"}
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{Rules: RuleNames(), Presets: presets})
	goal := func(*World, time.Time) (Action, bool) { return emoteAction(7), true }
	for _, preset := range presets {
		clock := newFakeClock(t0)
		out := make(chanSender, 16)
		b := NewBrain(newTestWorld(t), NewEvents(64), out, clock, BrainConfig{
			Persona: Persona{Goal: goal}, Metrics: reg.NewBot(), Rand: rand.New(rand.NewPCG(5, 6)), preset: preset,
		})
		done, errc := make(chan struct{}), make(chan error, 1)
		go func() { errc <- b.Run(done, nil) }()
		<-clock.armed
		clock.Advance(defaultTick + defaultTickJitter)
		<-out // the decision is counted before its send
		close(done)
		if err := <-errc; err != nil {
			t.Fatalf("Run = %v, want nil", err)
		}
	}
	want := map[string]uint64{"farmer/goal": 1, "town/goal": 1}
	if s := reg.Collect(t0); !maps.Equal(s.RulesByPreset, want) {
		t.Errorf("RulesByPreset = %v, want %v", s.RulesByPreset, want)
	}
}
