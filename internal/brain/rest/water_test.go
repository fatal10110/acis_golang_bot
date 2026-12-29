package rest

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestSpecRestNotInWater is #1678's drowning support: in water the rest rule
// matches nothing however low the HP, stands a seated bot up, and drops the
// rest it held, so the rows below swim the bot out; ashore it rests as before.
func TestSpecRestNotInWater(t *testing.T) {
	wet := false
	r := newRig(t, nil)
	r.hooks.InWater = func(time.Time) bool { return wet }
	// Ashore with HP under SitHP: the bot sits down and the rest holds.
	r.w.Self.HP = 30
	if a, ok := r.decide(t0); !ok || a.Kind() != botclient.ActSitStand {
		t.Fatalf("ashore: %v %v, want the sit", a.Kind(), ok)
	}
	r.w.Self.Sitting = true
	// Seated in water: stand up.
	wet = true
	now := t0.Add(5 * time.Second)
	if a, ok := r.decide(now); !ok || a.Kind() != botclient.ActSitStand {
		t.Fatalf("seated in water: %v %v, want the stand", a.Kind(), ok)
	}
	// Standing in water with HP under SitHP, and under StandHP: nothing.
	r.w.Self.Sitting = false
	for _, hp := range []int32{30, 60} {
		r.w.Self.HP = hp
		now = now.Add(5 * time.Second)
		if a, ok := r.decide(now); ok {
			t.Fatalf("in water at %d HP: %v, want no match", hp, a.Kind())
		}
	}
	// Ashore again above SitHP: the rest dropped in the water holds no more.
	wet = false
	if a, ok := r.decide(now.Add(5 * time.Second)); ok {
		t.Fatalf("ashore at 60 HP: %v, want no match", a.Kind())
	}
}
