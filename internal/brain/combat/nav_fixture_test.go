package combat

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang/shared/geo/reader"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// The navigation the combat tests walk on (a copy of walk's fixture): the geotest fixture scenes
// (synthetic regions, never real geodata), with a nav hierarchy built over
// the clusters holding the corridor, the U, the ledge, the pit, the bridge
// and the pocket at the default cluster side, where each scene lies inside
// one cluster, as the nav package's own tests build it, and over the open
// ground along the X axis east of the world origin (the fixture region's
// north-west corner), where the consumer tests stand.
var (
	navOnce   sync.Once
	navShared *botclient.Nav
	navErr    error
)

// testNav is the shared synthetic navigation, built once per test binary.
func testNav(tb testing.TB) *botclient.Nav {
	tb.Helper()
	navOnce.Do(func() {
		// Row 0 holds the open flat ground along the X axis from the world
		// origin, where the consumer tests put their NPCs (testNav); row 1 the
		// scenes.
		navShared, navErr = buildTestNav(geotest.Scenes(), append(navWindow(0, 0, 1, 0), navWindow(1, 1, 6, 1)...))
	})
	if navErr != nil {
		tb.Fatal(navErr)
	}
	return navShared
}

// buildTestNav is the navigation over terrain t, its hierarchy built over
// the clusters keys, with no water and no covered-ground cost.
func buildTestNav(t *geotest.Terrain, keys []nav.ClusterKey) (*botclient.Nav, error) {
	return buildTestNavWater(t, keys, nil)
}

// buildTestNavWater is buildTestNav over the water zones water (nil for none).
func buildTestNavWater(t *geotest.Terrain, keys []nav.ClusterKey, water *nav.Water) (*botclient.Nav, error) {
	dir, err := os.MkdirTemp("", "botnav")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path, err := t.WriteL2OFF(dir)
	if err != nil {
		return nil, err
	}
	decoded, _, err := reader.ReadL2OFF(path)
	if err != nil {
		return nil, err
	}
	var stored bytes.Buffer
	if _, err := decoded.WriteTo(&stored); err != nil {
		return nil, err
	}
	region, err := block.ParseRegion(stored.Bytes())
	if err != nil {
		return nil, err
	}
	e := engine.New()
	if err := e.SetRegion(geotest.RegionX, geotest.RegionY, region); err != nil {
		return nil, err
	}
	key := nav.NavKey{ClusterCells: navTestCluster, WaterHash: water.Hash()}
	image, _, err := nav.Build(context.Background(), nav.BuildConfig{Engine: e, Water: water, Clusters: keys, ClusterCells: navTestCluster, Workers: 2, Key: key})
	if err != nil {
		return nil, err
	}
	cache := filepath.Join(dir, "nav.bin")
	if err := nav.WriteNavCache(cache, image); err != nil {
		return nil, err
	}
	// The graph maps the file; it stays mapped after the directory goes.
	g, err := nav.OpenNavCache(cache, key)
	if err != nil {
		return nil, err
	}
	return &botclient.Nav{Engine: e, Hier: nav.NewHierarchy(g, e, water, nav.DefaultMemberCacheBytes), Water: water}, nil
}

const navTestCluster = nav.DefaultClusterCells

// navWindow lists the clusters of region-local cluster columns cx0..cx1 and
// rows cy0..cy1 of the fixture region.
func navWindow(cx0, cy0, cx1, cy1 int) []nav.ClusterKey {
	cells := block.RegionBlocksX * block.CellsX
	ox, oy := (geotest.RegionX-engine.TileXMin)*cells, (geotest.RegionY-engine.TileYMin)*cells
	var keys []nav.ClusterKey
	for y := cy0; y <= cy1; y++ {
		for x := cx0; x <= cx1; x++ {
			keys = append(keys, nav.ClusterKey{X: int32(ox/navTestCluster + x), Y: int32(oy/navTestCluster + y)})
		}
	}
	return keys
}

// scenePoint is fixture spot p as a world point, moved by dx, dy cells.
func scenePoint(p geotest.Point, dx, dy int) botclient.Point {
	x, y, z := p.World()
	return botclient.Point{X: int32(x + dx*16), Y: int32(y + dy*16), Z: int32(z)}
}

// lake is the water east of the open ground along the X axis, where the wet
// chase and the step into water are tried.
var lake = nav.WaterBox{X1: 5000, Y1: -100, X2: 6000, Y2: 5000, MinZ: -50, MaxZ: 50}

var (
	lakeOnce sync.Once
	lakeNav  *botclient.Nav
	lakeErr  error
)

// testNavLake is the synthetic navigation with the lake, built once per test
// binary.
func testNavLake(tb testing.TB) *botclient.Nav {
	tb.Helper()
	lakeOnce.Do(func() {
		lakeNav, lakeErr = buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{lake}))
	})
	if lakeErr != nil {
		tb.Fatal(lakeErr)
	}
	return lakeNav
}
