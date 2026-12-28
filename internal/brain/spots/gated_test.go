package spots

import (
	"bytes"
	"log/slog"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang/shared/geo/reader"
	"github.com/fatal10110/acis_golang/shared/model/door"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/zone"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// The yard: walls on the cells of columns and rows 400 and 440, with one gap
// in the east wall at rows 418 to 422, where the gate "gate" stands.
const (
	yardLo, yardHi   = 400, 440
	gapLo, gapHi     = 418, 422
	yardHall         = 63
	yardGate         = 21
	yardOtherGate    = 22
	yardOpenedByRest = 23
)

// yardNav is a navigation over the yard, gated by the doors of templates.
func yardNav(t *testing.T, terrain *geotest.Terrain, templates ...*door.Template) *botclient.Nav {
	t.Helper()
	path, err := terrain.WriteL2OFF(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	decoded, _, err := reader.ReadL2OFF(path)
	if err != nil {
		t.Fatal(err)
	}
	var stored bytes.Buffer
	if _, err := decoded.WriteTo(&stored); err != nil {
		t.Fatal(err)
	}
	region, err := block.ParseRegion(stored.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New()
	if err := e.SetRegion(geotest.RegionX, geotest.RegionY, region); err != nil {
		t.Fatal(err)
	}
	table, err := door.NewTable(templates)
	if err != nil {
		t.Fatal(err)
	}
	return &botclient.Nav{Engine: e, Doors: botclient.NewDoorTable(e, table, slog.New(slog.DiscardHandler))}
}

// yard is the walled yard, its east gap open ground.
func yard() *geotest.Terrain {
	t := &geotest.Terrain{}
	t.Raise(yardLo, yardLo, yardHi, yardLo, geotest.Wall).Raise(yardLo, yardHi, yardHi, yardHi, geotest.Wall)
	t.Raise(yardLo, yardLo, yardLo, yardHi, geotest.Wall)
	t.Raise(yardHi, yardLo, yardHi, gapLo-1, geotest.Wall).Raise(yardHi, gapHi+1, yardHi, yardHi, geotest.Wall)
	return t
}

// yardPoint is the centre of region cell (x, y).
func yardPoint(x, y int) location.Point {
	ox := (geotest.RegionX - engine.TileXMin) * block.RegionBlocksX * block.CellsX
	oy := (geotest.RegionY - engine.TileYMin) * block.RegionBlocksY * block.CellsY
	return location.Point{X: engine.WorldX(ox + x), Y: engine.WorldY(oy + y)}
}

// gate is a closed door over the yard's gap.
func gate(id int, name string, opened bool) *door.Template {
	t := geotest.CorridorDoor()
	t.ID, t.Name, t.Opened = id, name, opened
	lo, hi := yardPoint(yardHi, gapLo), yardPoint(yardHi, gapHi)
	x0, x1, y0, y1 := lo.X-8, lo.X+7, lo.Y-8, hi.Y+7
	t.Position.X, t.Position.Y = (x0+x1)/2, (y0+y1)/2
	t.Coordinates = []location.Point{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
	return t
}

// yardZone is the siege zone of residence yardHall, the yard and a cell
// around it.
func yardZone(t *testing.T) datapack.Zone {
	t.Helper()
	lo, hi := yardPoint(yardLo-1, yardLo-1), yardPoint(yardHi+1, yardHi+1)
	form, err := zone.NewCuboid(lo.X, hi.X, lo.Y, hi.Y, -1000, 1000)
	if err != nil {
		t.Fatal(err)
	}
	z, err := datapack.NewZone(form)
	if err != nil {
		t.Fatal(err)
	}
	z.ResidenceID = yardHall
	return z
}

// yardSpot is a spot centred on region cell (x, y).
func yardSpot(x, y int) datapack.Spot {
	c := yardPoint(x, y)
	return datapack.Spot{Maker: "yard", Center: datapack.Point{X: int32(c.X), Y: int32(c.Y)}, Z: geotest.Ground}
}

func TestMarkGated(t *testing.T) {
	walled := func() *geotest.Terrain { return yard().Raise(yardHi, gapLo, yardHi, gapHi, geotest.Wall) }
	northGap := func() *geotest.Terrain { return yard().Raise(gapLo, yardLo, gapHi, yardLo, geotest.Ground) }
	// An opened door of the residence that stands inside the yard, on no way out.
	inside := gate(yardOpenedByRest, "gate", true)
	for i := range inside.Coordinates {
		inside.Coordinates[i].X -= 16 * 30
	}
	inside.Position.X -= 16 * 30
	for _, tc := range []struct {
		name    string
		terrain *geotest.Terrain
		doors   []*door.Template
		gates   []string
		spot    datapack.Spot
		want    int
	}{
		{name: "behind the closed gate", terrain: yard(), doors: []*door.Template{gate(yardGate, "gate", false)}, gates: []string{"gate"}, spot: yardSpot(420, 420), want: yardHall},
		{name: "a gap and no door", terrain: yard(), gates: []string{"gate"}, spot: yardSpot(420, 420)},
		{name: "a second way out past the closed gate", terrain: northGap(), doors: []*door.Template{gate(yardGate, "gate", false)}, gates: []string{"gate"}, spot: yardSpot(420, 420)},
		{name: "behind the closed gate, an open one inside", terrain: yard(), doors: []*door.Template{gate(yardGate, "gate", false), inside}, gates: []string{"gate"}, spot: yardSpot(420, 420), want: yardHall},
		{name: "the door is not the residence's", terrain: yard(), doors: []*door.Template{gate(yardOtherGate, "other", false)}, gates: []string{"gate"}, spot: yardSpot(420, 420)},
		{name: "a door the server spawns open", terrain: yard(), doors: []*door.Template{gate(yardOpenedByRest, "gate", true)}, gates: []string{"gate"}, spot: yardSpot(420, 420)},
		{name: "walled in whatever the gate does", terrain: walled(), doors: []*door.Template{gate(yardGate, "gate", false)}, gates: []string{"gate"}, spot: yardSpot(420, 420)},
		{name: "in the zone outside the gate", terrain: yard(), doors: []*door.Template{gate(yardGate, "gate", false)}, gates: []string{"gate"}, spot: yardSpot(441, 420)},
		{name: "outside every siege zone", terrain: yard(), doors: []*door.Template{gate(yardGate, "gate", false)}, gates: []string{"gate"}, spot: yardSpot(500, 500)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := yardNav(t, tc.terrain, tc.doors...)
			list := []datapack.Spot{tc.spot}
			markGated(list, []datapack.Zone{yardZone(t)}, map[int][]string{yardHall: tc.gates}, tc.doors, n, slog.New(slog.DiscardHandler))
			if got := list[0].Gated; got != tc.want {
				t.Fatalf("Gated = %d, want %d", got, tc.want)
			}
			// The check leaves the shared doors as the server spawns them.
			for _, d := range tc.doors {
				if got := n.Doors.Closed(d.ID); got == d.Opened {
					t.Errorf("door %d closed = %v after the check", d.ID, got)
				}
			}
		})
	}
}

// TestMarkGatedNoNav marks nothing without navigation.
func TestMarkGatedNoNav(t *testing.T) {
	list := []datapack.Spot{yardSpot(420, 420)}
	if err := MarkGated(list, nil, t.TempDir(), nil, slog.New(slog.DiscardHandler)); err != nil || list[0].Gated != 0 {
		t.Fatalf("MarkGated = %v, Gated %d", err, list[0].Gated)
	}
}

// TestUnfarmableSpotIsNeverOffered: no claim path of the new brain takes a
// spot that no bot is to farm (datapack.Spot.Unfarmable), beside a like spot
// it takes.
func TestUnfarmableSpotIsNeverOffered(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spoil func(*datapack.Spot)
	}{
		{"a caller of helpers within reach", func(sp *datapack.Spot) { sp.Caller = 27181 }},
		{"behind siege gates", func(sp *datapack.Spot) { sp.Gated = yardHall }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			open, shut := yardSpot(420, 420), yardSpot(421, 421)
			for _, sp := range []*datapack.Spot{&open, &shut} {
				sp.MinLevel, sp.MaxLevel, sp.MaximumNPCs = 10, 10, 4
			}
			tc.spoil(&shut)
			r := newRig(t, squire{level: 10, pAtk: 100, pDef: 200, accuracy: 40, evasion: 40, atkSpd: 400, maxHP: 1000}, 10, nil, open, shut)
			s := r.spots()
			all := r.cfg.Spots.Spots()
			checks := []struct {
				name string
				of   func(*datapack.Spot) bool
			}{
				{"SpotOpen", func(sp *datapack.Spot) bool { return s.SpotOpen(sp, t0) }},
				{"Fits", func(sp *datapack.Spot) bool { return s.Fits(sp, t0) }},
				{"StarterFits", func(sp *datapack.Spot) bool { return s.StarterFits(sp, t0) }},
			}
			for _, c := range checks {
				got := []bool{c.of(&all[0]), c.of(&all[1])}
				if !slices.Equal(got, []bool{true, false}) {
					t.Errorf("%s = %v, want the open spot alone", c.name, got)
				}
			}
			r.w.Self.Level = 30
			if got := []bool{s.LowerFits(&all[0], t0), s.LowerFits(&all[1], t0)}; !slices.Equal(got, []bool{true, false}) {
				t.Errorf("LowerFits = %v, want the open spot alone", got)
			}
		})
	}
}

// TestEarningModeSkipsUnfarmableSpots: the earning mode, which asks no fit of
// a spot, takes no unfarmable one either.
func TestEarningModeSkipsUnfarmableSpots(t *testing.T) {
	gated, easy := farmSpot("gated", 2000, 25, 28), farmSpot("easy", 3000, 25, 30)
	gated.Gated = yardHall
	s := claimer(t, splitNav(t), botclient.NewSpotRegistry([]datapack.Spot{gated, easy}, 1), 20)
	s.w.Self.DeathPenalty = 2
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || !f.Earning || f.Spot != 1 {
		t.Fatalf("farm %+v, want the earning mode on the farmable spot", f)
	}
}
