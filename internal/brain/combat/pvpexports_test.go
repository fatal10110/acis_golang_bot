package combat

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
)

// TestPvPExportsOff: what pvp reads of a nil Combat is the combat that is off.
func TestPvPExportsOff(t *testing.T) {
	var c *Combat
	if a, ok := c.TryStep(mobID, botclient.Step{Skill: windStrike}, kit.StepState{}, false, t0); ok || a.Kind() != botclient.ActHold {
		t.Error("a nil Combat casts a step")
	}
	if c.Forced(mobID, t0) || c.SpiritshotCharged() || c.HealReady(t0) || c.PotionReady(t0) || c.Sustains(windStrike) {
		t.Error("a nil Combat answers as a combat that is on")
	}
	if c.Disengage(t0).Kind() != botclient.ActHold || c.Profile().MaxHP != 0 {
		t.Error("a nil Combat disengages or has a profile")
	}
}

// TestNearAny: a stand point within the skip distance of a skipped one, in the
// plane, is skipped too.
func TestNearAny(t *testing.T) {
	skipped := []Point{{X: 0, Y: 0}, {X: 1000, Y: 1000}}
	for _, tt := range []struct {
		p    Point
		want bool
	}{
		{Point{X: 100}, true}, {Point{X: 101}, false}, {Point{X: 1000, Y: 1099, Z: 500}, true}, {Point{X: 500, Y: 500}, false},
	} {
		if got := nearAny(tt.p, skipped, duelSkipNear); got != tt.want {
			t.Errorf("nearAny(%v) = %v, want %v", tt.p, got, tt.want)
		}
	}
	if nearAny(Point{}, nil, duelSkipNear) {
		t.Error("nothing skipped, a point is near it")
	}
}
