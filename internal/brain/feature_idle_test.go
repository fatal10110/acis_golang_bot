package brain

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
)

// TestIdleAnchorHook: with spots and idle on, the spots' Anchor hook is idle's
// (the arrival at a spot and the earn give-up move the idle drift's anchor);
// with idle off it stays unset. The move itself is idle's TestDriftCenter.
func TestIdleAnchorHook(t *testing.T) {
	places := []string{"spots", "idle"}
	on := placesRig(t, places, botclient.FeatureSpots, botclient.FeatureIdle)
	if peek[*spots.Spots](on.b, "spots").Hooks().Anchor == nil {
		t.Error("spots' Anchor hook is not set by the idle")
	}
	off := placesRig(t, places, botclient.FeatureSpots)
	if peek[*spots.Spots](off.b, "spots").Hooks().Anchor != nil {
		t.Error("spots' Anchor hook is set with idle off")
	}
}
