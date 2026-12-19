package botclient

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// bandSpot is lakeSpot with the territory's spawn band minZ..maxZ and the
// centre's height in its middle, as the datapack builds a spot (Z).
func bandSpot(name string, x, x0, x1 int32, minZ, maxZ int32) datapack.Spot {
	sp := lakeSpot(name, x, x0, x1)
	sp.Territory.MinZ, sp.Territory.MaxZ = minZ, maxZ
	sp.Z = minZ + (maxZ-minZ)/2
	return sp
}

// TestDrySpotsShoreBand keeps a shore spot only on the dry ground of its
// territory's height band (#1306): the server draws a spawn at the geodata
// height nearest the middle of the band and again when it lies outside it, so
// ground off the band holds no monster. The lake's shore lies at height 0: a
// band holding 0 keeps the spot, one over it (the t21_24_094xx's mountain tops
// over their sea floor) drops it at any share, and the verdict says why.
func TestDrySpotsShoreBand(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name         string
		spot         datapack.Spot
		share        float64
		kept         bool
		reason       string
		dryLow, high int
	}{
		{"band holds the shore", bandSpot("shore", 5100, 4300, 5200, -40, 40), 0.36, true, "", 0, 0},
		{"band at the shore", bandSpot("shore", 5100, 4300, 5200, 0, 0), 0.36, true, "", 0, 0},
		{"band over the shore", bandSpot("high", 5100, 4300, 5200, 500, 1000), 0.01, false, "no dry ground on its height band within reach of its centre", 0, 0},
		{"band just over the shore", bandSpot("high", 5100, 4300, 5200, 1, 50), 0.01, false, "no dry ground on its height band within reach of its centre", 0, 0},
		{"band under the shore", bandSpot("deep", 5100, 4300, 5200, -1000, -500), 0.01, false, "no dry ground on its height band within reach of its centre", 0, 0},
		{"band holds the shore, too little dry", bandSpot("between", 5100, 4700, 5400, -40, 40), 0.5, false, "too little of its ground on its height band is dry", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spots := []datapack.Spot{tc.spot}
			got, _, shore := n.DrySpots(spots, tc.share)
			if kept := slices.ContainsFunc(got, func(sp datapack.Spot) bool { return sp.Maker == tc.spot.Maker }); kept != tc.kept || (shore == 1) != tc.kept {
				t.Errorf("DrySpots kept %v, shore %d; want kept %v", kept, shore, tc.kept)
			}
			vs := n.ShoreVerdicts(spots, tc.share)
			if len(vs) != 1 {
				t.Fatalf("ShoreVerdicts = %+v, want one verdict", vs)
			}
			v := vs[0]
			if v.Maker != tc.spot.Maker || v.Kept != tc.kept || v.Reason != tc.reason || !v.HasDry || v.DryLow != tc.dryLow || v.DryHigh != tc.high ||
				v.MinZ != int(tc.spot.Territory.MinZ) || v.MaxZ != int(tc.spot.Territory.MaxZ) {
				t.Errorf("ShoreVerdicts = %+v; want kept %v, reason %q, dry ground %d..%d (HasDry true)", v, tc.kept, tc.reason, tc.dryLow, tc.high)
			}
			if tc.kept && v.Share < tc.share {
				t.Errorf("verdict share %.3f under the share %.2f it was kept at", v.Share, tc.share)
			}
		})
	}
}

// TestShoreVerdictsSkipDry lists no spot with a dry centre or no dry ground
// near it, and none without navigation or water.
func TestShoreVerdictsSkipDry(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	spots := []datapack.Spot{lakeSpot("dry", 4500, 4100, 4900), lakeSpot("lake", 5500, 5100, 5900), testSpot("no territory", 5100, 500, 1, 5, 3), lakeSpot("shore", 5100, 4300, 5200)}
	var got []string
	for _, v := range n.ShoreVerdicts(spots, DefaultSpotDryShare) {
		got = append(got, v.Maker)
	}
	if !slices.Equal(got, []string{"shore"}) {
		t.Errorf("ShoreVerdicts = %v, want the shore spot alone", got)
	}
	dry := *n
	dry.Water = nil
	if v := (&dry).ShoreVerdicts(spots, DefaultSpotDryShare); len(v) != 0 {
		t.Errorf("without water: %+v", v)
	}
	var none *Nav
	if v := none.ShoreVerdicts(spots, DefaultSpotDryShare); len(v) != 0 {
		t.Errorf("without navigation: %+v", v)
	}
}
