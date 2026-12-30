package spots

import (
	"fmt"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// greyPacks are packs on the walk east from the bot, of the given aggressive monsters each
// and aggro level, their sum what a walk past them weighs (spotPack).
func greyPacks(z int32, level int, sizes ...int) []datapack.Spot {
	var spots []datapack.Spot
	for k, n := range sizes {
		spots = append(spots, packSpot(fmt.Sprintf("grey%d", k), 2600+int32(k)*150, 2000, n, level, z))
	}
	return spots
}

// TestRouteHeavyWalk holds the walk past packs of every level (#1689): a bot of level 20
// refuses one whose packs sum past routeHeavy, the ones too far under it for near and pack
// counted too.
func TestRouteHeavyWalk(t *testing.T) {
	const under, half = 20 - routeReadBelow - 1, routeHeavy / 2
	near, far := spotXY("near", 4500, 2000), spotXY("far", 1000, 6500)
	for _, tt := range []struct {
		name  string
		spots func(z int32) []datapack.Spot
		farms string
		lines []string // the answers about near
		mass  string   // near's first line's
	}{
		{"past the sum is refused", func(z int32) []datapack.Spot {
			return append([]datapack.Spot{near, far}, greyPacks(z, under, half, half+1)...)
		}, "far", []string{"refused crowded"}, " near=0 pack=0 mass=81 "},
		{"at the sum is kept", func(z int32) []datapack.Spot {
			return append([]datapack.Spot{near, far}, greyPacks(z, under, half, half)...)
		}, "near", []string{"kept"}, " near=0 pack=0 mass=80 "},
		{"packs of every level add up", func(z int32) []datapack.Spot {
			return append([]datapack.Spot{near, far, packSpot("own", 2900, 2000, half+1, 20, z)}, greyPacks(z, under, half)...)
		}, "far", []string{"refused crowded"}, " near=1 pack=41 mass=81 "},
		{"a pack at the walk's end does not count", func(z int32) []datapack.Spot {
			return []datapack.Spot{near, far, packSpot("start", 1500, 2000, routeHeavy+1, under, z)}
		}, "near", []string{"kept"}, " near=0 pack=0 mass=0 "},
		{"the only spot is taken", func(z int32) []datapack.Spot {
			return append([]datapack.Spot{near}, greyPacks(z, under, half, half+1)...)
		}, "near", []string{"refused crowded", "yielded crowded"}, " mass=81 "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, buf := crowdRig(t, tt.spots)
			s.pickSpot(at(0))
			f := s.Farm()
			if !f.Held || s.spotAt(f.Spot).Maker != tt.farms {
				t.Fatalf("farms %+v, want %s:\n%s", f, tt.farms, buf)
			}
			if got := lineOf(buf, "near"); strings.Join(got, ", ") != strings.Join(tt.lines, ", ") {
				t.Errorf("lines of near = %q, want %q:\n%s", got, tt.lines, buf)
			}
			if first, _, _ := strings.Cut(buf.String(), "\n"); !strings.Contains(first, "maker=near ") || !strings.Contains(first, tt.mass) {
				t.Errorf("first line %q, want near's with %q", first, tt.mass)
			}
		})
	}
}
