package botclient

import (
	"testing"
	"time"
)

// earnStuckAt drives hz58 into the earning mode at 1s and to its first
// give-up (earnGaveUp) at EarnGiveUp+1s, and returns that time.
func earnStuckAt(t *testing.T, b *Brain) time.Time {
	t.Helper()
	linkBrain(b, standing{})
	b.decide(at(time.Second))
	if v := &b.spot; !v.held || !v.earning {
		t.Fatalf("first decision: spot held %v earning %v, want an earning spot", v.held, v.earning)
	}
	now := at(b.persona.Spots.EarnGiveUp + time.Second)
	b.decide(now)
	if !b.spot.earn.stuck {
		t.Fatal("not stuck after the window")
	}
	return now
}

// checkPaused fails unless b, decided at now, holds stuck in town with
// Status.Stuck shown and its pause before the next retry at pause.
func checkPaused(t *testing.T, b *Brain, now time.Time, pause time.Duration) {
	t.Helper()
	b.decide(now)
	b.publishStatus(now, true)
	v, st := &b.spot, b.Status()
	if v.farming() || !v.earn.stuck || st.Stuck != stuckEarning || st.Earning {
		t.Fatalf("at %v: spot held %v beside %v stuck %v, Status Stuck %q Earning %v; want paused in town", now.Sub(t0), v.held, v.beside, v.earn.stuck, st.Stuck, st.Earning)
	}
	if v.earn.pause != pause {
		t.Fatalf("at %v: pause %v, want %v", now.Sub(t0), v.earn.pause, pause)
	}
}

// checkRetry fails unless b, decided at now, retries the earning mode:
// Status.Stuck cleared, an earning spot claimed, a fresh window from now.
func checkRetry(t *testing.T, b *Brain, now time.Time) {
	t.Helper()
	b.decide(now)
	b.publishStatus(now, true)
	v, st := &b.spot, b.Status()
	if v.earn.stuck || st.Stuck != "" || !v.held || !v.earning {
		t.Fatalf("at %v: stuck %v (Status.Stuck %q), spot held %v earning %v; want a retry claiming an earning spot", now.Sub(t0), v.earn.stuck, st.Stuck, v.held, v.earning)
	}
	if !v.earn.since.Equal(now) {
		t.Fatalf("at %v: window since %v, want a fresh one", now.Sub(t0), v.earn.since.Sub(t0))
	}
}

// TestEarnRetryBackOff checks the retry of a stuck bot (#820) with hz58:
// it holds stuck in town through SpotPolicy.EarnRetry (2 h), then retries
// the earning mode with Status.Stuck cleared; each retry that lands no kill
// in EarnGiveUp gives up again for twice the pause before, 4 h then 8 h,
// and EarnRetryMax keeps it at 8 h after.
func TestEarnRetryBackOff(t *testing.T) {
	b := newHz58(t)
	p := b.persona.Spots
	if p.EarnRetry != 2*time.Hour || p.EarnRetryMax != 8*time.Hour {
		t.Fatalf("EarnRetry %v EarnRetryMax %v, want the farmer's 2h and 8h", p.EarnRetry, p.EarnRetryMax)
	}
	now := earnStuckAt(t, b)
	for i, pause := range []time.Duration{2 * time.Hour, 4 * time.Hour, 8 * time.Hour, 8 * time.Hour, 8 * time.Hour} {
		checkPaused(t, b, now.Add(time.Second), pause)
		checkPaused(t, b, now.Add(pause-time.Second), pause)
		now = now.Add(pause)
		checkRetry(t, b, now)
		if i == 4 {
			break
		}
		b.decide(now.Add(p.EarnGiveUp - time.Second))
		if b.spot.earn.stuck {
			t.Fatalf("retry %d: stuck inside the window", i+1)
		}
		now = now.Add(p.EarnGiveUp)
		b.decide(now)
		if !b.spot.earn.stuck {
			t.Fatalf("retry %d: not stuck after a window with no kill", i+1)
		}
	}
}

// TestEarnRetryEnds checks what restarts the back-off (#820): a retry that
// lands a kill earns on, out of the stuck state, and its next give-up
// pauses EarnRetry again; so does one in which the death penalty changed.
// A penalty lifted in a retry closes the window and the back-off.
// EarnRetry 0 holds the bot stuck for good, as #772 shipped.
func TestEarnRetryEnds(t *testing.T) {
	tests := []struct {
		name  string
		retry time.Duration // SpotPolicy.EarnRetry; the default when 0
		kill  bool          // a kill 10 minutes into the second retry
		dies  bool          // a death 10 minutes into the second retry
		lift  bool          // the penalty lifted 10 minutes into the second retry
	}{
		{name: "a kill in the retry", kill: true},
		{name: "a death in the retry", dies: true},
		{name: "the penalty lifted in the retry", lift: true},
		{name: "EarnRetry 0: never retries", retry: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newHz58(t)
			if tt.retry < 0 {
				b.persona.Spots.EarnRetry = 0
			}
			p := b.persona.Spots
			now := earnStuckAt(t, b)
			if tt.retry < 0 {
				checkPaused(t, b, now.Add(100*time.Hour), 0)
				return
			}
			// The first retry lands no kill: the second pause is 4 h.
			now = now.Add(2 * time.Hour)
			checkRetry(t, b, now)
			now = now.Add(p.EarnGiveUp)
			checkPaused(t, b, now, 4*time.Hour)
			now = now.Add(4 * time.Hour)
			checkRetry(t, b, now)
			mid := now.Add(10 * time.Minute)
			switch {
			case tt.kill:
				if err := b.handle(earnKill(b, mob), mid); err != nil {
					t.Fatal(err)
				}
				if b.spot.earn.pause != 0 {
					t.Fatalf("after the kill: pause %v, want 0", b.spot.earn.pause)
				}
				b.decide(now.Add(p.EarnGiveUp + time.Second))
				b.publishStatus(now.Add(p.EarnGiveUp+time.Second), true)
				if v := &b.spot; v.earn.stuck || b.Status().Stuck != "" || !v.held || !v.earning {
					t.Fatalf("after the kill: stuck %v (Status.Stuck %q), held %v earning %v; want earning on", v.earn.stuck, b.Status().Stuck, v.held, v.earning)
				}
				now = mid
			case tt.dies:
				b.world.Apply(SystemMessage{ID: msgDeathPenaltyLevelAdded, Number: 16}, mid)
			case tt.lift:
				b.world.Apply(SystemMessage{ID: msgDeathPenaltyLifted}, mid)
				b.decide(mid)
				b.publishStatus(mid, true)
				if v := &b.spot; !v.earn.since.IsZero() || v.earn.stuck || b.Status().Stuck != "" || v.earn.pause != 0 {
					t.Fatalf("after the lift: window since %v, stuck %v (Status.Stuck %q), pause %v; want closed, not stuck, pause 0", v.earn.since, v.earn.stuck, b.Status().Stuck, v.earn.pause)
				}
				return
			}
			checkPaused(t, b, now.Add(p.EarnGiveUp), 2*time.Hour)
		})
	}
}
