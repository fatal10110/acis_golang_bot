package botregistry

import (
	"math"
	"testing"
)

// The dry run's wait for a first find (#1596), which runs without the datapack the dry run needs.
func TestFirstFind(t *testing.T) {
	inf := math.Inf(1)
	for _, tc := range []struct {
		name                    string
		perKill, rolls, perHour float64
		kills, minutes          float64
	}{
		// One part in about 20 kills: a find is one part, the wait about 60/perHour.
		{"a low rate", 0.05, 100, 2.5, 20.5, 24.6},
		// Several parts a kill: nearly every kill finds, the wait far under a part's share of the
		// hour times the parts a kill.
		{"several parts a kill", 5, 100, 250, 1.006, 1.207},
		// One roll: the spoiled kills, the time as the rate gives it.
		{"a spoil", 0.25, 1, 2, 4, 30},
		{"a sure spoil", 1.2, 1, 6, 1, 12},
		{"no part a kill", 0, 100, 2, inf, inf},
		{"no rate", 0.05, 100, 0, inf, inf},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kills, minutes := firstFind(tc.perKill, tc.rolls, tc.perHour)
			near := func(got, want float64) bool { return got == want || math.Abs(got-want) < 0.05 }
			if !near(kills, tc.kills) || !near(minutes, tc.minutes) {
				t.Errorf("firstFind = %.3f kills, %.3f minutes, want %.3f, %.3f", kills, minutes, tc.kills, tc.minutes)
			}
		})
	}
}
