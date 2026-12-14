package datapack

import (
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/zone"
)

// TestZoneHoldsXY checks a zone's ground plan: Contains less the height
// band, the ring half-open on its high edges as the server's, a box with
// both edges in.
func TestZoneHoldsXY(t *testing.T) {
	nodes := []location.Point{{X: -10, Y: -10}, {X: 10, Y: -10}, {X: 10, Y: 10}, {X: -10, Y: 10}}
	polygon, err := zone.NewPolygon(nodes, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	cuboid, err := zone.NewCuboid(-10, 10, -10, 10, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	ring, err := NewZone(polygon)
	if err != nil {
		t.Fatal(err)
	}
	box, err := NewZone(cuboid)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		z    Zone
		x, y int32
		want bool
	}{
		{"ring inside", ring, 0, 0, true},
		{"ring low X edge", ring, -10, 0, true},
		{"ring high X edge", ring, 10, 0, false},
		{"ring outside", ring, 20, 0, false},
		{"box high corner", box, 10, 10, true},
		{"box past Y", box, 0, 11, false},
	}
	for _, tt := range tests {
		if got := tt.z.HoldsXY(tt.x, tt.y); got != tt.want {
			t.Errorf("%s: HoldsXY(%d, %d) = %v, want %v", tt.name, tt.x, tt.y, got, tt.want)
		}
		// Any height: the band does not count, where Contains drops it.
		if got := tt.z.HoldsXY(tt.x, tt.y); got != tt.z.Contains(tt.x, tt.y, 5) {
			t.Errorf("%s: HoldsXY %v, Contains at a height in the band %v", tt.name, got, !got)
		}
		if tt.want && tt.z.Contains(tt.x, tt.y, 500) {
			t.Errorf("%s: Contains above the band", tt.name)
		}
	}
}
