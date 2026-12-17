package view

import (
	"os"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/zone"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// cuboidZone is a box zone of x, y and height bounds.
func cuboidZone(x0, x1, y0, y1, minZ, maxZ int32) datapack.Zone {
	form, err := zone.NewCuboid(int(x0), int(x1), int(y0), int(y1), int(minZ), int(maxZ))
	if err != nil {
		panic(err)
	}
	z, err := datapack.NewZone(form)
	if err != nil {
		panic(err)
	}
	return z
}

// TestTownStatus checks the town of the status: named "in" inside its town
// zone, "near" outside it within NearTownRadius of its point, unnamed farther
// or for a town the server has no name for, while Town stays the nearest
// town's point for the party organizer.
func TestTownStatus(t *testing.T) {
	giran := botclient.Point{X: 83400, Y: 147900, Z: -3400}
	floran := botclient.Point{X: 17000, Y: 170000, Z: -3500}
	zoneOf := func(id int, x0, y0, x1, y1 int32) datapack.Zone {
		z := cuboidZone(x0, x1, y0, y1, -3800, -3300)
		z.TownID = id
		return z
	}
	towns := []datapack.Zone{zoneOf(16, 15000, 168000, 19000, 172000), zoneOf(9, 78000, 142000, 90000, 153000)}
	tests := []struct {
		name string
		at   botclient.Point
		town *botclient.Point
		want string
		in   bool
	}{
		{name: "inside Giran's zone", at: botclient.Point{X: 84000, Y: 148500, Z: -3400}, town: &giran, want: "Giran", in: true},
		{name: "on its edge", at: botclient.Point{X: 90000, Y: 148500, Z: -3400}, town: &giran, want: "Giran", in: true},
		{name: "just outside it", at: botclient.Point{X: 90100, Y: 148500, Z: -3400}, town: &giran, want: "Giran"},
		{name: "under its height band", at: botclient.Point{X: 84000, Y: 148500, Z: -4000}, town: &giran, want: "Giran"},
		{name: "at NearTownRadius", at: botclient.Point{X: giran.X + NearTownRadius, Y: giran.Y, Z: -3400}, town: &giran, want: "Giran"},
		{name: "past NearTownRadius", at: botclient.Point{X: giran.X + NearTownRadius + 1, Y: giran.Y, Z: -3400}, town: &giran},
		{name: "far away", at: botclient.Point{X: 150000, Y: 0, Z: -3400}, town: &giran},
		{name: "inside Floran, unnamed", at: floran, town: &floran},
		{name: "no travel map, no nearest town", at: giran},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A status that held an earlier town's name: the call resets it.
			st := botclient.Status{Position: tt.at, TownName: "stale", InTown: true}
			TownStatus(&st, towns, tt.town)
			if st.Town != tt.town || st.TownName != tt.want || st.InTown != tt.in {
				t.Fatalf("town %v %q in %v, want %v %q in %v", st.Town, st.TownName, st.InTown, tt.town, tt.want, tt.in)
			}
		})
	}
}

func TestTownName(t *testing.T) {
	if got := TownName(9); got != "Giran" {
		t.Errorf("TownName(9) = %q, want Giran", got)
	}
	if got := TownName(16); got != "" {
		t.Errorf("TownName(16) = %q, want none (Floran has no string)", got)
	}
}

// TestTownAtInTown checks the horizontal lookup against the height-banded one.
func TestTownAtInTown(t *testing.T) {
	z := cuboidZone(0, 1000, 0, 1000, -100, 100)
	z.TownID = 7
	zones := []datapack.Zone{z, cuboidZone(0, 1000, 0, 1000, -100, 100)} // the second is no town
	tests := []struct {
		name   string
		at     botclient.Point
		town   int
		inBand bool
	}{
		{"in the band", botclient.Point{X: 500, Y: 500, Z: 0}, 7, true},
		{"above the band", botclient.Point{X: 500, Y: 500, Z: 5000}, 7, false},
		{"outside", botclient.Point{X: 2000, Y: 500, Z: 0}, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := TownAt(zones, tt.at); got != tt.town {
				t.Errorf("TownAt = %d, want %d", got, tt.town)
			}
			if got := InTown(zones, 7, tt.at); got != tt.inBand {
				t.Errorf("InTown = %v, want %v", got, tt.inBand)
			}
		})
	}
}

// TestTownNamesShipped names the towns of a real datapack's travel map when
// BOT_DATAPACK_XML names its data/xml directory, and skips otherwise: every
// town zone but Floran's and Primeval Isle's has a name, and each name is the
// name of a town point of the map (some of whose points, as the Ivory Tower's,
// stand in no town zone).
func TestTownNamesShipped(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := datapack.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, z := range dp.Zones.Towns {
		if _, ok := townNames[z.TownID]; !ok && z.TownID != 16 && z.TownID != 19 {
			t.Errorf("town %d has no name", z.TownID)
		}
	}
	named := map[int]bool{}
	for _, at := range botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig()).Towns() {
		id := TownAt(dp.Zones.Towns, at)
		named[id] = true
		t.Logf("town at %v: %d %q", at, id, townNames[id])
	}
	for id, name := range townNames {
		if !named[id] {
			t.Errorf("no town point in %q (%d)", name, id)
		}
	}
}
