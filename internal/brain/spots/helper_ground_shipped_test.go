package spots

import (
	"os"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestShippedHelperGroundSpots reads the shipped datapack when
// BOT_DATAPACK_XML names its data/xml directory, and skips otherwise: the
// spots on the Imperial Gravekeeper's ground are the four of the Imperial Tomb
// whose bots died to its Slaves (#1628), and every level that had a spot in
// its window still has one.
func TestShippedHelperGroundSpots(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := datapack.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	all := dp.Spots()
	var on []string
	for i := range all {
		if all[i].HelperCaller != 0 {
			on = append(on, all[i].Maker)
		}
	}
	slices.Sort(on)
	if want := []string{"aden09_2518_09m1", "aden09_2518_10m1", "aden09_2518_20m1", "aden09_2518_21m1"}; !slices.Equal(on, want) {
		t.Errorf("spots on a helper caller's ground = %v, want %v", on, want)
	}
	policy := botclient.DefaultPersona().Spots
	for level := 1; level <= 85; level++ {
		before, after := 0, 0
		for i := range all {
			if !policy.Fits(&all[i], level) {
				continue
			}
			before++
			if all[i].HelperCaller == 0 {
				after++
			}
		}
		if before > 0 && after == 0 {
			t.Errorf("level %d: all its %d spots are on a helper caller's ground", level, before)
		}
		if before != after {
			t.Logf("level %d: %d spots in the window, %d left", level, before, after)
		}
	}
}
