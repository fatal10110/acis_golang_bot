package botclient

import (
	"testing"
	"time"
)

// TestSessionLateCancelEnds checks a session whose ctx ends only after
// runBot spent its whole session budget still ends: its Logout goes
// unanswered and only the time moving on to the logout's limit ends it. A
// shutdown that comes late, as when the scheduler leaves the goroutine that
// closes the brain's logout waiting while the brain's timers fire, must not
// freeze that time (#814).
func TestSessionLateCancelEnds(t *testing.T) {
	var clock *fakeClock
	var cancel func()
	lag := func(closed <-chan struct{}) {
		clock.mu.Lock()
		from := clock.fires
		clock.mu.Unlock()
		// Under 1s brain ticks lagFires fires spend the budget many times.
		clock.waitFor(closed, func(_ time.Time, fires int) bool { return fires-from >= lagFires })
		cancel()
		clock.waitFor(closed, func(_ time.Time, fires int) bool { return fires-from >= 10*lagFires })
		select {
		case <-closed:
		default:
			// The hang-up after it ends the session.
			t.Error("the session did not end after its ctx did: its timers fire, the time stands")
		}
	}
	n := &fakeNet{games: []gameScript{{hangUp: true, lag: lag}}}
	b, c, ctx := startBot(t, true, n)
	clock, cancel = c, n.cancel
	if err := runBot(ctx, b, clock); err != nil {
		t.Fatalf("Run = %v", err)
	}
	if len(n.played) != 1 || !n.played[0].sentOpcode(opGameLogout) {
		t.Errorf("played %d sessions, want 1 that sent Logout", len(n.played))
	}
	checkJoined(t, n)
}
