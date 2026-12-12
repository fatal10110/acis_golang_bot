package botclient

import "time"

// The seam of the driver (driver_test.go): what a spec in the external test
// package needs to drive a bot and read what Run would return.

// FakeClock is the clock that moves only when a test advances it.
type FakeClock = fakeClock

// NewFakeClock returns a FakeClock that stands at now.
func NewFakeClock(now time.Time) *FakeClock { return newFakeClock(now) }

// The errors Run returns that the package keeps to itself.
var (
	ErrLeftWorld     = errLeftWorld
	ErrServerClose   = errServerClose
	ErrConnLost      = errConnLost
	ErrLogoutTimeout = errLogoutTimeout
)
