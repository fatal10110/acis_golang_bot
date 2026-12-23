package shop

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// TestTeleportedSearchGap checks a loading-screen teleport ends the wait of a
// search that found no merchant, and only that one: the wait of a visit that
// ended or gave up stays, and the rounds are kept (#1451).
func TestTeleportedSearchGap(t *testing.T) {
	later := t0.Add(time.Minute)
	tests := []struct {
		name     string
		setup    func(r *rig)
		wantNext time.Time
	}{
		{
			name: "a search with no merchant in reach",
			setup: func(r *rig) {
				r.p.Shop.Reach = 500
				if r.s.start(t0) {
					t.Fatal("a visit started with no merchant in reach")
				}
			},
			wantNext: later,
		},
		{
			name: "a visit that gave up",
			setup: func(r *rig) {
				if !r.s.start(t0) {
					t.Fatal("no visit to give up")
				}
				r.s.end(t0, true)
			},
			wantNext: t0.Add(retryGap),
		},
		{
			name: "a visit that ended",
			setup: func(r *rig) {
				if !r.s.start(t0) {
					t.Fatal("no visit to end")
				}
				r.s.end(t0, false)
			},
			wantNext: t0.Add(retryGap),
		},
		{
			name: "a search, then the town preparation's reset",
			setup: func(r *rig) {
				r.p.Shop.Reach = 500
				r.s.start(t0)
				r.s.DueNow()
			},
			wantNext: time.Time{},
		},
		{
			name: "a search, then a teleport, then a search again",
			setup: func(r *rig) {
				r.p.Shop.Reach = 500
				r.s.start(t0)
				r.s.Teleported(t0.Add(time.Second))
				r.s.start(t0.Add(time.Second))
			},
			wantNext: later,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.bag(adena(100000))
			r.visiting()
			tt.setup(r)
			rounds := r.s.rounds
			r.s.Teleported(later)
			if r.s.Active() || !r.s.nextAt.Equal(tt.wantNext) || r.s.rounds != rounds {
				t.Errorf("next %v rounds %d (was %d), want next %v and the rounds kept", r.s.nextAt, r.s.rounds, rounds, tt.wantNext)
			}
		})
	}
}

// TestTeleportedKeepsShun checks the teleport that ends a search's wait leaves
// the shun of a merchant as it was: the next search finds no one either.
func TestTeleportedKeepsShun(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(100000))
	r.visiting()
	r.s.shun(merchant, t0.Add(errand.ShunFor))
	if r.s.start(t0) {
		t.Fatal("a visit started to a shunned merchant")
	}
	r.s.Teleported(t0.Add(time.Second))
	if !r.s.nextAt.Equal(t0.Add(time.Second)) {
		t.Errorf("nextAt %v, want due at the landing", r.s.nextAt)
	}
	if r.s.start(t0.Add(time.Second)) {
		t.Error("a visit started to a merchant that is still left alone")
	}
}

// TestLandedKeepsSearchGapOnATrip checks the landing of a supply trip that goes
// on keeps the wait of a search that found no merchant, and the landing with no
// trip under way ends it (#1451). Teleported (the errand's drop) ends it either
// way.
func TestLandedKeepsSearchGapOnATrip(t *testing.T) {
	later := t0.Add(time.Minute)
	tests := []struct {
		name     string
		hook     func() bool
		land     func(s *Shop, now time.Time)
		wantNext time.Time
	}{
		{name: "no hook", land: (*Shop).Landed, wantNext: later},
		{name: "no trip under way", hook: func() bool { return false }, land: (*Shop).Landed, wantNext: later},
		{name: "a trip that goes on", hook: func() bool { return true }, land: (*Shop).Landed, wantNext: t0.Add(retryGap)},
		{name: "a trip that goes on, the errand's drop", hook: func() bool { return true }, land: (*Shop).Teleported, wantNext: later},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.bag(adena(100000))
			r.visiting()
			r.p.Shop.Reach = 500
			r.s.Hooks().SupplyActive = tt.hook
			if r.s.start(t0) {
				t.Fatal("a visit started with no merchant in reach")
			}
			tt.land(r.s, later)
			if !r.s.nextAt.Equal(tt.wantNext) {
				t.Errorf("nextAt %v, want %v", r.s.nextAt, tt.wantNext)
			}
		})
	}
}
