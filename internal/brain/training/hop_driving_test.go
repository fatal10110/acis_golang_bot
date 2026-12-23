package training

import "testing"

// TestHopDriving: the hop's trip runs on its way out and back, and neither idle
// nor on a nil Training.
func TestHopDriving(t *testing.T) {
	var off *Training
	if off.HopDriving() {
		t.Error("a nil Training drives a hop")
	}
	for _, tc := range []struct {
		phase hopPhase
		want  bool
	}{{hopNone, false}, {hopOut, true}, {hopAway, false}, {hopBack, true}} {
		tr := &Training{}
		tr.hop.phase = tc.phase
		if got := tr.HopDriving(); got != tc.want {
			t.Errorf("phase %v: HopDriving = %v, want %v", tc.phase, got, tc.want)
		}
	}
}
