package botclient

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/fatal10110/acis_golang/shared/geo"
	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang/shared/geo/reader"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// flatNavs holds FixtureFlatNav's builds, by their places.
var (
	flatNavsMu sync.Mutex
	flatNavs   = map[string]*Nav{}
)

// FixtureFlatNav is navigation over flat ground (height 0) on the map tiles
// of places, its hierarchy built around each of them: for a spec at real
// world coordinates. A build takes seconds under -race, so it is made once
// per test binary for each list of places, and the specs that ask for the
// same list (the escape and the supply trip's walk to Gludin, the switch
// specs' cases with their feature in the set and out of it) share it: a spec
// only reads it. A spec that has to write it builds its own.
func FixtureFlatNav(tb testing.TB, places ...Point) *Nav {
	tb.Helper()
	key := fmt.Sprint(places)
	flatNavsMu.Lock()
	defer flatNavsMu.Unlock()
	if flatNavs[key] == nil {
		flatNavs[key] = buildFlatNav(tb, places)
	}
	return flatNavs[key]
}

// buildFlatNav is one build of FixtureFlatNav. Its directory goes with the
// build, not with the test that made it: the graph maps the file, which stays
// mapped after the directory goes, for the specs after that test.
func buildFlatNav(tb testing.TB, places []Point) *Nav {
	tb.Helper()
	dir, err := os.MkdirTemp("", "botnav")
	if err != nil {
		tb.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path, err := (&geotest.Terrain{}).WriteL2OFF(dir)
	if err != nil {
		tb.Fatal(err)
	}
	decoded, _, err := reader.ReadL2OFF(path)
	if err != nil {
		tb.Fatal(err)
	}
	var stored bytes.Buffer
	if _, err := decoded.WriteTo(&stored); err != nil {
		tb.Fatal(err)
	}
	region, err := block.ParseRegion(stored.Bytes())
	if err != nil {
		tb.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		tb.Fatal(err)
	}
	// worldCell is the width of a geodata cell, and around the clusters built
	// about each place on each side: the cluster of the place and its eight
	// neighbours, 12000 world units across, more than a spec walks from a
	// place. A build takes time in the number of clusters, and with three
	// these builds were the longest part of the package's run under -race.
	const worldCell, around = 16, 1
	e := engine.New()
	tiles, keys := map[[2]int]bool{}, map[nav.ClusterKey]bool{}
	for _, p := range places {
		tile := [2]int{int(p.X-geo.WorldXMin)/geo.TileSize + geo.TileXMin, int(p.Y-geo.WorldYMin)/geo.TileSize + geo.TileYMin}
		if !tiles[tile] {
			tiles[tile] = true
			if err := e.SetRegion(tile[0], tile[1], region); err != nil {
				tb.Fatal(err)
			}
		}
		cx := int32(p.X-geo.WorldXMin) / worldCell / navTestCluster
		cy := int32(p.Y-geo.WorldYMin) / worldCell / navTestCluster
		for x := cx - around; x <= cx+around; x++ {
			for y := cy - around; y <= cy+around; y++ {
				keys[nav.ClusterKey{X: x, Y: y}] = true
			}
		}
	}
	clusters := make([]nav.ClusterKey, 0, len(keys))
	for k := range keys {
		clusters = append(clusters, k)
	}
	key := nav.NavKey{ClusterCells: navTestCluster}
	image, _, err := nav.Build(context.Background(), nav.BuildConfig{Engine: e, Clusters: clusters, ClusterCells: navTestCluster, Workers: 2, Key: key})
	if err != nil {
		tb.Fatal(err)
	}
	cache := filepath.Join(dir, "nav.bin")
	if err := nav.WriteNavCache(cache, image); err != nil {
		tb.Fatal(err)
	}
	g, err := nav.OpenNavCache(cache, key)
	if err != nil {
		tb.Fatal(err)
	}
	return &Nav{Engine: e, Hier: nav.NewHierarchy(g, e, nil, nav.DefaultMemberCacheBytes)}
}
