package botclient

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// lagFires is how many timers a lagging reader lets fire before it reads.
// Under 1s brain ticks it is well past stableSession, had the time moved
// with every fire.
const lagFires = 1000

// TestSessionStopsReaderLag runs sessions whose reader lags behind the
// brain, as a reader goroutine the scheduler leaves waiting does: it reads
// only once lagFires timers fired or the session time reached
// stableSession. runBot keeps the session time under stableSession, so the
// aborts count toward ErrRepeatedAborts and no unscripted fourth session is
// played (#755).
func TestSessionStopsReaderLag(t *testing.T) {
	var clock *fakeClock
	lag := func(closed <-chan struct{}) {
		start := clock.Now()
		clock.mu.Lock()
		from := clock.fires
		clock.mu.Unlock()
		clock.waitFor(closed, func(now time.Time, fires int) bool {
			return fires-from >= lagFires || now.Sub(start) >= stableSession
		})
	}
	lagging := gameScript{hangUp: true, lag: lag}
	n := &fakeNet{games: []gameScript{lagging, lagging, lagging}}
	n.onEnter = func(i int, _ Character, _ func(string, int32)) error {
		if i >= maxAborts {
			t.Errorf("entry %d: the aborts before it did not stop the bot", i)
			n.cancel()
			return fmt.Errorf("entry %d past the script", i)
		}
		return nil
	}
	b, c, ctx := startBot(t, true, n)
	clock = c
	err := runBot(ctx, b, clock)
	if !errors.Is(err, ErrRepeatedAborts) {
		t.Fatalf("Run = %v, want %v", err, ErrRepeatedAborts)
	}
	checkJoined(t, n)
}
