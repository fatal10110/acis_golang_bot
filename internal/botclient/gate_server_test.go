package botclient

import (
	"fmt"
	"math/rand/v2"
	"syscall"
	"testing"
	"time"
)

// dialOn waits on turn.Dial to s, advancing clock to every timer the gate
// arms, and returns when the dial started.
func dialOn(t *testing.T, clock *fakeClock, turn *Turn, s Server) time.Time {
	t.Helper()
	dialed := make(chan error, 1)
	go func() { dialed <- turn.Dial(t.Context(), s) }()
	for {
		select {
		case err := <-dialed:
			if err != nil {
				t.Fatalf("dial %s: %v", s, err)
			}
			return clock.Now()
		case <-clock.armed:
			clock.advanceToNext()
		}
	}
}

// TestLoginGateSpacesPerServer checks that the gate spaces the dials to each
// server apart, the login and game servers running accept filters of their
// own: a dial to one server does not wait on the last dial to the other, and
// two dials to one server are the spacing apart, plus a jitter on a spaced
// gate. The panel's spacing and the allowlisted gate apply to both.
func TestLoginGateSpacesPerServer(t *testing.T) {
	const L, G = LoginServer, GameServer
	tests := []struct {
		name        string
		allowlisted bool
		set         time.Duration // a spacing set on the panel, 0 keeps the default
		dials       []Server
		// lo and hi bound the time between two dials to one server: [lo, hi).
		lo, hi time.Duration
	}{
		{name: "spaced login then game", dials: []Server{L, G, L, G, L, G}, lo: dialSpacing, hi: dialSpacing + dialJitter},
		{name: "spaced game then login", dials: []Server{G, L, G, L}, lo: dialSpacing, hi: dialSpacing + dialJitter},
		{name: "spaced runs", dials: []Server{L, L, G, G, L, G, G}, lo: dialSpacing, hi: dialSpacing + dialJitter},
		{name: "spaced raised", set: 5 * time.Second, dials: []Server{L, G, L, G, G, L}, lo: 5 * time.Second, hi: 5*time.Second + dialJitter},
		{name: "allowlisted", allowlisted: true, dials: []Server{L, G, L, L, G, G}, lo: 0, hi: 1},
		{name: "allowlisted raised", allowlisted: true, set: 800 * time.Millisecond, dials: []Server{L, G, L, G, G}, lo: 800 * time.Millisecond, hi: 800*time.Millisecond + 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := newFakeClock(t0)
			g := NewLoginGate(clock, rand.New(rand.NewPCG(1, 2)))
			if tt.allowlisted {
				g = NewAllowlistedLoginGate(clock, rand.New(rand.NewPCG(1, 2)))
			}
			if tt.set != 0 {
				if err := g.SetSpacing(tt.set); err != nil {
					t.Fatal(err)
				}
			}
			turn, err := g.Take(t.Context(), "bot1")
			if err != nil {
				t.Fatal(err)
			}
			defer turn.Done()
			last := map[Server]time.Time{}
			var prev time.Time
			for i, s := range tt.dials {
				at := dialOn(t, clock, turn, s)
				turn.Dialed(nil)
				if before, ok := last[s]; ok {
					if gap := at.Sub(before); gap < tt.lo || gap >= tt.hi {
						t.Errorf("dial %d (%s) started %s after the previous %s dial, want in [%s, %s)", i, s, gap, s, tt.lo, tt.hi)
					}
				} else if i > 0 && at != prev {
					// The first dial to a server waits on no dial to the other.
					t.Errorf("first %s dial %d started %s after the previous dial, want at once", s, i, at.Sub(prev))
				}
				last[s], prev = at, at
			}
		})
	}
}

// TestLoginGateHoldsEveryServer checks that the quiet after a dial closed at
// accept and the fleet backoff after a refused dial stay process-wide: the
// next dial to either server waits them, whichever server the dial that
// started them went to.
func TestLoginGateHoldsEveryServer(t *testing.T) {
	refused := fmt.Errorf("dial: %w", syscall.ECONNREFUSED)
	tests := []struct {
		name   string
		err    error
		lo, hi time.Duration // the wait of the next dial: [lo, hi)
	}{
		{name: "closed at accept", err: errAcceptClosed, lo: banQuiet, hi: banQuiet + 1},
		{name: "refused", err: refused, lo: refusedBase / 2, hi: refusedBase},
	}
	for _, tt := range tests {
		for _, ended := range []Server{LoginServer, GameServer} {
			for _, next := range []Server{LoginServer, GameServer} {
				t.Run(fmt.Sprintf("%s on %s then %s", tt.name, ended, next), func(t *testing.T) {
					clock := newFakeClock(t0)
					g := NewLoginGate(clock, rand.New(rand.NewPCG(1, 2)))
					turn, err := g.Take(t.Context(), "bot1")
					if err != nil {
						t.Fatal(err)
					}
					defer turn.Done()
					at := dialOn(t, clock, turn, ended)
					turn.Dialed(tt.err)
					if wait := dialOn(t, clock, turn, next).Sub(at); wait < tt.lo || wait >= tt.hi {
						t.Errorf("next dial waited %s, want in [%s, %s)", wait, tt.lo, tt.hi)
					}
				})
			}
		}
	}
}
