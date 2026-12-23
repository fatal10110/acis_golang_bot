package botclient

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// TestBrainRunAppliesQueuedEventsBeforeAWake: Run's timer and its queue are
// both ready after a stall, and select picks either. The answer to a Logout
// that waits in the queue when the Logout's deadline passes ends the session
// cleanly, not as unanswered, and the drain counts as the queue's wakeup.
// The event is queued without the queue's signal, so only the timer is
// ready: the outcome does not depend on select's choice.
func TestBrainRunAppliesQueuedEventsBeforeAWake(t *testing.T) {
	reg := botmetrics.NewRegistry(RuleNames()...)
	clock := newFakeClock(t0)
	out := make(chanSender, 16)
	b := NewBrain(newTestWorld(t), NewEvents(64), out, clock, BrainConfig{
		Metrics: reg.NewBot(), Rand: rand.New(rand.NewPCG(5, 6)),
	})
	b.requestLogout(t0)
	done, errc := make(chan struct{}), make(chan error, 1)
	go func() { errc <- b.Run(done, nil) }()
	if f := <-out; f[0] != opcode.GameClientLogout {
		t.Fatalf("sent opcode %#x, want Logout", f[0])
	}
	// Run reads the time and resets its timer by the difference: an advance
	// between the two would push the timer a whole timeout out, so the test
	// advances once the timer is set again.
	waitTimerSet(t, clock)
	b.events.tryPut(LeaveWorld{})
	clock.Advance(defaultLogoutTimeout + time.Second)
	if err := <-errc; err != nil {
		t.Fatalf("Run = %v, want nil: the queued LeaveWorld answers the Logout", err)
	}
	if s := reg.Collect(clock.Now()); s.Events != 1 || s.QueueDepth.Count != 1 {
		t.Errorf("events %d, drains %d: want one drain of the queued event", s.Events, s.QueueDepth.Count)
	}
}

// waitTimerSet blocks until a timer of clock is active: Run's, set for the
// Logout's deadline after it sent the Logout.
func waitTimerSet(t *testing.T, clock *fakeClock) {
	t.Helper()
	for {
		clock.mu.Lock()
		set := slices.ContainsFunc(clock.timers, func(tm *fakeTimer) bool { return tm.active })
		clock.mu.Unlock()
		if set {
			return
		}
		<-clock.armed
	}
}
