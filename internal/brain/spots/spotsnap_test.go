package spots

import (
	"testing"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// plainSnap is snapSpot as it searched before it asked the hierarchy which
// SCCs lie near the spot (#1717): the centre, else the first cell of the whole
// snap that the territory takes and from walks to. snapSpot answers the same.
func plainSnap(s *Spots, sp *datapack.Spot, from walk.NavPoint) (walk.NavPoint, bool) {
	c := Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z}
	if p, ok := s.locatePlace(c); ok && plainWalkable(s, from, p) {
		return p, true
	}
	var got walk.NavPoint
	_, ok := s.walker.Plan().NearestWalkableFunc(toLoc(c), spotSnap, func(cell nav.Cell) bool {
		at := Point{X: int32(engine.WorldX(cell.X)), Y: int32(engine.WorldY(cell.Y)), Z: int32(cell.Z)}
		if sp.Territory != nil && !sp.Territory.Contains(datapack.Point{X: at.X, Y: at.Y}) {
			return false
		}
		p, ok := s.walker.Locate(at)
		if !ok || !plainWalkable(s, from, p) {
			return false
		}
		got = p
		return true
	})
	return got, ok
}

// plainWalkable is walkable as it asked the hierarchy cell by cell: a search
// of the condensation for each from one-way-out ground.
func plainWalkable(s *Spots, from, to walk.NavPoint) bool {
	h := s.walker.Nav().Hier
	if from.M.Kind() == nav.OneWayOut {
		return h.Reachable(from.M, to.M)
	}
	return h.SameSCC(from.M, to.M)
}

// sameSnap fails t when snapSpot and plainSnap answer differently for sp and
// from, and returns the answer.
func sameSnap(t *testing.T, s *Spots, sp *datapack.Spot, from walk.NavPoint) bool {
	t.Helper()
	want, wantOK := plainSnap(s, sp, from)
	got, ok := s.snapSpot(sp, from)
	if ok != wantOK || got.At != want.At || ok && (got.M.Kind() != want.M.Kind() || got.M.SCC() != want.M.SCC()) {
		t.Errorf("spot %s from %+v: point %+v %v, the plain search has %+v %v", sp.Maker, from.At, got.At, ok, want.At, wantOK)
	}
	return ok
}

