package botclient

import (
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/zone"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// cuboidZone is a box zone of x, y and height bounds.
func cuboidZone(x0, x1, y0, y1, minZ, maxZ int32) datapack.Zone {
	return zoneOver(zone.NewCuboid(int(x0), int(x1), int(y0), int(y1), int(minZ), int(maxZ)))
}

// polygonZone is a polygon zone over the vertices ring between two heights.
func polygonZone(minZ, maxZ int32, ring ...Point) datapack.Zone {
	nodes := make([]location.Point, len(ring))
	for i, p := range ring {
		nodes[i] = location.Point{X: int(p.X), Y: int(p.Y)}
	}
	return zoneOver(zone.NewPolygon(nodes, int(minZ), int(maxZ)))
}

func zoneOver(form zone.Form, err error) datapack.Zone {
	if err != nil {
		panic(err)
	}
	z, err := datapack.NewZone(form)
	if err != nil {
		panic(err)
	}
	return z
}
