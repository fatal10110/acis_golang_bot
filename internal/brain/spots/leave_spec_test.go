package spots

import (
	"log/slog"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestSpecCutOffLeavesByWater: rule "spot" takes a bot whose recall went
// nowhere off the cut off ground by water, and keeps its turn until the bot
// lands: while it walks, and in the water, where it is not cut off and a pick
// would take the walk away (#1684).
func TestSpecCutOffLeavesByWater(t *testing.T) {
	end := block.RegionBlocksY*block.CellsY - 1
	terrain := (&geotest.Terrain{}).Raise(512, 0, 515, 199, geotest.Wall).Raise(512, 240, 515, end, geotest.Wall)
	water := nav.NewWater([]nav.WaterBox{{X1: 7700, Y1: 2000, X2: 8700, Y2: 5000, MinZ: -50, MaxZ: 50}})
	n, err := buildTestNavWater(terrain, navWindow(0, 0, 3, 1), water)
	if err != nil {
		t.Fatal(err)
	}
	beside := Point{X: 8800, Y: 3500}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
	w.SetGround(n.Engine)
	w.SetWater(n.Water)
	w.Apply(botclient.UserInfo{ObjectID: selfID, RunSpeed: 120, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100, Level: 5}, t0)
	w.Self.SwimSpeed, w.Self.Level = 50, 5
	w.Apply(botclient.StopMove{ObjectID: selfID, Pos: beside}, t0)
	cfg := &botclient.BrainConfig{Persona: botclient.DefaultPersona(), Spots: botclient.NewSpotRegistry([]datapack.Spot{farmSpot("west", 3000, 3, 6)}, 1), Travel: gateAt(Point{X: 3000, Y: 3500})}
	var s *Spots
	wk := walk.New(w, fakeClock{}, slog.New(slog.DiscardHandler), botmetrics.NewRegistry().NewBot(), n, walk.Hooks{
		WayFrom:  func(p walk.NavPoint) bool { return s.WayFrom(p) },
		GateFrom: func(p walk.NavPoint) bool { return s.GateFrom(p) },
	})
	s = New(Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Walker: wk, Clock: fakeClock{}})
	s.p.Spots.MaxTravel, s.p.Spots.Wander = 1000, 1000

	now := at(time.Second)
	rule := func() (botclient.Action, bool) {
		a, ok := s.Rule(now)
		if a.Kind() != botclient.ActHold {
			wk.Sent(a, now)
		}
		return a, ok
	}
	feed := func(ev botclient.Event) {
		wk.Observe(ev, now)
		w.Apply(ev, now)
	}
	if a, ok := rule(); !ok || a.Kind() != botclient.ActUserCommand {
		t.Fatalf("first decision %v %v, want /unstuck", a.Kind(), ok)
	}
	feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: 2099, Level: 1, HitTime: 5 * time.Minute})
	now = now.Add(6 * time.Minute)
	a, ok := rule()
	if !ok || a.Kind() != botclient.ActMove || !s.Leaving() {
		t.Fatalf("after the recall %v %v, want the walk off", a.Kind(), ok)
	}
	// The server walks the bot, then holds it in the water mid way.
	from := Point{X: 8500, Y: 3500}
	feed(botclient.MoveToLocation{ObjectID: selfID, Origin: beside, Dest: from})
	if a, ok := rule(); !ok || a.Kind() != botclient.ActHold {
		t.Errorf("while moving %v %v, want the hold", a.Kind(), ok)
	}
	now = w.Self.Arrival().Add(time.Minute)
	feed(botclient.StopMove{ObjectID: selfID, Pos: from})
	if s.CutOff(now) {
		t.Fatal("cut off in the water")
	}
	for range 40 {
		a, ok := rule()
		if !ok {
			t.Fatalf("in the water the rule gave up its turn: %v", a.Kind())
		}
		if a.Kind() == botclient.ActMove {
			return
		}
		now = now.Add(time.Second)
	}
	t.Fatal("no walk on from the water")
}

// TestSpecWayVerdicts: what rule "spot"'s feature tells the walker of ground:
// a way out is a gatekeeper or a spot reachable, the way off lands where a
// gatekeeper is (#1684). A feature that cannot tell calls every ground good.
func TestSpecWayVerdicts(t *testing.T) {
	west, east := Point{X: 3000, Y: 2000}, Point{X: 10000, Y: 2000}
	tests := []struct {
		name          string
		gate          Point
		spot          int32
		noTravel      bool
		way, gateFrom bool
	}{
		{name: "neither", gate: west, spot: 3000},
		{name: "a gatekeeper", gate: east, spot: 3000, way: true, gateFrom: true},
		{name: "a spot only", gate: west, spot: 11000, way: true},
		{name: "no travel map", gate: west, spot: 3000, noTravel: true, way: true, gateFrom: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := stuckRig(t, gateAt(tc.gate), tc.spot, east)
			if tc.noTravel {
				s.cfg.Travel = nil
			}
			here, ok := s.walker.Locate(east)
			if !ok {
				t.Fatal("off the navigation")
			}
			if way, gate := s.WayFrom(here), s.GateFrom(here); way != tc.way || gate != tc.gateFrom {
				t.Errorf("way %v gate %v, want %v %v", way, gate, tc.way, tc.gateFrom)
			}
		})
	}
}
