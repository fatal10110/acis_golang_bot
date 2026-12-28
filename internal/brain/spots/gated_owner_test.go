package spots

import (
	"log/slog"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestOwnerUnfarmableSpots reads the spots no bot is to farm on the owner's
// geodata and datapack, with the environment of the owner-geodata tests
// (internal/nav, ownerNav) and BOT_NAV_DATAPACK; it skips without them.
func TestOwnerUnfarmableSpots(t *testing.T) {
	env := func(k string) string {
		v := os.Getenv(k)
		if v == "" {
			t.Skipf("%s not set: the owner-geodata tests run locally only", k)
		}
		return v
	}
	files := botclient.NavFiles{
		Geodata: env("BOT_NAV_GEODATA"), Geoengine: env("BOT_NAV_GEOENGINE"), Cache: env("BOT_NAV_GEODATA_CACHE"),
		NavCache: env("BOT_NAV_CACHE"), LRUBytes: nav.DefaultMemberCacheBytes,
	}
	xmlDir := env("BOT_NAV_DATAPACK")
	quiet := slog.New(slog.DiscardHandler)
	n, closeNav, err := botclient.OpenNav(files, xmlDir, quiet)
	if err != nil {
		t.Fatal(err)
	}
	defer closeNav()
	dp, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	list, _, _ := n.DrySpots(dp.Spots(), botclient.DefaultSpotDryShare)
	started := time.Now()
	if err := MarkGated(list, dp.Zones.Sieges, xmlDir, n, quiet); err != nil {
		t.Fatal(err)
	}
	t.Logf("MarkGated took %v", time.Since(started))
	gated := map[int][]string{}
	var called []string
	for i := range list {
		if sp := &list[i]; sp.Gated != 0 {
			gated[sp.Gated] = append(gated[sp.Gated], sp.Maker)
		} else if sp.Caller != 0 {
			called = append(called, sp.Maker)
		}
	}
	for id, makers := range gated {
		t.Logf("residence %d: %d spots behind its gates: %v", id, len(makers), makers)
	}
	slices.Sort(called)
	slices.Sort(gated[63])
	if want := []string{"aden09_2518_09m1", "aden09_2518_10m1", "aden09_2518_20m1", "aden09_2518_21m1"}; !slices.Equal(called, want) {
		t.Errorf("spots a caller reaches = %v, want %v", called, want)
	}
	if want := []string{"rune07_azit2115_21", "rune07_azit2115_22", "rune07_azit2115_23", "rune07_azit2115_24", "rune07_azit2115_25"}; !slices.Equal(gated[63], want) {
		t.Errorf("spots behind the Wild Beast Reserve's gates = %v, want %v", gated[63], want)
	}
	// A spot in the Dion castle's siege zone outside its walls stays farmed.
	if i := slices.IndexFunc(list, func(sp datapack.Spot) bool { return sp.Maker == "dion16_2023_06" }); i < 0 || list[i].Unfarmable() {
		t.Errorf("dion16_2023_06 (index %d) is not farmed", i)
	}
}
