package kit

import (
	"testing"
	"time"
)

func TestAlarm(t *testing.T) {
	due := at(2 * time.Second)
	tests := []struct {
		name   string
		alarm  Alarm
		spends []time.Time
		armed  bool
	}{
		{name: "armed, not spent", alarm: Alarm{At: due, Armed: true}, armed: true},
		{name: "disarmed, not spent", alarm: Alarm{At: due}},
		{name: "spent before at", alarm: Alarm{At: due, Armed: true}, spends: []time.Time{due.Add(-time.Millisecond)}, armed: true},
		{name: "spent at at", alarm: Alarm{At: due, Armed: true}, spends: []time.Time{due}},
		{name: "spent after at", alarm: Alarm{At: due, Armed: true}, spends: []time.Time{due.Add(time.Second)}},
		{name: "spent twice", alarm: Alarm{At: due, Armed: true}, spends: []time.Time{due, due.Add(time.Second)}},
		{name: "zero at spent", alarm: Alarm{Armed: true}, spends: []time.Time{t0}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := tc.alarm
			for _, now := range tc.spends {
				a.Spend(now)
			}
			got, armed := a.Due()
			if got != tc.alarm.At || armed != tc.armed {
				t.Fatalf("Due() = %v, %v; want %v, %v", got.Sub(t0), armed, tc.alarm.At.Sub(t0), tc.armed)
			}
		})
	}
}
