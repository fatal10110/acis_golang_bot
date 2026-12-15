package botclient

import (
	"testing"
	"time"
)

// TestSwingTimeWholeMillis checks swingTime against hand-worked values of the
// server's one-hit swing: the attack time 500000 / attack speed in whole
// milliseconds, at least 100, stepped twice by its half.
func TestSwingTimeWholeMillis(t *testing.T) {
	tests := []struct {
		name  string
		speed int32
		want  time.Duration
	}{
		{"odd attack time 1201 finishes 1 ms under it", 416, 1200 * time.Millisecond},
		{"even attack time 1666", 300, 1666 * time.Millisecond},
		{"whole attack time 1000", 500, 1000 * time.Millisecond},
		{"floored at 100", 6000, 100 * time.Millisecond},
		{"unknown speed", 0, slowSwing},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := swingTime(tc.speed, swingSingle); got != tc.want {
				t.Errorf("swingTime(%d) = %v, want %v", tc.speed, got, tc.want)
			}
		})
	}
}

// TestHitTimeSharedCut checks the spiritshot cut the server takes in floating
// point, and a speed not known yet: Wind Strike's template time is 4000 ms.
func TestHitTimeSharedCut(t *testing.T) {
	tests := []struct {
		name    string
		castSpd int32
		shot    bool
		want    time.Duration
	}{
		// 4000 x 333 / 1850 = 720; 0.7 x 720 is just under 504.
		{"charged cut of 720", 1850, true, 503 * time.Millisecond},
		{"unknown speed keeps the template time", 0, false, 4000 * time.Millisecond},
		{"unknown speed still takes the cut", 0, true, 2800 * time.Millisecond},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := guardBrain(t, false, 1, 0, Step{Skill: skillWindStrike})
			b.world.Self.CastSpd = tc.castSpd
			if tc.shot {
				carryBlessed(b)
			}
			if got := b.hitTime(skillWindStrike); got != tc.want {
				t.Errorf("hit time %v, want %v", got, tc.want)
			}
		})
	}
}
