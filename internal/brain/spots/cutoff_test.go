package spots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// gatekeeperNPC is the template of the cut off specs' gatekeepers.
const gatekeeperNPC = int32(30080)

// gateAt is a travel map with one gatekeeper, at p, whose list holds one
// destination for 1000 adena beside it.
func gateAt(p Point) *botclient.TravelMap {
	dp := &datapack.Datapack{
		NPCs:      map[int32]datapack.NPC{gatekeeperNPC: {ID: gatekeeperNPC, Type: "Gatekeeper"}},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "gate", Spawns: []datapack.Spawn{{NPCID: gatekeeperNPC, Positions: []datapack.Position{{X: p.X, Y: p.Y, Z: p.Z}}}}}}},
		Teleports: travel.TeleportTable{int(gatekeeperNPC): {{Kind: travel.KindStandard, PriceID: 57, PriceCount: 1000, Location: location.Location{X: int(p.X) + 100, Y: int(p.Y), Z: int(p.Z)}}}},
	}
	return botclient.NewTravelMap(dp, botclient.SupplyConfig{})
}

// stuckRig is a level 5 bot at pos on the split navigation (two walled off
// halves) with the travel map and the one spot, at x spotX.
func stuckRig(t *testing.T, m *botclient.TravelMap, spotX int32, pos Point) *Spots {
	t.Helper()
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("only", spotX, 3, 6)}, 1)
	s := claimerAt(t, splitNav(t), reg, 5, pos)
	s.cfg.Travel = m
	s.p.Spots.MaxTravel, s.p.Spots.Wander = 3000, 3000
	return s
}

// TestSpecCutOff is #1678's ground: a bot on ground from which no gatekeeper
// and no spot is reachable recalls (a carried Scroll of Escape, else
// /unstuck) on its first decision, whatever its level and adena; any way out
// by the abstract graph, taken or not, keeps it where it is.
func TestSpecCutOff(t *testing.T) {
	// West and east of the wall of splitNav: no walk joins them.
	west, east := Point{X: 2000, Y: 2000}, Point{X: 10000, Y: 2000}
	tests := []struct {
		name   string
		gate   Point
		spot   int32
		pos    Point
		scroll bool
		want   botclient.ActionKind // 0: the rule sends nothing
		why    string
	}{
		{name: "no gatekeeper or spot: unstuck", gate: west, spot: 3500, pos: east, want: botclient.ActUserCommand, why: noSpotCutOff},
		{name: "no gatekeeper or spot: the scroll first", gate: west, spot: 3500, pos: east, scroll: true, want: botclient.ActUseItem, why: noSpotCutOff},
		{name: "a gatekeeper it cannot pay keeps the old reason", gate: Point{X: 10500, Y: 2000}, spot: 3500, pos: east, why: noSpotNone},
		{name: "a spot past the pick's reach is no way out", gate: west, spot: 15000, pos: Point{X: 9000, Y: 2000}, want: botclient.ActUserCommand, why: noSpotCutOff},
		{name: "a spot in reach is claimed", gate: west, spot: 11000, pos: east, want: botclient.ActMove},
		{name: "a spot whose centre is in the wall, its ground beside it", gate: east, spot: 8224, pos: Point{X: 7900, Y: 2000}, want: botclient.ActMove},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := stuckRig(t, gateAt(tc.gate), tc.spot, tc.pos)
			if tc.scroll {
				s.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000041, TemplateID: 736, Count: 1}}}, t0)
			}
			if tc.spot == 15000 {
				s.p.Spots.MaxTravel, s.p.Spots.Wander = 1000, 1000
			}
			a, ok := s.Rule(at(time.Second))
			if a.Kind() != tc.want || ok != (tc.want != 0) || s.Why() != tc.why {
				t.Errorf("the rule took %v %v, why %q; want %v, why %q", a.Kind(), ok, s.Why(), tc.want, tc.why)
			}
		})
	}
}

// TestSpecCutOffNotAsked holds where the recall is not the way out: a bot that
// moves is left to its walk, and one in water swims (ashore, LeaveWater).
func TestSpecCutOffNotAsked(t *testing.T) {
	t.Run("moving", func(t *testing.T) {
		s := stuckRig(t, gateAt(Point{X: 2000, Y: 2000}), 3500, Point{X: 10000, Y: 2000})
		from := Point{X: 10000, Y: 2000}
		s.w.Apply(botclient.MoveToLocation{ObjectID: selfID, Origin: from, Dest: Point{X: 12000, Y: 2000}}, t0)
		if a, ok := s.LeaveCutOff(at(time.Second)); ok {
			t.Errorf("moving: %v, want nothing", a.Kind())
		}
	})
	t.Run("in water", func(t *testing.T) {
		n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
		if err != nil {
			t.Fatal(err)
		}
		s := claimerAt(t, n, botclient.NewSpotRegistry(nil, 1), 5, Point{X: 5500, Y: 500})
		s.cfg.Travel = gateAt(Point{X: 90000, Y: 90000})
		if s.CutOff(at(time.Second)) {
			t.Error("a bot in water is cut off, want it left to the swim")
		}
	})
}

