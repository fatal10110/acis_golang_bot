package geodata

import (
	"fmt"

	"github.com/fatal10110/acis_golang/shared/geo/engine"
	sharedgeodata "github.com/fatal10110/acis_golang/shared/geo/geodata"
)

// The geodata format, the region names and the open cache are the shared
// loader's own.
type (
	GeoType = sharedgeodata.GeoType
	Region  = sharedgeodata.Region
	Cache   = sharedgeodata.Cache
)

// The geodata region-file formats.
const (
	L2OFF = sharedgeodata.L2OFF
	L2J   = sharedgeodata.L2J
)

// Open maps the geodata cache file at cachePath, built by `bots geopack` (or
// the server's geopack) from the listed region files in dir, through the
// shared loader's OpenCache: it never writes or decodes anything, so a
// missing listed region file, or a missing, stale or corrupt cache, is an
// error, and the fix is to run `bots geopack`.
func Open(dir string, geoType GeoType, regions []Region, cachePath string, options ...engine.Options) (*Cache, error) {
	c, err := sharedgeodata.OpenCache(dir, geoType, regions, cachePath, options...)
	if err != nil {
		return nil, fmt.Errorf("open geodata cache: %w; run `bots geopack`", err)
	}
	return c, nil
}
