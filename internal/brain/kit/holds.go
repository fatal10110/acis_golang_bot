package kit

import (
	"maps"
	"time"
)

// Holds keeps keys held until a time each: shunned NPCs, avoided spots,
// retries, the blacklist. A key is held while now is before its time. A
// Holds is unsynchronized: the brain goroutine owns each one it keeps, and
// a map shared by brains behind a lock does not use it.
type Holds[K comparable] map[K]time.Time

// Set holds k until until, replacing the time it had.
func (h Holds[K]) Set(k K, until time.Time) { h[k] = until }

// Extend holds k until until unless it is held later already: it keeps the
// later time and never shortens a hold.
func (h Holds[K]) Extend(k K, until time.Time) {
	if until.After(h[k]) {
		h[k] = until
	}
}

// Held reports whether k is held at now: false for a key never set, and
// for any key of a nil Holds.
func (h Holds[K]) Held(k K, now time.Time) bool { return now.Before(h[k]) }

// Prune forgets the keys not held at now. It does nothing on a nil Holds.
func (h Holds[K]) Prune(now time.Time) {
	maps.DeleteFunc(h, func(_ K, until time.Time) bool { return !now.Before(until) })
}
