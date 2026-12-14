package datapack

import (
	"fmt"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/zone"
)

// Zones are the zones that decide where a character may fight, read from
// the datapack's zones directory, each kind in file order: the arenas
// (ArenaZone.xml), the peace zones (PeaceZone.xml), the towns
// (TownZone.xml), the Derby track (DerbyTrackZone.xml), the castle and clan
// hall battlefields (SiegeZone.xml) and the no-restart zones
// (NoRestartZone.xml).
type Zones struct {
	Arenas, Peace, Towns, DerbyTracks, Sieges, NoRestart []Zone
}

// Zone is one zone of Zones: the server's volume, its ground plan and the
// settings its kind has. Build one with NewZone.
type Zone struct {
	// Form is the server's volume, which decides what the zone holds.
	Form zone.Form
	// Ring is the ground plan's vertices, in order around it: a polygon's as
	// its file lists them, a box's four corners from the low one.
	Ring []location.Point
	// TownID, CastleID and Peaceful are a town's settings
	// (zone.TownSettings).
	TownID, CastleID int
	Peaceful         bool
	// ResidenceID is the castle or clan hall a siege zone is the battlefield
	// of, -1 for one tied to none (zone.ResidenceSettings): castle and hall
	// ids do not overlap.
	ResidenceID int
}

// NewZone is the zone over form, with no settings. It fails on a form with
// no vertex ring: a cylinder.
func NewZone(form zone.Form) (Zone, error) {
	ring, _, err := ground(form)
	if err != nil {
		return Zone{}, err
	}
	return Zone{Form: form, Ring: ring}, nil
}

// ground is the ground plan of form as a vertex ring, and whether it is a
// box. The shared form lists no vertices; its outline for a game master
// does (zone.Outline): a box's starts with the sides of its floor, a
// polygon's goes floor side, ceiling side and upright edge per vertex, a
// cylinder's is posts.
func ground(form zone.Form) (ring []location.Point, box bool, err error) {
	marks := zone.Outline(form)
	switch {
	case len(marks) < 2 || !marks[0].Line:
		return nil, false, fmt.Errorf("zone shape has no vertex ring, not modeled")
	case marks[1].Part == zone.MarkFloor:
		x1, x2, y1, y2 := form.Bounds()
		return []location.Point{{X: x1, Y: y1}, {X: x2, Y: y1}, {X: x2, Y: y2}, {X: x1, Y: y2}}, true, nil
	}
	for _, m := range marks {
		if m.Part == zone.MarkEdge {
			ring = append(ring, location.Point{X: m.X, Y: m.Y})
		}
	}
	return ring, false, nil
}

// MinZ is the zone's lower height bound.
func (z Zone) MinZ() int32 { return int32(z.Form.LowZ()) }

// MaxZ is the zone's upper height bound. A polygon keeps its bounds as
// written, so one with MinZ over MaxZ holds no point.
func (z Zone) MaxZ() int32 { return int32(z.Form.HighZ()) }

// Contains reports whether the point lies in the zone, as the server
// decides it.
func (z Zone) Contains(x, y, h int32) bool {
	return z.Form.Contains(int(x), int(y), int(h))
}

// HoldsXY reports whether the point's X and Y lie inside the zone's ground
// plan, whatever its height.
func (z Zone) HoldsXY(x, y int32) bool {
	// Every form of the shared model answers it (geometry.Territory).
	plan, ok := z.Form.(interface{ Contains2D(x, y int) bool })
	return ok && plan.Contains2D(int(x), int(y))
}

// FindZone returns the first of zones that contains the point.
func FindZone(zones []Zone, x, y, h int32) (Zone, bool) {
	for _, z := range zones {
		if z.Contains(x, y, h) {
			return z, true
		}
	}
	return Zone{}, false
}

// LoadZones reads the zones of Zones from dir, the datapack's zones
// directory, with the server's loader.
func LoadZones(dir string, opts ...sharedxml.Option) (Zones, error) {
	index, err := loadZoneIndex(dir, combatFiles, opts...)
	if err != nil {
		return Zones{}, err
	}
	return pvpZones(index)
}

// pvpZones are the zones of index that Zones holds. A shape with no vertex
// ring fails the load: a zone the bot cannot see would put it in a fight it
// did not choose.
func pvpZones(index *zone.Index) (Zones, error) {
	var zs Zones
	kinds := map[zone.Type]*[]Zone{
		zone.TypeArena:      &zs.Arenas,
		zone.TypePeace:      &zs.Peace,
		zone.TypeTown:       &zs.Towns,
		zone.TypeDerbyTrack: &zs.DerbyTracks,
		zone.TypeSiege:      &zs.Sieges,
		zone.TypeNoRestart:  &zs.NoRestart,
	}
	for _, d := range index.All() {
		dst := kinds[d.Type]
		if dst == nil {
			continue
		}
		z, err := NewZone(d.Form)
		if err != nil {
			return Zones{}, fmt.Errorf("datapack: %s %d: %w", d.Type, d.ID, err)
		}
		switch s := d.Settings.(type) {
		case zone.TownSettings:
			z.TownID, z.CastleID, z.Peaceful = s.TownID, s.CastleID, s.Peaceful
		case zone.ResidenceSettings:
			z.ResidenceID = s.ResidenceID
		}
		*dst = append(*dst, z)
	}
	return zs, nil
}
