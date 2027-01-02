package spots

import (
	"log/slog"
	"math"
	"os"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestSpotPointOneWayOwner asks, on the owner's geodata and nav cache, every
// spot within reach from one-way-out ground by the places a bot stalled 15.5 s
// in one publish (#1717, hz78), with the plain search (a condensation search a
// cell) and as the spots do now, and holds the two to the same answers. It logs
// what each cost.
func TestSpotPointOneWayOwner(t *testing.T) {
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
	spots := d.Spots()
	rig := func() *Spots {
		c := *n
		c.Hier = nav.NewHierarchy(n.Hier.Graph(), n.Engine, n.Water, nav.DefaultMemberCacheBytes)
		return pointRig(t, &c, botclient.NewSpotRegistry(spots, 1))
	}

	from := worstOneWay(t, rig(), []Point{{X: -24565, Y: 121072, Z: -3688}, {X: -21544, Y: 122056, Z: -3472}})

	// The spots a publish may ask about: within the pick's straight-line reach.
	old, now := rig(), rig()
	p := &old.p.Spots
	far := max(float64(p.MaxTravel), float64(p.Wander))
	var near []int
	for i := range spots {
		if math.Sqrt(float64(horizontal2(from, Point{X: spots[i].Center.X, Y: spots[i].Center.Y}))) <= far {
			near = append(near, i)
		}
	}
	locate := func(s *Spots) walk.NavPoint {
		at, ok := s.walker.Locate(from)
		if !ok || at.M.Kind() != nav.OneWayOut {
			t.Fatalf("%+v is not one-way-out ground", from)
		}
		return at
	}
	stats := func(s *Spots) nav.CacheStats { return s.walker.Nav().Hier.Stats() }
	pass := func(name string, s *Spots, ask func(i int, from walk.NavPoint) (walk.NavPoint, bool), asked []int) []snapAnswer {
		here := locate(s)
		before, start := stats(s), time.Now()
		var answers []snapAnswer
		found := 0
		for _, i := range asked {
			p, ok := ask(i, here)
			a := snapAnswer{ok: ok}
			if ok {
				a.at, a.kind, a.scc = p.At, p.M.Kind(), p.M.SCC()
				found++
			}
			answers = append(answers, a)
			if time.Since(start) > 90*time.Second {
				break
			}
		}
		took, after := time.Since(start), stats(s)
		t.Logf("%s: %d of %d spots asked, %d found, %v; %d cells located, %d searches, %d SCCs popped", name, len(answers), len(asked), found, took,
			after.Pinned+after.Cached+after.Computed-before.Pinned-before.Cached-before.Computed,
			after.Searches-before.Searches, after.Popped-before.Popped)
		return answers
	}
	plain := pass("plain search", old, func(i int, here walk.NavPoint) (walk.NavPoint, bool) {
		return plainSnap(old, &spots[i], here)
	}, near)
	ask := func(i int, here walk.NavPoint) (walk.NavPoint, bool) { return now.SpotPoint(i, here) }
	cold := pass("reach, first publish", now, ask, near)
	pass("reach, next publish", now, ask, near)
	for k, want := range plain {
		if cold[k] != want {
			t.Errorf("spot %s: %+v, the plain search has %+v", spots[near[k]].Maker, cold[k], want)
		}
	}
}

type snapAnswer struct {
	at   Point
	kind nav.Kind
	scc  int32
	ok   bool
}

// worstOneWay is the one-way-out ground within 2000 of places whose reach walks
// the most SCCs: a search that answers no costs the most from there.
func worstOneWay(t *testing.T, s *Spots, places []Point) Point {
	t.Helper()
	n := s.walker.Nav()
	var best Point
	var reach *nav.Reach
	most, patches, cells := uint64(0), 0, 0
	// One gather a square: a slope of one-way cells is thousands of patches.
	gathered := make(map[[2]int32]bool)
	for _, place := range places {
		nearest := math.MaxFloat64
		var buf [block.MaxLayers]block.Cell
		gx, gy := engine.GeoX(int(place.X)), engine.GeoY(int(place.Y))
		for x := gx - 128; x <= gx+128; x += 2 {
			for y := gy - 128; y <= gy+128; y += 2 {
				for _, l := range n.Engine.AppendLayers(buf[:0], x, y) {
					at := Point{X: int32(engine.WorldX(x)), Y: int32(engine.WorldY(y)), Z: int32(l.Height)}
					cell, ok := s.walker.Plan().Locate(location.Location{X: int(at.X), Y: int(at.Y), Z: int(at.Z)})
					if !ok || int32(cell.Z) != at.Z {
						continue
					}
					m, err := n.Hier.Locate(cell, nil)
					if err != nil || m.Kind() != nav.OneWayOut {
						continue
					}
					cells++
					nearest = min(nearest, math.Sqrt(float64(horizontal2(at, place))))
					if k := [2]int32{at.X / 256, at.Y / 256}; gathered[k] {
						continue
					} else {
						gathered[k] = true
					}
					before := n.Hier.Stats()
					reach = n.Hier.ReachFrom(m, reach)
					after := n.Hier.Stats()
					if after.Searches > before.Searches {
						patches++
						if popped := after.Popped - before.Popped; popped > most {
							most, best = popped, at
							t.Logf("one-way-out ground %+v reaches %d SCCs", at, popped)
						}
					}
				}
			}
		}
		t.Logf("by %+v: nearest one-way-out cell at %.0f", place, nearest)
	}
	if most == 0 {
		t.Fatal("no one-way-out ground by the places")
	}
	t.Logf("%d one-way-out cells sampled, %d gathers; asking from %+v", cells, patches, best)
	return best
}
