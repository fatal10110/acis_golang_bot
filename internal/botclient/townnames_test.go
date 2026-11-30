package botclient

import (
	"os"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestBrainStatusTownName checks the town of the status: named "in" inside
// its town zone, "near" outside it within nearTownRadius of its point,
// unnamed farther or for a town the server has no name for, while Town
// stays the nearest town's point for the party organizer.
func TestBrainStatusTownName(t *testing.T) {
	giran := Point{X: 83400, Y: 147900, Z: -3400}
	floran := Point{X: 17000, Y: 170000, Z: -3500}
	zone := func(id int, x0, y0, x1, y1 int32) datapack.Zone {
		return datapack.Zone{Cuboid: true, X: []int32{x0, x1}, Y: []int32{y0, y1}, MinZ: -3800, MaxZ: -3300, TownID: id}
	}
	tests := []struct {
		name string
		at   Point
		town Point
		want string
		in   bool
	}{
		{name: "inside Giran's zone", at: Point{X: 84000, Y: 148500, Z: -3400}, town: giran, want: "Giran", in: true},
		{name: "on its edge", at: Point{X: 90000, Y: 148500, Z: -3400}, town: giran, want: "Giran", in: true},
		{name: "just outside it", at: Point{X: 90100, Y: 148500, Z: -3400}, town: giran, want: "Giran"},
		{name: "under its height band", at: Point{X: 84000, Y: 148500, Z: -4000}, town: giran, want: "Giran"},
		{name: "at nearTownRadius", at: Point{X: giran.X + nearTownRadius, Y: giran.Y, Z: -3400}, town: giran, want: "Giran"},
		{name: "past nearTownRadius", at: Point{X: giran.X + nearTownRadius + 1, Y: giran.Y, Z: -3400}, town: giran},
		{name: "far away", at: Point{X: 150000, Y: 0, Z: -3400}, town: giran},
		{name: "inside Floran, unnamed", at: floran, town: floran},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newCommandBrain(t, DefaultPersona())
			l := linkBrain(b, standing{cmd: Command{Kind: CommandStay}})
			b.cfg.Travel = &TravelMap{gatekeepers: []gatekeeper{{at: giran}, {at: floran}}}
			b.cfg.Travel.zones.Towns = []datapack.Zone{zone(16, 15000, 168000, 19000, 172000), zone(9, 78000, 142000, 90000, 153000)}
			b.world.Self.move = stopAt(tt.at)
			b.publishStatus(t0, true)
			st := l.board.load()
			if st.Town == nil || *st.Town != tt.town || st.TownName != tt.want || st.InTown != tt.in {
				t.Fatalf("town %v %q in %v, want %v %q in %v", st.Town, st.TownName, st.InTown, tt.town, tt.want, tt.in)
			}
		})
	}
}

// TestTownNamesShipped names the towns of a real datapack's travel map
// when BOT_DATAPACK_XML names its data/xml directory, and skips otherwise:
// every town zone but Floran's and Primeval Isle's has a name, and each
// name is the name of a town point of the map (some of whose points, as
// the Ivory Tower's, stand in no town zone).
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
	for _, at := range NewTravelMap(dp, DefaultSupplyConfig()).Towns() {
		id := townAt(dp.Zones.Towns, at)
		named[id] = true
		t.Logf("town at %v: %d %q", at, id, townNames[id])
	}
	for id, name := range townNames {
		if !named[id] {
			t.Errorf("no town point in %q (%d)", name, id)
		}
	}
}
