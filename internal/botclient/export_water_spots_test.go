package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// FixtureLakeNav is the ground of the swimming tests: open ground with a lake
// across X 5000..6000 (swimLake), its floor at height 0.
func FixtureLakeNav(tb testing.TB) *Nav {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		tb.Fatal(err)
	}
	return n
}