// TestSpecCutOffRecall follows the recall on the injected clock: one /unstuck,
// held through its five minute cast whatever the gates of the pick say, and
// after the landing the bot picks its spot there and recalls no more.
func TestSpecCutOffRecall(t *testing.T) {
	s := stuckRig(t, gateAt(Point{X: 2000, Y: 2000}), 3500, Point{X: 10000, Y: 2000})
	preparing := false
	s.hooks.Preparing = func() bool { return preparing }
	now := at(time.Second)
	a, ok := s.Rule(now)
	if !ok || a.Kind() != botclient.ActUserCommand {
		t.Fatalf("first decision %v %v, want /unstuck", a.Kind(), ok)
	}
	s.w.Apply(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: 2099, Level: 1, HitTime: 5 * time.Minute}, now)
	// The town preparation gate would hold the pick: the recall is still waited
	// out, and no second ask goes out.
	preparing = true
	for _, d := range []time.Duration{time.Second, time.Minute, 4 * time.Minute} {
		if a, ok := s.Rule(now.Add(d)); !ok || a.Kind() != 0 {
			t.Fatalf("%v into the cast: %v %v, want the hold", d, a.Kind(), ok)
		}
	}
	preparing = false
	land := now.Add(5*time.Minute + time.Second)
	ev := botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 2500, Y: 2000}}
	s.walker.Observe(ev, land)
	s.w.Apply(ev, land)
	if s.CutOff(land) {
		t.Error("cut off after the landing")
	}
	a, ok = s.Rule(land.Add(time.Second))
	if !ok || a.Kind() != botclient.ActMove || !s.Farm().Held {
		t.Errorf("after the landing %v %v, farm %+v, want a walk to the spot", a.Kind(), ok, s.Farm())
	}
}

// TestSpecCutOffOneWay holds that ground with a way out one way only is no cut
// off ground, and that the ground such a way cannot be climbed back from is:
// on the far drop's plateau a gatekeeper below is reachable, from below one on
// the plateau is not.
func TestSpecCutOffOneWay(t *testing.T) {
	n, err := buildTestNav(geotest.FarDrop(), navWindow(1, 1, 3, 2))
	if err != nil {
		t.Fatal(err)
	}
	point := func(p geotest.Point) Point {
		x, y, z := p.World()
		return Point{X: int32(x), Y: int32(y), Z: int32(z)}
	}
	high, low := point(geotest.FarDropHigh), point(geotest.FarDropLow)
	for _, tc := range []struct {
		name     string
		pos, way Point
		off      bool
	}{
		{"the way down", high, low, false},
		{"no way up", low, high, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := claimerAt(t, n, botclient.NewSpotRegistry(nil, 1), 5, tc.pos)
			s.cfg.Travel = gateAt(tc.way)
			if off := s.CutOff(at(time.Second)); off != tc.off {
				t.Errorf("CutOff = %v, want %v", off, tc.off)
			}
		})
	}
}

// TestSpecCutOffBreakerOpen holds the reason once the recall is used up: a
// recall that landed on cut off ground again (acis_golang#5412) asks no more
// for a while, and the bot still says why it holds no spot.
func TestSpecCutOffBreakerOpen(t *testing.T) {
	s := stuckRig(t, gateAt(Point{X: 2000, Y: 2000}), 3500, Point{X: 10000, Y: 2000})
	now := at(time.Second)
	if a, ok := s.Rule(now); !ok || a.Kind() != botclient.ActUserCommand {
		t.Fatalf("first decision %v %v, want /unstuck", a.Kind(), ok)
	}
	land := now.Add(5 * time.Minute)
	ev := botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 11000, Y: 2000}}
	s.walker.Observe(ev, land)
	s.w.Apply(ev, land)
	s.visit.why, s.visit.logged = "", ""
	// Past the spot rule's retry, inside the breaker's ten minutes.
	a, ok := s.Rule(land.Add(5 * time.Minute))
	if ok || a.Kind() != 0 || s.Why() != noSpotCutOff {
		t.Errorf("with the breaker open: %v %v why %q, want nothing and %q", a.Kind(), ok, s.Why(), noSpotCutOff)
	}
}
