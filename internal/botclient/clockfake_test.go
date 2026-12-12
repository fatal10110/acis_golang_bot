package botclient

import (
	"sync"
	"time"
)

// fakeClock is a Clock that moves only when a test advances it. Every timer
// created or reset signals armed, so a test can wait for the brain to park
// before it advances the time. Every timer fired counts in fires and
// signals fired.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
	fires  int // guarded by mu
	armed  chan struct{}
	fired  chan struct{}
}

func newFakeClock(now time.Time) *fakeClock {
	return &fakeClock{now: now, armed: make(chan struct{}, 1), fired: make(chan struct{}, 1)}
}

func (c *fakeClock) fireLocked() {
	for _, t := range c.timers {
		if t.active && !t.when.After(c.now) {
			t.fireLocked()
		}
	}
}

// waitFor blocks until cond holds for the time and the count of timers
// fired, checked again after every fire, or until stop closes.
func (c *fakeClock) waitFor(stop <-chan struct{}, cond func(now time.Time, fires int) bool) {
	for {
		c.mu.Lock()
		ok := cond(c.now, c.fires)
		c.mu.Unlock()
		if ok {
			return
		}
		select {
		case <-c.fired:
		case <-stop:
			return
		}
	}
}

type fakeTimer struct {
	clock  *fakeClock
	ch     chan time.Time
	when   time.Time
	active bool
}

func (t *fakeTimer) C() <-chan time.Time { return t.ch }

// fireLocked fires t at the clock's time.
func (t *fakeTimer) fireLocked() {
	c := t.clock
	t.active = false
	t.ch <- c.now
	c.fires++
	signal(c.fired)
}

func (t *fakeTimer) Reset(d time.Duration) {
	c := t.clock
	c.mu.Lock()
	t.drainLocked()
	t.when, t.active = c.now.Add(d), true
	c.fireLocked()
	c.mu.Unlock()
	signal(c.armed)
}

func (t *fakeTimer) Stop() {
	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()
	t.active = false
	t.drainLocked()
}

func (t *fakeTimer) drainLocked() {
	select {
	case <-t.ch:
	default:
	}
}
