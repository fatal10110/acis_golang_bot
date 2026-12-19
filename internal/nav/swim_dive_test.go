package nav

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// TestSwimmerDiveIsNoDrop pins the swim step of #1318: the server skips its
// fall check for a swimmer (CheckFall with !liveSwimming), so a swimming
// planner's step down out of a wet cell costs no dropCost however far it
// goes, while the same step from dry ground, or by a planner that cannot
// swim, still weighs the fall (#514).
func TestSwimmerDiveIsNoDrop(t *testing.T) {
	ledge := geotest.Point{CellX: 800, CellY: 285, Z: geotest.Plateau}
	below := geotest.Point{CellX: 799, CellY: 285}
	fx, fy := cellOf(at(ledge, 0, 0, 0))
	tx, ty := cellOf(at(below, 0, 0, 0))
	from, to := Cell{X: fx, Y: fy, Z: int16(ledge.Z)}, Cell{X: tx, Y: ty, Z: int16(below.Z)}
	if dropCost(from.Z, to.Z) == 0 {
		t.Fatalf("the ledge's step %v -> %v is no drop", from, to)
	}
	// The zone holds the ledge's cell and the floor below it, or the ledge's
	// cell only.
	wet := NewWater([]WaterBox{lake(799, 285, 800, 285, -10, geotest.Plateau+10)})
	ledgeOnly := NewWater([]WaterBox{lake(800, 285, 800, 285, geotest.Plateau-10, geotest.Plateau+10)})
	step := func(water *Water, swim float64) int32 {
		p := testPlanner(t)
		p.Water, p.Swim = water, swim
		for _, n := range p.neighbours(nil, from) {
			if n.cell == to {
				return n.cost
			}
		}
		t.Fatalf("no edge %v -> %v", from, to)
		return 0
	}
	base := int32(costCardinal + costClearance)
	for _, tc := range []struct {
		name  string
		water *Water
		swim  float64
		want  int32
	}{
		{"no water", nil, 0, base + dropCost(from.Z, to.Z)},
		{"a breath but no water", nil, 1000, base + dropCost(from.Z, to.Z)},
		{"swims, ledge dry", NewWater([]WaterBox{lake(700, 285, 700, 285, -10, 10)}), 1000, base + dropCost(from.Z, to.Z)},
		{"swims out of the zone's floor", ledgeOnly, 1000, base + dropCost(from.Z, to.Z)},
		{"dives between wet cells", wet, 1000, base * swimCost},
	} {
		if got := step(tc.water, tc.swim); got != tc.want {
			t.Errorf("%s: step cost %d, want %d", tc.name, got, tc.want)
		}
	}
}
