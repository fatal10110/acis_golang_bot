package status

import "testing"

// TestSpecNoWayOutCutOff holds that cut off ground (#1678) leaves the bot no
// way out of where it stands, so a stranded member is not sent to it as its
// leader.
func TestSpecNoWayOutCutOff(t *testing.T) {
	if !noWayOut(noSpotCutOff) {
		t.Errorf("noWayOut(%q) = false, want true", noSpotCutOff)
	}
}
