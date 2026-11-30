package botclient

import (
	"math/rand/v2"
	"testing"
	"time"
)

// TestSessionSpacesDialsPerServer checks that a bot's turn dials the login
// server, then the game server, with no spacing wait between them, and that
// the next bot's login dial waits the login spacing from the previous login
// dial, not from the game dial. The second bot's login answer outlasts the
// game spacing, so its game dial waits on nothing either.
func TestSessionSpacesDialsPerServer(t *testing.T) {
	answers := []time.Duration{300 * time.Millisecond, 2 * time.Second}
	clock := newFakeClock(t0)
	gate := NewLoginGate(clock, rand.New(rand.NewPCG(3, 4)))
	var logins, games []time.Time
	newBot := func(answer time.Duration) *Bot {
		n := &fakeNet{t: t}
		n.onLogin = func() {
			logins = append(logins, clock.Now())
			clock.Advance(answer)
		}
		n.onEnter = func(int, Character, func(string, int32)) error {
			games = append(games, clock.Now())
			return nil
		}
		return newTestBot(t, true, n, gate, clock)
	}
	for i, answer := range answers {
		b := newBot(answer)
		turn, err := gate.Take(t.Context(), "bot1")
		if err != nil {
			t.Fatal(err)
		}
		type entry struct {
			g   gameSession
			err error
		}
		done := make(chan entry, 1)
		go func() {
			g, _, err := b.enter(t.Context(), turn)
			done <- entry{g, err}
		}()
		for waiting := true; waiting; {
			select {
			case e := <-done:
				if e.err != nil {
					t.Fatalf("bot %d: enter = %v", i, e.err)
				}
				e.g.Close()
				waiting = false
			case <-clock.armed:
				clock.advanceToNext()
			}
		}
		turn.Done()
	}
	if len(logins) != 2 || len(games) != 2 {
		t.Fatalf("%d logins and %d game dials, want 2 of each", len(logins), len(games))
	}
	for i, answer := range answers {
		if wait := games[i].Sub(logins[i]); wait != answer {
			t.Errorf("bot %d: game dial %s after its login dial, want the login answer %s and no spacing wait", i, wait, answer)
		}
	}
	if gap := logins[1].Sub(logins[0]); gap < dialSpacing || gap >= dialSpacing+dialJitter {
		t.Errorf("second login dial %s after the first, want in [%s, %s)", gap, dialSpacing, dialSpacing+dialJitter)
	}
}
