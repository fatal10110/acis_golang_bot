package nav

import (
	"fmt"
	"math"
	"os"
	"sort"
	"testing"

	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geodata"
)

// ownerDryShare is botclient.DefaultSpotDryShare (#1306); package nav cannot
// import botclient, so the value is repeated here.
const ownerDryShare = 0.36

// TestOwnerWetSpots measures the farming spots whose centre is on a wet cell
// (#275, #1276): for each, the depth of its centre's floor under the top of
// its water zone, the share of its territory on dry walkable ground, and the
// nearest dry walkable cell inside the territory. The spot registry keeps a
// spot as a shore spot when that cell lies within 400 units of the centre
// (botclient spotSnap) and at least ownerDryShare of its territory is dry
// (botclient.Nav.DrySpots, DefaultSpotDryShare; docs/navigation.md,
// "Swimming"). The share is logged to four places: the two-place shares in the
// docs (0.36 for the six t21_24_094xx) hide whether each reaches the default. It reads the
// owner's geodata, so it skips unless BOT_NAV_GEODATA, BOT_NAV_GEOENGINE,
// BOT_NAV_GEODATA_CACHE and BOT_NAV_DATAPACK (the xml directory) are set.
func TestOwnerWetSpots(t *testing.T) {
	env := func(k string) string {
		v := os.Getenv(k)
		if v == "" {
			t.Skipf("%s not set: the owner-geodata measurements run locally only", k)
		}
		return v
	}
	dir, props, cachePath, xmlDir := env("BOT_NAV_GEODATA"), env("BOT_NAV_GEOENGINE"), env("BOT_NAV_GEODATA_CACHE"), env("BOT_NAV_DATAPACK")
	settings, err := geodata.LoadSettings(props)
	if err != nil {
		t.Fatal(err)
	}
	c, err := geodata.Open(dir, settings.GeoType, settings.Regions, cachePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	dp, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	boxes := make([]WaterBox, len(dp.WaterZones))
	for i, z := range dp.WaterZones {
		boxes[i] = WaterBox{X1: int(z.X1), Y1: int(z.Y1), X2: int(z.X2), Y2: int(z.Y2), MinZ: int(z.MinZ), MaxZ: int(z.MaxZ)}
	}
	water := NewWater(boxes)
	p := Planner{Engine: c.Engine, Water: water, Lmax: testLmax, CollisionHeight: 23}
	const (
		snap = 400.0  // botclient spotSnap
		far  = 3000.0 // how far the nearest dry cell is looked for
		step = 64     // the territory sample's grid
	)
	type row struct {
		maker, region string
		depth         int
		dry, wet      int
		shore         float64
		npcs, lo, hi  int
	}
	var rows []row
	spots := dp.Spots()
	for _, sp := range spots {
		at := location.Location{X: int(sp.Center.X), Y: int(sp.Center.Y), Z: int(sp.Z)}
		cell, ok := p.Locate(at)
		if !ok || !water.wet(cell.X, cell.Y, cell.Z) {
			continue
		}
		r := row{maker: sp.Maker, region: fmt.Sprintf("%d_%d", (at.X>>15)+20, (at.Y>>15)+18), npcs: sp.MaximumNPCs, lo: sp.MinLevel, hi: sp.MaxLevel, shore: math.Inf(1)}
		for _, b := range boxes {
			if at.X >= b.X1 && at.X <= b.X2 && at.Y >= b.Y1 && at.Y <= b.Y2 && int(cell.Z) >= b.MinZ && int(cell.Z) <= b.MaxZ {
				r.depth = max(r.depth, b.MaxZ-int(cell.Z))
			}
		}
		inside := func(x, y int) bool {
			return sp.Territory == nil || sp.Territory.Contains(datapack.Point{X: int32(x), Y: int32(y)})
		}
		if got, ok := p.NearestWalkableFunc(at, far, func(c Cell) bool { return inside(cellWorld(c)) }); ok {
			x, y := cellWorld(got)
			r.shore = math.Hypot(float64(x-at.X), float64(y-at.Y))
		}
		if t := sp.Territory; t != nil && len(t.Nodes) > 2 {
			x0, y0, x1, y1 := t.Nodes[0].X, t.Nodes[0].Y, t.Nodes[0].X, t.Nodes[0].Y
			for _, n := range t.Nodes {
				x0, y0, x1, y1 = min(x0, n.X), min(y0, n.Y), max(x1, n.X), max(y1, n.Y)
			}
			r.dry, r.wet = p.GroundShare(int(x0), int(y0), int(x1), int(y1), int(sp.Territory.MinZ), int(sp.Territory.MaxZ), step, inside)
		}
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].shore < rows[j].shore })
	near, kept, byRegion := 0, 0, map[string][2]int{}
	depths := map[string]int{}
	for _, r := range rows {
		share := 0.0
		if n := r.dry + r.wet; n > 0 {
			share = float64(r.dry) / float64(n)
		}
		k := byRegion[r.region]
		k[1]++
		if r.shore <= snap {
			near++
			if share >= ownerDryShare {
				kept++
				k[0]++
			}
		}
		byRegion[r.region] = k
		switch {
		case r.depth <= 100:
			depths["0-100"]++
		case r.depth <= 300:
			depths["101-300"]++
		case r.depth <= 800:
			depths["301-800"]++
		default:
			depths[">800"]++
		}
		t.Logf("wet spot %-32s region %s lvl %d-%d npcs %d depth %d shore %.0f dry share %.4f (dry %d wet %d)",
			r.maker, r.region, r.lo, r.hi, r.npcs, r.depth, r.shore, share, r.dry, r.wet)
	}
	t.Logf("wet spot centres %d of %d; dry walkable cell in the territory within %.0f of the centre %d; shore spots kept %d; by region (kept, wet) %v; centre depth under the zone top %v",
		len(rows), len(spots), snap, near, kept, byRegion, depths)
}

// cellWorld is the world X and Y of cell c's centre.
func cellWorld(c Cell) (int, int) {
	return engine.WorldX(c.X), engine.WorldY(c.Y)
}
