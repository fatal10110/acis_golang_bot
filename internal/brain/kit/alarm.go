package kit

import "time"

// Alarm is a wake-up armed for At: it pulls the next decision earlier, never
// later, until a decision runs at or after At and spends it. Its owner keeps
// reading At for its own logic; Armed only says whether the wake-up is still
// pending.
type Alarm struct {
	At    time.Time
	Armed bool
}

// Due is the time the alarm wakes the brain at and whether it still does.
func (a *Alarm) Due() (time.Time, bool) {
	return a.At, a.Armed
}

// Spend disarms the alarm once At is not after now; At stays as it is.
func (a *Alarm) Spend(now time.Time) {
	if !now.Before(a.At) {
		a.Armed = false
	}
}
