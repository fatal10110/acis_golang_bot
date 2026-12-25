package botclient

import (
	"os"
	"testing"
)

// The seam of the specs that play on the shipped datapack's weights (#1560).

// ShippedTravel is a travel map over the shipped datapack that BOT_DATAPACK_XML
// names, with its recipes, drop tables and every template's weight; the spec
// skips without it. The datapack is loaded once for the test binary and shared:
// the map reads it and never writes it.
func ShippedTravel(t *testing.T) *TravelMap {
	t.Helper()
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	return NewTravelMap(dp, DefaultSupplyConfig())
}
