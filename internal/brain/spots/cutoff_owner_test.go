package spots

import (
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestOwnerCutOff asks CutOff, on the owner's data, where the night run of
// build ba0b716 left its idle supports (#1678): the basin west of the water
// zone 22_13_water2, hz215's ledge off it and the closed pocket in the Heine
// town zone are cut off; the shore hz242's swim lands on is not. It reads the
// owner's geodata, so it skips unless BOT_NAV_GEODATA, BOT_NAV_GEOENGINE,
// BOT_NAV_GEODATA_CACHE, BOT_NAV_CACHE and BOT_NAV_DATAPACK are set.
func TestOwnerCutOff(t *testing.T) {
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
	n, closeNav, err := botclient.OpenNav(files, xmlDir, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer closeNav()
	dp, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	list, _, _ := n.DrySpots(dp.Spots(), botclient.DefaultSpotDryShare)
	cfg := &botclient.BrainConfig{Persona: botclient.DefaultPersona(), Spots: botclient.NewSpotRegistry(list, 1), Travel: botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())}
	for _, tc := range []struct {
		name string
		pos  Point
		off  bool
	}{
		{"hz215", Point{X: 65436, Y: -131807, Z: -4577}, true},
		{"hz288", Point{X: 65438, Y: -133372, Z: -4576}, true},
		{"hz542", Point{X: 65431, Y: -132400, Z: -4600}, true},
		{"hz553", Point{X: 65437, Y: -133022, Z: -4578}, true},
		{"hz734", Point{X: 65424, Y: -132281, Z: -4600}, true},
		{"hz215 ledge", Point{X: 69631, Y: -129037, Z: -3552}, true},
		{"hz910", Point{X: 114077, Y: 217455, Z: -3600}, true},
		{"hz242 landing", Point{X: 116424, Y: 215400, Z: -3776}, false},
	} {
		w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
		w.SetGround(n.Engine)
		w.SetWater(n.Water)
		w.Apply(botclient.StopMove{ObjectID: selfID, Pos: tc.pos}, t0)
		wk := walk.New(w, fakeClock{}, slog.New(slog.DiscardHandler), botmetrics.NewRegistry().NewBot(), n, walk.Hooks{})
		s := New(Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Walker: wk, Clock: fakeClock{}})
		start := time.Now()
		off := s.CutOff(at(time.Second))
		t.Logf("%s: cut off %v in %v", tc.name, off, time.Since(start))
		if off != tc.off {
			t.Errorf("%s at %v: cut off %v, want %v", tc.name, tc.pos, off, tc.off)
		}
	}
}
