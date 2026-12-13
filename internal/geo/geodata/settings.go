package geodata

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang_bot/internal/geo/config"
)

// Settings is what a copy of the server's geoengine.properties gives the
// bot: the region list, the region file format, and the engine options
// (MaxObstacleHeight and PartOfCharacterHeight, used by CanSee).
type Settings struct {
	GeoType GeoType
	Regions []Region
	Options engine.Options
}

// ListedRegions returns the region tiles geoengine.properties enables, in tile
// order: every in-range tile whose exact "X_Y" key is present, whatever its
// value; a commented-out "#X_Y" line is no key and leaves the tile unlisted.
func ListedRegions(props *config.Properties) []Region {
	if props == nil {
		return nil
	}
	var regions []Region
	for x := engine.TileXMin; x <= engine.TileXMax; x++ {
		for y := engine.TileYMin; y <= engine.TileYMax; y++ {
			if _, ok := props.Lookup(fmt.Sprintf("%d_%d", x, y)); ok {
				regions = append(regions, Region{X: x, Y: y})
			}
		}
	}
	return regions
}

// LoadSettings reads the geoengine.properties file at path as the server
// does: the regions by ListedRegions, GeoDataType defaulting to L2OFF.
func LoadSettings(path string) (Settings, error) {
	props, err := config.LoadFile(path)
	if err != nil {
		return Settings{}, err
	}
	opts, err := engineOptions(props)
	if err != nil {
		return Settings{}, fmt.Errorf("geodata: %s: %w", path, err)
	}
	s := Settings{
		GeoType: GeoType(props.String("GeoDataType", string(L2OFF))),
		Regions: ListedRegions(props),
		Options: opts,
	}
	if !s.GeoType.Valid() {
		return Settings{}, fmt.Errorf("geodata: %s: unknown GeoDataType %q", path, s.GeoType)
	}
	return s, nil
}

// RegionListHash is a short hash of the region list, in its tile order, to
// compare the regions a bot loads with the ones the server lists.
func RegionListHash(regions []Region) string {
	h := sha256.New()
	for _, r := range regions {
		fmt.Fprintf(h, "%d_%d\n", r.X, r.Y)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// engineOptions reads the engine options of geoengine.properties over the
// shipped defaults, as the server's geoconfig does: the shared engine takes
// the option struct and leaves the properties file to its caller.
func engineOptions(props *config.Properties) (engine.Options, error) {
	options := engine.DefaultOptions()
	var err error
	if options.MaxObstacleHeight, err = props.Int("MaxObstacleHeight", options.MaxObstacleHeight); err != nil {
		return engine.Options{}, err
	}
	if options.PartOfCharacterHeight, err = props.Int("PartOfCharacterHeight", options.PartOfCharacterHeight); err != nil {
		return engine.Options{}, err
	}
	return options, nil
}
