package spots

import (
	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/model/location"
)

// cellSize is a navigation cell's side in world units (navDistance counts in
// tenths of one).
const cellSize = block.CellSize

// fromLoc is the point of a location.
func fromLoc(l location.Location) Point { return Point{X: int32(l.X), Y: int32(l.Y), Z: int32(l.Z)} }

// horizontal2 is the squared distance on the X/Y plane between a and b.
func horizontal2(a, b Point) int64 {
	dx, dy := int64(a.X)-int64(b.X), int64(a.Y)-int64(b.Y)
	return dx*dx + dy*dy
}
