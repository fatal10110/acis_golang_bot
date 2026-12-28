package botclient

import (
	"testing"
	"time"
)

// TestWorldDayNight holds the server's day and night as the bot reads it from
// CharSelected's game minute and the time since (server task/gameclock.go: a
// game minute is 10 s, night is 00:00-05:59).
func TestWorldDayNight(t *testing.T) {
	born := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		minute int32
		after  time.Duration
		night  bool
		since  time.Duration // from born
	}{
		{"midnight at login", 0, 0, true, 0},
		{"the night's last minute", 359, 0, true, -359 * 10 * time.Second},
		{"day breaks", 359, 10 * time.Second, false, 10 * time.Second},
		{"the day's last minute", 1439, 0, false, -(1439 - 360) * 10 * time.Second},
		{"night falls", 1439, 10 * time.Second, true, 10 * time.Second},
		{"a day later, at night", 100, 4*time.Hour + time.Minute, true, 4*time.Hour - 1000*time.Second},
		{"a day later, by day", 720, 4 * time.Hour, false, 4*time.Hour - 3600*time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, _ := NewWorld(Self{ObjectID: 1, GameMinute: tt.minute, HasGameMinute: true}, born)
			night, since, ok := w.DayNight(born.Add(tt.after))
			if !ok || night != tt.night || !since.Equal(born.Add(tt.since)) {
				t.Errorf("DayNight = %v since %v, %v; want %v since %v", night, since.Sub(born), ok, tt.night, tt.since)
			}
		})
	}
	w, _ := NewWorld(Self{ObjectID: 1}, born)
	if _, _, ok := w.DayNight(born); ok {
		t.Error("a world with no game time from the server knows the day and night")
	}
}
