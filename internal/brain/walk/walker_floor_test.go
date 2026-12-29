package walk

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// floorNav is a deck at 256 over the cells 80..110 by 100..150 with a ramp up its
// east side, a deck at 48, within a step, over the cells 150..160, and one at 96
// over the cells 170..180.
func floorNav(t *testing.T) *Walker {
	t.Helper()
	terrain := (&geotest.Terrain{}).AddDeck(80, 100, 110, 150, 256).AddDeck(150, 100, 160, 150, 48).AddDeck(170, 100, 180, 150, 96)
	for i := range 15 {
		terrain.Raise(111+i, 118, 111+i, 132, int16(256-16*(i+1)))
	}
	n, err := buildTestNav(terrain, navWindow(0, 0, 3, 1))
	if err != nil {
		t.Fatal(err)
	}
	r, _, _ := newRig(t, n, Point{X: 1520, Y: 2000})
	return r.walk
}

// TestOtherFloor: another floor is another layer toward the other height, not a
// height alone (#1672).
func TestOtherFloor(t *testing.T) {
	w := floorNav(t)
	for _, tc := range []struct {
		name     string
		at, from Point
		want     bool
	}{
		{"on the deck, from under it", Point{X: 1520, Y: 2000, Z: 256}, Point{X: 1520, Y: 2000}, true},
		{"under the deck, from on it", Point{X: 1520, Y: 2000}, Point{X: 1520, Y: 2000, Z: 256}, true},
		{"on the deck, from beside and below", Point{X: 1304, Y: 2000, Z: 256}, Point{X: 1100, Y: 2000}, true},
		{"beside and below, from on the deck", Point{X: 1100, Y: 2000}, Point{X: 1304, Y: 2000, Z: 256}, true},
		{"the same floor", Point{X: 1520, Y: 2000, Z: 256}, Point{X: 1400, Y: 2000, Z: 256}, false},
		{"open ground, far above", Point{X: 800, Y: 2000}, Point{X: 900, Y: 2000, Z: 400}, false},
		{"a ramp, far below", Point{X: 1896, Y: 2000, Z: 144}, Point{X: 2100, Y: 2000}, false},
		{"layers within a step", Point{X: 2480, Y: 2000}, Point{X: 2480, Y: 2000, Z: 200}, false},
		{"heights within openClear", Point{X: 2800, Y: 2000, Z: 96}, Point{X: 2800, Y: 2000, Z: 40}, false},
		{"a low deck, from under it", Point{X: 2800, Y: 2000, Z: 96}, Point{X: 2800, Y: 2000}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := w.OtherFloor(tc.at, tc.from); got != tc.want {
				t.Errorf("OtherFloor(%v, %v) = %v, want %v", tc.at, tc.from, got, tc.want)
			}
		})
	}
}

// TestFollowDestinationOnAnotherFloor: a follow walk toward a place over the one
// it walked to, or over the bot, starts afresh and has not arrived; a walk to a
// fixed place is judged on the map, as before.
func TestFollowDestinationOnAnotherFloor(t *testing.T) {
	low, high := Point{X: 1520, Y: 2000}, Point{X: 1520, Y: 2000, Z: 256}
	for _, tc := range []struct {
		name    string
		purpose Purpose
		status  Status
		dest    Point
	}{
		{"a follow", Follow, Walking, high},
		{"a follow of a leader standing", FollowStill, Walking, high},
		{"a fixed place", Place, Arrived, low},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := floorNav(t)
			if _, st := w.GoTo(low, 50, tc.purpose, t0); st != Arrived {
				t.Fatalf("at the destination: %v", st)
			}
			if _, st := w.GoTo(high, 50, tc.purpose, t0); st != tc.status || w.Dest() != tc.dest {
				t.Errorf("toward the place above: %v to %v, want %v to %v", st, w.Dest(), tc.status, tc.dest)
			}
		})
	}
	// A new walk to a place right over the bot has not arrived either.
	for _, tc := range []struct {
		purpose Purpose
		status  Status
	}{{Follow, Walking}, {Place, Arrived}} {
		if _, st := floorNav(t).GoTo(high, 50, tc.purpose, t0); st != tc.status {
			t.Errorf("purpose %v under the destination: %v, want %v", tc.purpose, st, tc.status)
		}
	}
}

// TestOtherFloorWithoutGeodata: with no geodata there is one floor.
func TestOtherFloorWithoutGeodata(t *testing.T) {
	r, _, _ := newRig(t, nil, Point{})
	if r.walk.OtherFloor(Point{Z: 500}, Point{}) {
		t.Error("another floor with no geodata")
	}
}
