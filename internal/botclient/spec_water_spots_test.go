package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of the spots whose centre is in water (#1276).

// The lake of botclient.FixtureLakeNav starts at X 5000.
const lakeFrom int32 = 5000

// lakeShoreSpot is a spot for the hunter centred at x in or beside the lake,
// its territory X x0..x1 and Y 300..700.
func lakeShoreSpot(name string, x, x0, x1 int32) datapack.Spot {
	sp := spotAt(name, x, 18, 22)
	sp.Center.Y = 500
	sp.Territory = &datapack.Territory{Name: name, Nodes: []datapack.Point{{X: x0, Y: 300}, {X: x1, Y: 300}, {X: x1, Y: 700}, {X: x0, Y: 700}}}
	return sp
}

// Features: spots, water.
//
// A spot whose centre is in the lake but whose territory is mostly shore is
// kept, and the hunter farms it from the shore: every walk of rule spot ends
// on dry ground beside the lake. A spot all in the lake is dropped.
func TestSpecHunterFarmsFromTheShore(t *testing.T) {
	n := botclient.FixtureLakeNav(t)
	spots, dropped, shore := n.DrySpots([]datapack.Spot{lakeShoreSpot("lake", 5500, 5100, 5900), lakeShoreSpot("shore", 5100, 4300, 5200)}, botclient.DefaultSpotDryShare)
	if len(spots) != 1 || spots[0].Maker != "shore" || dropped != 1 || shore != 1 {
		t.Fatalf("DrySpots kept %d (dropped %d, shore %d), want the shore spot alone", len(spots), dropped, shore)
	}
	cfg := hunterConfig(t)
	cfg.Nav, cfg.Spots = n, botclient.NewSpotRegistry(spots, 1)
	s := newSpec(t, cfg)
	h := hunter()
	h.Pos = botclient.Point{X: 3500, Y: 500}
	s.enter(h)
	rule, p := s.next(20 * time.Second)
	move, ok := p.(botwire.ClientMoveBackwardToLocation)
	if rule != "spot" || !ok {
		t.Fatalf("next frame = rule %q %#v, want a walk of rule spot", rule, p)
	}
	for _, f := range append([]botwire.ClientPacket{move}, s.framesFor(30*time.Second)...) {
		if m, ok := f.(botwire.ClientMoveBackwardToLocation); ok && (m.To.X >= lakeFrom || m.To.X < lakeFrom-400) {
			t.Fatalf("walk to %v, want one on the shore, X %d..%d", m.To, lakeFrom-400, lakeFrom)
		}
	}
}
