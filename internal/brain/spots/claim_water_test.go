package spots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// swimLake is a lake across the fixture's open ground, 500 units from either
// shore at its middle.
var swimLake = nav.WaterBox{X1: 5000, Y1: -100, X2: 6000, Y2: 5000, MinZ: -50, MaxZ: 50}

// TestPickFromWater holds the pick of a bot in water: with a swim speed it picks
// from its landing (ashore) and claims; with none, or with no landing that has a
// spot in reach, the pick names it (adrift, Why) and the rule calls LeaveWater,
// until the walker finds the bot dry (Dry).
func TestPickFromWater(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	lake := Point{X: 5500, Y: 500}
	t.Run("swims out", func(t *testing.T) {
		reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("shore", 3500, 3, 6)}, 1)
		reg.Spots()[0].Center.Y = 500
		s := claimerAt(t, n, reg, 5, lake)
		s.w.Self.SwimSpeed = 50
		here, ok := s.walker.Locate(lake)
		if !ok {
			t.Fatal("the lake is off the navigation")
		}
		land, ok := s.ashore(here)
		if !ok || int(land.At.X) >= swimLake.X1 {
			t.Fatalf("ashore = %+v %v, want a landing west of the lake", land.At, ok)
		}
		a, ok := s.Rule(at(time.Second))
		if f := s.Farm(); !f.Held || s.Why() != "" || s.visit.adrift {
			t.Fatalf("farm %+v why %q adrift %v, want a claim", f, s.Why(), s.visit.adrift)
		}
		if !ok || a.Kind() != botclient.ActMove {
			t.Errorf("the rule took %v %v, want a move out of the lake", a.Kind(), ok)
		}
	})
	t.Run("cannot swim", func(t *testing.T) {
		// With no swim speed (its stats not in yet) no search ran: the pick looks
		// again, the bot is not adrift and the rule sends nothing.
		reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("shore", 3500, 3, 6)}, 1)
		reg.Spots()[0].Center.Y = 500
		s := claimerAt(t, n, reg, 5, lake)
		if a, ok := s.Rule(at(time.Second)); ok || s.Farm().Held || s.visit.adrift || s.Why() != noSpotUnplaced {
			t.Errorf("rule %v %v, held %v adrift %v why %q, want nothing, not adrift, the unplaced reason", a.Kind(), ok, s.Farm().Held, s.visit.adrift, s.Why())
		}
	})
	t.Run("no landing in reach", func(t *testing.T) {
		// A spot no landing the search finds has within the bot's travel: the pick names
		// it, and the rule asks LeaveWater, which ends once the bot is ashore.
		reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("shore", 60000, 3, 6)}, 1)
		reg.Spots()[0].Center.Y = 500
		s := claimerAt(t, n, reg, 5, lake)
		s.p.Spots.MaxTravel, s.p.Spots.Wander = 800, 200
		s.w.Self.SwimSpeed = 50
		now := at(time.Second)
		a, ok := s.Rule(now)
		if s.Farm().Held || !s.visit.adrift || s.Why() != noSpotWater {
			t.Fatalf("farm %+v adrift %v why %q, want none held, adrift, the water reason", s.Farm(), s.visit.adrift, s.Why())
		}
		if !ok || a.Kind() != botclient.ActUserCommand {
			t.Errorf("the rule took %v %v, want the escape of LeaveWater", a.Kind(), ok)
		}
		// The bot is found ashore: the walker's dry call ends the adrift.
		s.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 3500, Y: 500}}, now)
		if _, ok := s.Rule(now.Add(time.Second)); ok || s.visit.adrift {
			t.Errorf("after the landing the rule matched %v, adrift %v, want neither", ok, s.visit.adrift)
		}
	})
}

// TestAshoreToTheSpotSide holds the landing a bot in water swims out to: one from
// which a spot lies within its travel (spotsFrom), not merely the nearest. The bot
// floats in a bay 300 units off its west shore and 700 off its east one, and its
// only spot lies 500 east of the east shore, out of travel from the west.
func TestAshoreToTheSpotSide(t *testing.T) {
	bay := nav.WaterBox{X1: 5000, Y1: -100, X2: 6000, Y2: 2000, MinZ: -50, MaxZ: 50}
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{bay}))
	if err != nil {
		t.Fatal(err)
	}
	spot := farmSpot("east", 6500, 3, 6)
	spot.Center.Y = 500
	reg := botclient.NewSpotRegistry([]datapack.Spot{spot}, 1)
	lake := Point{X: 5300, Y: 500}
	s := claimerAt(t, n, reg, 5, lake)
	s.p.Spots.MaxTravel, s.p.Spots.Wander = 800, 200
	s.w.Self.SwimSpeed = 50
	here, ok := s.walker.Locate(lake)
	if !ok {
		t.Fatal("the bay is off the navigation")
	}
	land, ok := s.ashore(here)
	if !ok || int(land.At.X) < bay.X2 {
		t.Fatalf("landing %+v %v, want the east shore past X %d", land.At, ok, bay.X2)
	}
	if !s.spotsFrom(land) {
		t.Error("the spot lies in no reach of the landing the bot swims to")
	}
	s.pickSpot(at(time.Second))
	if f := s.Farm(); !f.Held || f.Spot != 0 {
		t.Errorf("farm %+v, want the east spot claimed", f)
	}
}
