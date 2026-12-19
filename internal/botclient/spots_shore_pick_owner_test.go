package botclient

import (
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestOwnerShorePick measures the shore spots on the owner's data (#1306):
// the ten t21_24_094xx and t21_24_096xx that the home run of 091417a never
// picked counted dry ground 4000 over their spawn band (mountain tops, in an
// SCC the Devil's Isle landing does not reach), so the registry drops them.
// For each wet-centred spot with dry ground near its centre it logs the
// verdict, and for each shore spot kept, whether the SCC of its dry ground
// holds a teleport destination of the datapack. It reads the owner's
// geodata, so it skips unless BOT_NAV_GEODATA, BOT_NAV_GEOENGINE,
// BOT_NAV_GEODATA_CACHE, BOT_NAV_CACHE (the nav cache built with the
// datapack's water) and BOT_NAV_DATAPACK (the xml directory) are set.
func TestOwnerShorePick(t *testing.T) {
	env := func(k string) string {
		v := os.Getenv(k)
		if v == "" {
			t.Skipf("%s not set: the owner-geodata test runs locally only", k)
		}
		return v
	}
	files := NavFiles{
		Geodata: env("BOT_NAV_GEODATA"), Geoengine: env("BOT_NAV_GEOENGINE"),
		Cache: env("BOT_NAV_GEODATA_CACHE"), NavCache: env("BOT_NAV_CACHE"), LRUBytes: nav.DefaultMemberCacheBytes,
	}
	xmlDir := env("BOT_NAV_DATAPACK")
	n, closeNav, err := OpenNav(files, xmlDir, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer closeNav()
	d, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	verdicts := n.ShoreVerdicts(d.Spots(), DefaultSpotDryShare)
	var kept []string
	for _, v := range verdicts {
		t.Logf("%s kept %v share %.3f dry %d wet %d dry ground z %d..%d band %d..%d %s", v.Maker, v.Kept, v.Share, v.Dry, v.Wet, v.DryLow, v.DryHigh, v.MinZ, v.MaxZ, v.Reason)
		if v.Kept {
			kept = append(kept, v.Maker)
		}
		if v.Kept && (strings.HasPrefix(v.Maker, "t21_24_094") || strings.HasPrefix(v.Maker, "t21_24_096")) {
			t.Errorf("%s kept: its dry ground z %d..%d is off its band %d..%d", v.Maker, v.DryLow, v.DryHigh, v.MinZ, v.MaxZ)
		}
	}
	_, dropped, shore := n.DrySpots(d.Spots(), DefaultSpotDryShare)
	t.Logf("shore spots kept %v: %d, wet dropped %d", kept, shore, dropped)

	// The SCC of each kept spot's dry ground against the teleport
	// destinations'.
	b, _, _ := newNavBrain(t, n, DefaultPersona(), Point{})
	raw, err := os.ReadFile(xmlDir + "/teleports.xml")
	if err != nil {
		t.Fatal(err)
	}
	var dests []navPoint
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`x="(-?\d+)" y="(-?\d+)" z="(-?\d+)"`).FindAllStringSubmatch(string(raw), -1) {
		if seen[m[0]] {
			continue
		}
		seen[m[0]] = true
		x, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		z, _ := strconv.Atoi(m[3])
		if p, ok := b.locatePlace(Point{X: int32(x), Y: int32(y), Z: int32(z)}); ok {
			dests = append(dests, p)
		}
	}
	for _, sp := range d.Spots() {
		if !slices.Contains(kept, sp.Maker) {
			continue
		}
		var from []string
		for _, dp := range dests {
			if _, ok := b.snapSpot(&sp, dp); ok {
				from = append(from, strconv.Itoa(int(dp.at.X))+","+strconv.Itoa(int(dp.at.Y)))
			}
		}
		t.Logf("%s: dry ground reached from %d of %d destinations %v", sp.Maker, len(from), len(dests), from[:min(len(from), 5)])
	}
}
