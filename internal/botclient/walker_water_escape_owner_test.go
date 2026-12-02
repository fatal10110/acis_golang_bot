package botclient

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestOwnerWaterEscape starts the two bots the home run left stuck in the
// water off Talking Island where they stood, on the owner's data, and
// checks each gets out rather than idle (#972, #971):
//
//   - hz687 over the river NE of the village, held by the server at -3751
//     between the sea floor at -3904 and a deck at -3568, above the water
//     zone's top (-3779): the server walks it as on ground from there, each
//     step snapping to the deck and blocked (acis_golang#5637), so the bot
//     claims a spot and its walk asks /unstuck at once instead of swimming
//     out from the floor; also with gludio32_1725_01m1, the spot whose walk
//     ended "unreachable: blocked" on the home run, as the only spot.
//   - hz950 in the open sea SW of the island, 282 over its floor, with no
//     landing within walkBudget cells: it swims ashore (a move) or, with
//     no landing within swimOutBudget, names the case and asks /unstuck.
//
// It logs how long the first decision, the swim search, took. It reads the
// owner's geodata, so it skips unless BOT_NAV_GEODATA, BOT_NAV_GEOENGINE,
// BOT_NAV_GEODATA_CACHE, BOT_NAV_CACHE (the nav cache built with the
// datapack's water) and BOT_NAV_DATAPACK (the xml directory) are set.
func TestOwnerWaterEscape(t *testing.T) {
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
	spots := d.Spots()
	for _, tc := range []struct {
		name  string
		pos   Point
		level int32
		spot  string // the only spot the bot may claim; any when empty
		want  []actionKind
	}{
		{"hz687", Point{X: -79196, Y: 248933, Z: -3751}, 2, "", []actionKind{actUserCommand}},
		{"hz687-01m1", Point{X: -79196, Y: 248933, Z: -3751}, 2, "gludio32_1725_01m1", []actionKind{actUserCommand}},
		{"hz950", Point{X: -108603, Y: 213168, Z: -4270}, 10, "", []actionKind{actMove, actUserCommand}},
	} {
		pick := spots
		if tc.spot != "" {
			pick = nil
			for _, sp := range spots {
				if sp.Maker == tc.spot {
					pick = append(pick, sp)
				}
			}
			if len(pick) == 0 {
				t.Fatalf("no spot %s in the datapack", tc.spot)
			}
		}
		for _, swim := range []int32{20, 50} {
			t.Run(fmt.Sprintf("%s/swim%d", tc.name, swim), func(t *testing.T) {
				p := DefaultPersona()
				p.IdleChance = 0
				b, _, _ := newNavBrain(t, n, p, tc.pos)
				var logged bytes.Buffer
				b.log = slog.New(slog.NewTextHandler(&logged, nil))
				b.cfg.log = b.log
				b.world.Self.Level, b.world.Self.SwimSpeed = tc.level, swim
				b.cfg.Spots = NewSpotRegistry(pick, 1)
				now := at(time.Second)
				start := time.Now()
				a, ok := b.ruleSpot(now)
				t.Logf("first decision took %v: kind %v, spot held %v, no spot %q", time.Since(start), a.kind, b.spot.held, b.spot.why)
				if !ok {
					t.Fatalf("the spot rule idles (no spot %q, walk %q)", b.spot.why, b.walk.failed())
				}
				for _, k := range tc.want {
					if a.kind == k {
						t.Logf("log:\n%s", logged.String())
						return
					}
				}
				t.Fatalf("kind %v (walk %q, no spot %q), want one of %v", a.kind, b.walk.failed(), b.spot.why, tc.want)
			})
		}
	}
}