// shoreNav is ground split by a wall (world X 8192-8255), with a deck nothing
// climbs to in an SCC of its own (X 3200-5135, Y 1600-2575) and a platform of
// one-way-out ground (X 1280-1455, Y 1600-1775).
func shoreNav(t *testing.T) *botclient.Nav {
	t.Helper()
	terrain := (&geotest.Terrain{}).Raise(512, 0, 515, block.RegionBlocksY*block.CellsY-1, geotest.Wall).
		Raise(80, 100, 90, 110, geotest.Plateau).AddDeck(200, 100, 320, 160, geotest.Deck)
	n, err := buildTestNav(terrain, navWindow(0, 0, 3, 1))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// shoreAskers are bots standing on each kind of ground of shoreNav.
func shoreAskers(t *testing.T, s *Spots) map[string]walk.NavPoint {
	t.Helper()
	askers := make(map[string]walk.NavPoint)
	for name, a := range map[string]struct {
		at   Point
		kind nav.Kind
	}{
		"west":     {Point{X: 7900, Y: 2000}, nav.InSCC},
		"east":     {Point{X: 9000, Y: 2000}, nav.InSCC},
		"deck":     {Point{X: 4000, Y: 2000, Z: geotest.Deck}, nav.InSCC},
		"platform": {Point{X: 1368, Y: 1688, Z: geotest.Plateau}, nav.OneWayOut},
	} {
		p, ok := s.walker.Locate(a.at)
		if !ok || p.M.Kind() != a.kind {
			t.Fatalf("%s: located %v, kind %v, want %v", name, ok, p.M.Kind(), a.kind)
		}
		askers[name] = p
	}
	return askers
}

// TestSpotSnapSameAnswer holds snapSpot to the plain search from every kind of
// ground: the SCC filter only answers what the search would have.
func TestSpotSnapSameAnswer(t *testing.T) {
	n := shoreNav(t)
	spot := func(name string, x, y, z int32, territory *datapack.Territory) datapack.Spot {
		return datapack.Spot{Maker: name, Center: datapack.Point{X: x, Y: y}, Z: z, Territory: territory}
	}
	eastOnly := &datapack.Territory{Nodes: []datapack.Point{{X: 8256, Y: 1600}, {X: 8700, Y: 1600}, {X: 8700, Y: 2400}, {X: 8256, Y: 2400}}, MinZ: -100, MaxZ: 500}
	spots := []datapack.Spot{
		spot("open", 7000, 2000, 0, nil),
		spot("wall", 8224, 2000, 0, nil),
		spot("wall, east territory", 8224, 2000, 0, eastOnly),
		spot("short of the wall", 7700, 2000, 0, nil),
		spot("by the deck", 3150, 2000, 0, nil),
		spot("on the deck", 4000, 2000, geotest.Deck, nil),
		spot("on the platform", 1368, 1688, geotest.Plateau, nil),
	}
	reg := botclient.NewSpotRegistry(spots, 1)
	s := pointRig(t, n, reg)
	found := map[bool]int{}
	for name, from := range shoreAskers(t, s) {
		for i := range spots {
			t.Run(name+"/"+spots[i].Maker, func(t *testing.T) {
				found[sameSnap(t, s, &spots[i], from)]++
			})
		}
	}
	if found[true] == 0 || found[false] == 0 {
		t.Errorf("points found and not found: %v, want both", found)
	}
}

// TestSpotSnapAsksOnce checks that once a spot was asked about, a bot of an
// SCC with no cell near it is answered without walking the spot's cells: a
// swim out asks of every shore's SCC (#1717).
func TestSpotSnapAsksOnce(t *testing.T) {
	n := *shoreNav(t)
	n.Hier = nav.NewHierarchy(n.Hier.Graph(), n.Engine, n.Water, nav.DefaultMemberCacheBytes)
	reg := botclient.NewSpotRegistry([]datapack.Spot{{Maker: "wall", Center: datapack.Point{X: 8224, Y: 2000}}}, 1)
	s := pointRig(t, &n, reg)
	askers := shoreAskers(t, s)
	if _, ok := s.SpotPoint(0, askers["west"]); !ok {
		t.Fatal("no spot point from the west")
	}
	locates := func() uint64 {
		st := n.Hier.Stats()
		return st.Pinned + st.Cached + st.Computed
	}
	before := locates()
	if p, ok := s.SpotPoint(0, askers["deck"]); ok {
		t.Fatalf("the deck has the point %+v", p.At)
	}
	// The centre's own Locate; the walk of the snap is some 2,000.
	if got := locates() - before; got > 4 {
		t.Errorf("asking from an SCC with no cell near the spot located %d cells", got)
	}
}

// TestSpotSnapFromOneWayOut checks that a bot on one-way-out ground asks about
// spot after spot with one walk of the condensation, and is answered about a
// spot with no cell it reaches near without walking the spot's cells (#1717).
func TestSpotSnapFromOneWayOut(t *testing.T) {
	n := *shoreNav(t)
	n.Hier = nav.NewHierarchy(n.Hier.Graph(), n.Engine, n.Water, nav.DefaultMemberCacheBytes)
	reg := botclient.NewSpotRegistry([]datapack.Spot{
		{Maker: "beyond the wall", Center: datapack.Point{X: 9000, Y: 2000}},
		{Maker: "open", Center: datapack.Point{X: 7000, Y: 2000}},
		{Maker: "wall", Center: datapack.Point{X: 8224, Y: 2000}},
	}, 1)
	s := pointRig(t, &n, reg)
	askers := shoreAskers(t, s)
	// Gathers the SCCs near each spot, which the process keeps.
	for i := range 3 {
		s.SpotPoint(i, askers["deck"])
	}
	before := n.Hier.Stats()
	if p, ok := s.SpotPoint(0, askers["platform"]); ok {
		t.Fatalf("the platform has the point %+v beyond the wall", p.At)
	}
	after := n.Hier.Stats()
	// The centre's own Locate.
	if got := after.Pinned + after.Cached + after.Computed - before.Pinned - before.Cached - before.Computed; got > 1 {
		t.Errorf("asking about a spot with no cell reached near it located %d cells", got)
	}
	// The points and their distances, as the spot pick asks.
	for _, i := range []int{1, 2, 1, 2} {
		p, ok := s.SpotPoint(i, askers["platform"])
		if !ok {
			t.Fatalf("no point of spot %d from the platform", i)
		}
		if _, ok := s.navDistance(askers["platform"], p); !ok {
			t.Fatalf("no distance to the point of spot %d from the platform", i)
		}
	}
	if got := n.Hier.Stats().Searches - before.Searches; got != 1 {
		t.Errorf("walked the condensation %d times from one patch, want 1", got)
	}
}
