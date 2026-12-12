package botclient

import "time"

// The seam of the driver (driver_test.go): what a spec in the external test
// package needs to drive a bot and read what Run would return.

// FakeClock is the clock that moves only when a test advances it.
type FakeClock = fakeClock

// NewFakeClock returns a FakeClock that stands at now.
func NewFakeClock(now time.Time) *FakeClock { return newFakeClock(now) }

// The exported methods of FakeClock are a spec's to call, so they are here;
// the rest of the fake is in clockfake_test.go.

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) NewTimer(d time.Duration) Timer {
	t := &fakeTimer{clock: c, ch: make(chan time.Time, 1)}
	c.mu.Lock()
	c.timers = append(c.timers, t)
	c.mu.Unlock()
	t.Reset(d)
	return t
}

// Advance moves the time on by d and fires every timer then due.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	c.fireLocked()
}

// The errors Run returns that the package keeps to itself.
var (
	ErrLeftWorld     = errLeftWorld
	ErrServerClose   = errServerClose
	ErrConnLost      = errConnLost
	ErrLogoutTimeout = errLogoutTimeout
)
