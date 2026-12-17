package view

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// draws is the sequence of n raw draws of the seeded source the tests give
// a function, to compare against what it drew.
func draws(seed uint64, n int, bound int64) []int64 {
	r := rand.New(rand.NewPCG(seed, seed))
	out := make([]int64, n)
	for i := range out {
		out[i] = r.Int64N(bound)
	}
	return out
}

func TestBetween(t *testing.T) {
	tests := []struct {
		name   string
		lo, hi time.Duration
		bound  int64 // the Int64N bound of the one draw
	}{
		{"a span", time.Second, 3 * time.Second, int64(2*time.Second) + 1},
		{"hi below lo is lo", 5 * time.Second, time.Second, 1},
		{"hi equal lo is lo", time.Second, time.Second, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(7, 7))
			got := Between(rng, tt.lo, tt.hi)
			want := tt.lo + time.Duration(draws(7, 1, tt.bound)[0])
			if got != want || got < tt.lo || got > max(tt.hi, tt.lo) {
				t.Errorf("Between = %v, want %v within %v-%v", got, want, tt.lo, tt.hi)
			}
			// One draw whatever the bounds: the next one is the second of the sequence.
			ref := rand.New(rand.NewPCG(7, 7))
			ref.Int64N(tt.bound)
			if next, want := rng.Int64N(1000), ref.Int64N(1000); next != want {
				t.Errorf("the draw after Between = %d, want %d: Between drew a different number of times", next, want)
			}
		})
	}
}

func TestReactAndChatDelay(t *testing.T) {
	cfg := &botclient.BrainConfig{ReactMin: time.Second, ReactMax: 2 * time.Second}
	p := botclient.DefaultPersona()
	p.Chat.DelayMin, p.Chat.DelayMax = 3*time.Second, 4*time.Second
	for range 20 {
		rng := rand.New(rand.NewPCG(1, 2))
		if d := ReactDelay(rng, cfg); d < cfg.ReactMin || d > cfg.ReactMax {
			t.Errorf("ReactDelay = %v, outside %v-%v", d, cfg.ReactMin, cfg.ReactMax)
		}
		if d := ChatDelay(rng, &p); d < p.Chat.DelayMin || d > p.Chat.DelayMax {
			t.Errorf("ChatDelay = %v, outside %v-%v", d, p.Chat.DelayMin, p.Chat.DelayMax)
		}
	}
}

func TestSpell(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 3))
	if got := Spell(rng, 5*time.Second, 5*time.Second); got != 5*time.Second {
		t.Errorf("Spell with hi == lo = %v, want lo", got)
	}
	if got := Spell(rng, 5*time.Second, time.Second); got != 5*time.Second {
		t.Errorf("Spell with hi < lo = %v, want lo", got)
	}
	// Neither of the above drew: the next draw is the sequence's first.
	if got, want := rng.Int64N(1000), draws(3, 1, 1000)[0]; got != want {
		t.Errorf("Spell drew with nothing to choose: next draw %d, want %d", got, want)
	}
	for range 20 {
		if got := Spell(rng, time.Second, 3*time.Second); got < time.Second || got >= 3*time.Second {
			t.Errorf("Spell = %v, want in [1s, 3s)", got)
		}
	}
}
