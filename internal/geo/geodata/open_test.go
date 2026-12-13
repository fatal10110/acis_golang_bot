package geodata

import (
	"encoding/binary"
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	sharedgeodata "github.com/fatal10110/acis_golang/shared/geo/geodata"
)

// writeMixedL2OFF writes a full-size L2OFF region whose blocks cycle through
// flat, complex and multilayer layouts.
func writeMixedL2OFF(t *testing.T, dir string, r Region) {
	t.Helper()
	rng := rand.New(rand.NewPCG(uint64(r.X), uint64(r.Y)))
	buf := make([]byte, 18, 18+block.RegionBlockCount*64)
	u16 := func(v uint16) { buf = binary.LittleEndian.AppendUint16(buf, v) }
	for i := range block.RegionBlockCount {
		switch i % 3 {
		case 0:
			u16(0x0000)
			u16(0)
			u16(0)
		case 1:
			u16(0x0040)
			for range block.CellCount {
				u16(uint16(rng.Uint32()))
			}
		default:
			u16(0x0001)
			for range block.CellCount {
				n := 1 + rng.IntN(3)
				u16(uint16(n))
				for range n {
					u16(uint16(rng.Uint32()))
				}
			}
		}
	}
	if err := os.WriteFile(sharedgeodata.RegionPath(dir, L2OFF, r.X, r.Y), buf, 0o600); err != nil {
		t.Fatal(err)
	}
}

// packFixture writes n regions into a temp dir, packs them, and returns the
// dir, the region list and the cache path.
func packFixture(t *testing.T, n int) (string, []Region, string) {
	t.Helper()
	dir := t.TempDir()
	var regions []Region
	for i := range n {
		r := Region{X: 16 + i, Y: 10}
		writeMixedL2OFF(t, dir, r)
		regions = append(regions, r)
	}
	cachePath := filepath.Join(dir, "geodata.cache")
	if _, err := sharedgeodata.WriteCache(cachePath, dir, L2OFF, regions, nil); err != nil {
		t.Fatalf("WriteCache(): %v", err)
	}
	return dir, regions, cachePath
}

// TestOpenRefusalNamesGeopack pins D13 and what the bot adds to the shared
// loader: a cache it cannot use as it stands is an error telling to run bots
// geopack, keeping the shared error.
func TestOpenRefusalNamesGeopack(t *testing.T) {
	tests := []struct {
		name  string
		spoil func(t *testing.T, dir string, regions []Region, cachePath string) string
		is    error
		want  string
	}{
		{"missing cache", func(_ *testing.T, dir string, _ []Region, _ string) string {
			return filepath.Join(dir, "absent.cache")
		}, os.ErrNotExist, "absent.cache"},
		{"stale source", func(t *testing.T, dir string, regions []Region, cachePath string) string {
			later := time.Now().Add(time.Hour)
			if err := os.Chtimes(sharedgeodata.RegionPath(dir, L2OFF, regions[0].X, regions[0].Y), later, later); err != nil {
				t.Fatal(err)
			}
			return cachePath
		}, nil, "source file changed"},
		{"missing region file", func(t *testing.T, dir string, regions []Region, cachePath string) string {
			if err := os.Remove(sharedgeodata.RegionPath(dir, L2OFF, regions[0].X, regions[0].Y)); err != nil {
				t.Fatal(err)
			}
			return cachePath
		}, os.ErrNotExist, "listed region file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, regions, cachePath := packFixture(t, 1)
			cachePath = tt.spoil(t, dir, regions, cachePath)
			c, err := Open(dir, L2OFF, regions, cachePath)
			if err == nil {
				c.Close()
				t.Fatal("Open() error = nil, want an error")
			}
			if tt.is != nil && !errors.Is(err, tt.is) {
				t.Errorf("Open() error = %v, want it to wrap %v", err, tt.is)
			}
			for _, want := range []string{tt.want, "run `bots geopack`"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Open() error = %v, want it to mention %q", err, want)
				}
			}
		})
	}
}

// TestOpenGrowsTheHeapByLittle pins that opening a cache keeps the cell data
// off the Go heap: the heap grows by far less than the file's size.
func TestOpenGrowsTheHeapByLittle(t *testing.T) {
	dir, regions, cachePath := packFixture(t, 3)
	info, err := os.Stat(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	const bound = 256 << 10
	if info.Size() < 4*bound {
		t.Fatalf("fixture cache is %d bytes, too small to tell a copy from a view", info.Size())
	}

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	c, err := Open(dir, L2OFF, regions, cachePath)
	if err != nil {
		t.Fatalf("Open(): %v", err)
	}
	defer c.Close()
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(c)

	if grown := int64(after.HeapAlloc) - int64(before.HeapAlloc); grown > bound {
		t.Errorf("Open() grew HeapAlloc by %d bytes for a %d-byte cache, want at most %d", grown, info.Size(), bound)
	}
}
