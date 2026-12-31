package botmetrics

import (
	"testing"
	"time"
)

// TestLateLine: one line per WakeWarnEvery over every bot of a registry, and
// none for a wakeup at the threshold or on a nil Bot.
func TestLateLine(t *testing.T) {
	r := NewRegistry()
	a, b := r.NewBot(), r.NewBot()
	start := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	late := WakeWarnThreshold + time.Microsecond
	for _, tc := range []struct {
		name  string
		bot   *Bot
		late  time.Duration
		after time.Duration
		want  bool
	}{
		{"at the threshold", a, WakeWarnThreshold, 0, false},
		{"over it", a, late, 0, true},
		{"another bot within the interval", b, time.Minute, WakeWarnEvery - time.Nanosecond, false},
		{"after the interval", b, late, WakeWarnEvery, true},
		{"and held again", a, late, WakeWarnEvery + time.Second, false},
		{"nil", nil, time.Minute, 3 * WakeWarnEvery, false},
	} {
		if got := tc.bot.LateLine(tc.late, start.Add(tc.after)); got != tc.want {
			t.Errorf("%s: LateLine = %v, want %v", tc.name, got, tc.want)
		}
	}
}
