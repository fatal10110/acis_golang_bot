package datapack

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/zone"
)

// WaterZone is one water zone: the box, bounds inclusive, inside which the
// server switches a player to swim moves.
type WaterZone struct {
	X1, Y1     int32 // the low corner
	X2, Y2     int32 // the high corner
	MinZ, MaxZ int32
}

// waterFile and combatFiles are the zone files bots read, by the type each
// file's name declares.
const waterFile = zone.TypeWater

var combatFiles = []zone.Type{
	zone.TypeArena, zone.TypePeace, zone.TypeTown, zone.TypeDerbyTrack, zone.TypeSiege, zone.TypeNoRestart,
}

// loadZoneIndex reads every zone file of dir with the server's loader, after
// checking the files of need are there. The server takes an absent file for
// no zones of its type; a bot that cannot see a zone swims into water or
// walks into a fight it did not choose, so it fails instead.
func loadZoneIndex(dir string, need []zone.Type, opts ...sharedxml.Option) (*zone.Index, error) {
	for _, typ := range need {
		if _, err := os.Stat(filepath.Join(dir, typ.String()+".xml")); err != nil {
			return nil, fmt.Errorf("datapack: %w", err)
		}
	}
	index, err := sharedxml.LoadZones(dir, opts...)
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	return index, nil
}

// LoadWaterZones reads the water zones of dir, the datapack's zones
// directory, in file order, with the server's loader. A name the loader does
// not read in the water file fails the load (UnknownNames); the other zone
// files are read too, but no zones are taken from them here.
func LoadWaterZones(dir string) ([]WaterZone, error) {
	var problems []sharedxml.Problem
	index, err := loadZoneIndex(dir, []zone.Type{waterFile}, sharedxml.OnProblem(func(p sharedxml.Problem) {
		if filepath.Base(p.File) == waterFile.String()+".xml" {
			problems = append(problems, p)
		}
	}))
	if unknown := UnknownNames(problems); unknown != nil {
		return nil, errors.Join(err, unknown)
	}
	if err != nil {
		return nil, err
	}
	return waterZones(index)
}

// waterZones are the water boxes of index. The planner models a water zone
// as a box, the one shape the shipped file uses; any other shape fails the
// load: a water zone the planner cannot see would let a route into water.
func waterZones(index *zone.Index) ([]WaterZone, error) {
	var out []WaterZone
	for _, d := range index.All() {
		if d.Type != zone.TypeWater {
			continue
		}
		_, box, err := ground(d.Form)
		if err == nil && !box {
			err = fmt.Errorf("a water zone that is no cuboid is not modeled")
		}
		if err != nil {
			return nil, fmt.Errorf("datapack: %s %d: %w", d.Type, d.ID, err)
		}
		x1, x2, y1, y2 := d.Form.Bounds()
		out = append(out, WaterZone{
			X1: int32(x1), Y1: int32(y1), X2: int32(x2), Y2: int32(y2),
			MinZ: int32(d.Form.LowZ()), MaxZ: int32(d.Form.HighZ()),
		})
	}
	return out, nil
}
