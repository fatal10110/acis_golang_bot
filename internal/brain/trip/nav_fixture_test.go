package trip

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

// The navigation the trip search tests walk on: open flat ground east and south
// of the world origin (the fixture region's north-west corner), split by a wall
// along region-local columns 512-515 that runs the whole region, so world X
// 0-8191 and 8256-16383 (Y 0-8191) are two abstract SCCs no walk joins
// (synthetic geodata, never real); a copy of the spots package's fixture, which
// is a copy of botclient's.
var (
	splitOnce   sync.Once
	splitShared *botclient.Nav
	splitErr    error
)

// splitNav is the split navigation, built once per test binary.
func splitNav(tb testing.TB) *botclient.Nav {
	tb.Helper()
	splitOnce.Do(func() {
		splitShared, splitErr = buildTestNav(wallTerrain(), navWindow(0, 0, 3, 1), nav.DefaultMemberCacheBytes)
	})
	if splitErr != nil {
		tb.Fatal(splitErr)
	}
	return splitShared
}

// wallTerrain is the terrain of splitNav.
func wallTerrain() *geotest.Terrain {
	return (&geotest.Terrain{}).Raise(512, 0, 515, block.RegionBlocksY*block.CellsY-1, geotest.Wall)
}

// buildTestNav is the navigation over terrain t, its hierarchy built over the
// clusters keys, with no water and no covered-ground cost, its cluster result
// LRU bounded by cacheBytes.
func buildTestNav(t *geotest.Terrain, keys []nav.ClusterKey, cacheBytes int64) (*botclient.Nav, error) {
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
	key := nav.NavKey{ClusterCells: navTestCluster}
	image, _, err := nav.Build(context.Background(), nav.BuildConfig{Engine: e, Clusters: keys, ClusterCells: navTestCluster, Workers: 2, Key: key})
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
	return &botclient.Nav{Engine: e, Hier: nav.NewHierarchy(g, e, nil, cacheBytes)}, nil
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
