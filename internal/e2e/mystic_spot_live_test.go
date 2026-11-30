package e2e

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestLiveMysticSpot runs a level 1 human mystic on Talking Island with the
// datapack's spots, once from its start point, once from the pond beside it
// and once from each sea position of #809's home-run bots: within a few
// minutes it holds a spot that fits its level and stands at it (#809). The
// home run saw human mystics there hold no spot for half an hour at run
// speed 50, their swim speed: they stood in the water, where the hierarchy
// has no SCC to pick a spot from. Each bot records every frame it
// reads into the mysticspot<n> directory of BOT_E2E_RECORD when set, else a
// temporary one.
func TestLiveMysticSpot(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	for i, c := range []struct {
		name string
		at   botclient.Point
	}{
		{"start", mysticStart},
		{"pond", mysticPond},
		{"hz509", mysticSea509},
		{"hz553", mysticSea553},
		{"hz687", mysticSea687},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			mysticSpot(t, tg, i+2, c.at)
		})
	}
}

// mysticPond is in the pond between the human mystic start and the village,
// on the ocean zone's low ground (WaterZone.xml 17_25_water1, maxZ -3779).
var mysticPond = botclient.Point{X: -89204, Y: 246347, Z: -3800}

// The three home-run bots of #809 the sea off Talking Island held (WaterZone.xml
// 17_25_water1, maxZ -3779): hz509 and hz553 1640 and 1890 units of swim
// from the nearest landing, past one breath, hz553 on the sea floor, and
// hz687 at the surface over a sea floor at -3904.
var (
	mysticSea509 = botclient.Point{X: -78270, Y: 250063, Z: -3886}
	mysticSea553 = botclient.Point{X: -78014, Y: 249728, Z: -4311}
	mysticSea687 = botclient.Point{X: -79196, Y: 248933, Z: -3751}
)

// humanMysticID is the human mystic's class id (humanMystic.xml).
const humanMysticID = 10

func mysticSpot(t *testing.T, tg *Target, n int, at botclient.Point) {
	ctx := scenarioCtx(t, 15*time.Minute)
	dp, err := datapack.Load(tg.Config().Datapack)
	if err != nil {
		t.Fatal(err)
	}
	spots := botclient.NewSpotRegistry(dp.Spots(), 1)
	byName := map[string]datapack.Spot{}
	for _, s := range dp.Spots() {
		byName[s.Maker] = s
	}
	leash := botclient.DefaultPersona().Spots.Leash
	rec, err := botclient.NewRecorder(filepath.Join(cmp.Or(os.Getenv("BOT_E2E_RECORD"), t.TempDir()), fmt.Sprintf("mysticspot%d", n)))
	if err != nil {
		t.Fatal(err)
	}
	gm := enterGM(t, ctx, tg)
	account, _ := tg.Account("ms", n)
	setup := botSetup{
		class: &botclient.HumanMystic,
		persona: func() botclient.Persona {
			p := botclient.DefaultPersona()
			// The spot alone: no merchant or Newbie Guide visits.
			p.Shop = botclient.ShopPolicy{}
			p.Newbie.MaxLevel = 0
			p.Loot.Pickup = false
			return p
		},
		brain: func(cfg *botclient.BrainConfig) { cfg.Spots = spots },
		tap:   rec,
	}
	f := runFresh(t, ctx, gm, 4, func() *farmer { return runWatched(t, ctx, tg, account, setup) })
	if c := f.bot.Status().ClassID; c != humanMysticID {
		t.Fatalf("%s is class %d, want a human mystic (%d): an earlier run created it", f.name, c, humanMysticID)
	}
	gmTeleport(t, ctx, gm, at)
	recallBot(t, ctx, tg, gm, f.name)
	start := time.Now()
	var logged time.Time
	untilBy(t, ctx, f.name+" at a spot that fits it", time.Now().Add(8*time.Minute), func() string {
		s := f.bot.Status()
		sp, ok := byName[s.Spot]
		state := fmt.Sprintf("level %d, spot %q at %v, walk %q, rule %q", s.Level, s.Spot, s.Position, s.Walk, s.Rule)
		if time.Since(logged) >= 10*time.Second {
			logged = time.Now()
			speed := int32(-1)
			if in, err := f.bot.Inspect(time.Second); err == nil {
				select {
				case got := <-in:
					speed = got.RunSpeed
				case <-time.After(2 * time.Second):
				}
			}
			t.Logf("%s after %v: %s, run speed %d", f.name, time.Since(start).Round(time.Second), state, speed)
		}
		if ok && atSpot(s.Position, sp, int64(leash)) {
			return ""
		}
		return state
	})
	t.Logf("%s stands at %s after %v", f.name, f.bot.Status().Spot, time.Since(start).Round(time.Second))
}
