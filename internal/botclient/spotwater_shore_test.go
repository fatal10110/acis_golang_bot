package botclient

import (
	"cmp"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// lakeSpot is a spot named name centred at (x, 500), in the lake (swimLake,
// X 5000..6000) or beside it, whose territory spans X x0..x1 and Y 300..700.
func lakeSpot(name string, x, x0, x1 int32) datapack.Spot {
	sp := testSpot(name, x, 500, 1, 5, 3)
	sp.Territory = &datapack.Territory{Name: name, Nodes: []datapack.Point{{X: x0, Y: 300}, {X: x1, Y: 300}, {X: x1, Y: 700}, {X: x0, Y: 700}}}
	return sp
}

// TestDrySpotsShore keeps a spot whose centre is in water as a shore spot
// (#1276) when a dry walkable cell of its territory lies within spotSnap of
// the centre and at least the dry share of the territory is dry, and drops it
// otherwise: a territory all in the lake, one mostly in it, one whose dry
// ground lies past spotSnap, and one without a territory polygon. The share
// is DefaultSpotDryShare (0.36, #1306) unless a row names its own: a
// territory about 0.43 dry is kept at 0.36 and dropped at 0.5, the old share.
func TestDrySpotsShore(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		spot   datapack.Spot
		share  float64 // the dry share asked for; 0 is DefaultSpotDryShare
		kept   bool
		shores int
	}{
		{"dry centre", lakeSpot("dry", 4500, 4100, 4900), 0, true, 0},
		{"mostly shore", lakeSpot("shore", 5100, 4300, 5200), 0, true, 1},
		{"half shore", lakeSpot("half", 5100, 4600, 5400), 0, true, 1},
		{"half shore at half", lakeSpot("half", 5100, 4600, 5400), 0.5, true, 1},
		{"between the shares, default", lakeSpot("between", 5100, 4700, 5400), 0, true, 1},
		{"between the shares, half", lakeSpot("between", 5100, 4700, 5400), 0.5, false, 0},
		{"between the shares, strict", lakeSpot("between", 5100, 4700, 5400), 0.6, false, 0},
		{"between the shares, lenient", lakeSpot("between", 5100, 4700, 5400), 0.25, true, 1},
		{"all in the lake", lakeSpot("lake", 5500, 5100, 5900), 0, false, 0},
		{"all in the lake, any share", lakeSpot("lake", 5500, 5100, 5900), 0.01, false, 0},
		{"mostly lake", lakeSpot("mostly lake", 5100, 4900, 5900), 0, false, 0},
		{"shore past the snap", lakeSpot("far shore", 5500, 4000, 5900), 0, false, 0},
		{"shore past the snap, any share", lakeSpot("far shore", 5500, 4000, 5900), 0.01, false, 0},
		{"no territory", testSpot("no territory", 5100, 500, 1, 5, 3), 0, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			share := cmp.Or(tc.share, DefaultSpotDryShare)
			got, dropped, shore := n.DrySpots([]datapack.Spot{tc.spot}, share)
			kept := slices.ContainsFunc(got, func(sp datapack.Spot) bool { return sp.Maker == tc.spot.Maker })
			if kept != tc.kept || dropped != len([]datapack.Spot{tc.spot})-len(got) || shore != tc.shores {
				t.Errorf("DrySpots(%s, %g) kept %v, dropped %d, shore %d; want kept %v, shore %d", tc.spot.Maker, share, kept, dropped, shore, tc.kept, tc.shores)
			}
		})
	}
}
