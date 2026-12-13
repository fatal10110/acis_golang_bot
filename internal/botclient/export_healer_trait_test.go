package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// FallbackSpots are a level 14 squire's spots, those of its level window
// and those under it (fallbackSpots).
func FallbackSpots() []datapack.Spot { return fallbackSpots() }

// SplitNav is the ground FallbackSpots stand on (splitNav).
func SplitNav(tb testing.TB) *Nav { return splitNav(tb) }
