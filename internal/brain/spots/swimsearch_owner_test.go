package spots

import (
	"log/slog"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestOwnerSwimSearch is the swim out that held a bot 9.77 s (#1717, hz60 of
// night run 8) on the owner's geodata: the same landing by the same route, and
// over the shipped spots the same spot point as the plain search from every
// SCC near each spot and from every shore the swim asks about. It skips unless
// BOT_NAV_GEODATA, BOT_NAV_GEOENGINE, BOT_NAV_GEODATA_CACHE, BOT_NAV_CACHE and
// BOT_NAV_DATAPACK (the xml directory) are set.
func TestOwnerSwimSearch(t *testing.T) {
	env := func(k string) string {
		v := os.Getenv(k)
		if v == "" {
			t.Skipf("%s not set: the owner-geodata test runs locally only", k)
		}
		return v
	}
	files := botclient.NavFiles{
		Geodata: env("BOT_NAV_GEODATA"), Geoengine: env("BOT_NAV_GEOENGINE"),
		Cache: env("BOT_NAV_GEODATA_CACHE"), NavCache: env("BOT_NAV_CACHE"), LRUBytes: nav.DefaultMemberCacheBytes,
	}
	xmlDir := env("BOT_NAV_DATAPACK")
	n, closeNav, err := botclient.OpenNav(files, xmlDir, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer closeNav()
	d, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	s := pointRig(t, n, botclient.NewSpotRegistry(d.Spots(), 1))
	s.w.Self.SwimSpeed, s.w.Self.RunSpeed = 50, 150
	s.walker.Size()

	shores := make(map[int32]walk.NavPoint)
	start := time.Now()
	route, ok := s.walker.SwimOut(location.Location{X: 82219, Y: 159915, Z: -4208}, walk.SwimFor{}, func(p walk.NavPoint) bool {
		shores[p.M.SCC()] = p
		return s.spotsFrom(p)
	})
	t.Logf("swim out in %v over %d cells, %d shore SCCs", time.Since(start), s.walker.Cells(), len(shores))
	want := []location.Location{
		{X: 82219, Y: 159915, Z: -4208},
		{X: 83432, Y: 157736, Z: -4120},
		{X: 84760, Y: 156392, Z: -4056},
		{X: 84760, Y: 153896, Z: -4088},
		{X: 83496, Y: 151752, Z: -3824},
		{X: 83464, Y: 151720, Z: -3792},
		{X: 83464, Y: 151704, Z: -3776},
	}
	if !ok || !slices.Equal(route, want) {
		t.Errorf("route %v %v, want %v", ok, route, want)
	}

	asked, found := 0, 0
	spots := d.Spots()
	for i := range spots {
		sp := &spots[i]
		// A bot of each SCC with ground by the spot, and of each shore's.
		near := make(map[int32]walk.NavPoint)
		s.walker.Plan().NearestWalkableFunc(location.Location{X: int(sp.Center.X), Y: int(sp.Center.Y), Z: int(sp.Z)}, spotSnap, func(c nav.Cell) bool {
			at := Point{X: int32(engine.WorldX(c.X)), Y: int32(engine.WorldY(c.Y)), Z: int32(c.Z)}
			if p, ok := s.walker.Locate(at); ok && p.M.Kind() == nav.InSCC {
				near[p.M.SCC()] = p
			}
			return false
		})
		for _, from := range near {
			asked++
			if sameSnap(t, s, sp, from) {
				found++
			}
		}
		// Every 20th spot from every shore: almost all have no point.
		if i%20 != 0 {
			continue
		}
		for _, from := range shores {
			asked++
			if sameSnap(t, s, sp, from) {
				found++
			}
		}
	}
	t.Logf("%d spots, %d asks, %d with a point", len(spots), asked, found)
}
