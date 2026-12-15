package botclient

import (
	"testing"
	"time"
)

// TestSwingTimeByWeapon checks swingTime against hand-worked values of the
// server's attack (attack/controller.go DoAttack): the attack time 500000 /
// attack speed in whole milliseconds, a dual's finish three quarters of it,
// each cut to whole milliseconds, and a bow's the attack time itself.
func TestSwingTimeByWeapon(t *testing.T) {
	ms := time.Millisecond
	tests := []struct {
		name              string
		speed             int32
		single, dual, bow time.Duration
	}{
		{"attack time 1201", 416, 1200 * ms, 900 * ms, 1201 * ms},
		{"attack time 1666", 300, 1666 * ms, 1248 * ms, 1666 * ms},
		{"attack time 1706", 293, 1706 * ms, 1278 * ms, 1706 * ms},
		{"attack time 1000", 500, 1000 * ms, 750 * ms, 1000 * ms},
		{"floored at 100", 6000, 100 * ms, 75 * ms, 100 * ms},
		{"unknown speed", 0, slowSwing, slowSwing, slowSwing},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for kind, want := range map[swingKind]time.Duration{swingSingle: tc.single, swingDual: tc.dual, swingBow: tc.bow} {
				if got := swingTime(tc.speed, kind); got != want {
					t.Errorf("swingTime(%d, %d) = %v, want %v", tc.speed, kind, got, want)
				}
			}
		})
	}
}
