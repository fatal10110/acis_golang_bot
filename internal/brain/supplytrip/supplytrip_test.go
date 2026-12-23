package supplytrip

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

const selfID = int32(0x10000001)

// rig is a supply trip with a world, a persona and no package below it: the hooks
// and the packages a test needs it sets.
func rig(t *testing.T) *SupplyTrip {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "Bot"}, t0)
	return New(Deps{World: w, Persona: &botclient.Persona{}, Cfg: &botclient.BrainConfig{}})
}

func scrollUse() botclient.Action { return useItem(scrollOfEscape) }

func useItem(id int32) botclient.Action {
	var a botclient.Action
	a.SetKind(botclient.ActUseItem)
	a.SetItem(id)
	return a
}

// TestTripCause holds the cause the trip's goal town reads to the present planGoal:
// the gear goal, the sale causes and the buy town have a goal town, the rest none.
func TestTripCause(t *testing.T) {
	tests := []struct {
		cause Cause
		want  trip.Cause
	}{
		{CauseNone, trip.CauseNone},
		{CauseGear, trip.CauseGear},
		{CauseRunOut, trip.CauseSale},
		{CausePotions, trip.CauseSale},
		{CauseLoad, trip.CauseSale},
		{CauseStash, trip.CauseSale},
		{CauseSale, trip.CauseSale},
		{CauseBuy, trip.CauseBuy},
		{CauseLeader, trip.CauseNone},
		{CausePenalty, trip.CauseNone},
		{CauseRotation, trip.CauseNone},
		{CauseWorkshop, trip.CauseNone},
	}
	for _, tc := range tests {
		s := rig(t)
		s.cause = tc.cause
		if got := s.TripCause(); got != tc.want {
			t.Errorf("cause %d: goal cause %d, want %d", tc.cause, got, tc.want)
		}
	}
}

// TestGoalAndWalkAreTheTripsToSet holds the writes the trip makes through its hooks.
func TestGoalAndWalkAreTheTripsToSet(t *testing.T) {
	s := rig(t)
	if s.Walks() {
		t.Fatal("a trip not started walks")
	}
	s.SetGoal(botclient.Point{X: 5})
	s.SetWalk()
	if !s.Walks() || s.goal != (botclient.Point{X: 5}) {
		t.Errorf("walk %v goal %v, want walk and goal 5", s.Walks(), s.goal)
	}
}

// TestSentStampsTheScrollOfAnActiveTrip holds the sent hook: only a Scroll of Escape
// read while a trip is under way starts the hold, and it does not start the trip.
func TestSentStampsTheScrollOfAnActiveTrip(t *testing.T) {
	tests := []struct {
		name   string
		active bool
		a      botclient.Action
		want   bool
	}{
		{"the scroll of an active trip", true, scrollUse(), true},
		{"the scroll of no trip", false, scrollUse(), false},
		{"another item", true, useItem(1060), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := rig(t)
			if tc.active {
				s.since = t0
			}
			s.Sent(tc.a, t0)
			if got := !s.escapeAt.IsZero(); got != tc.want {
				t.Errorf("escapeAt set %v, want %v", got, tc.want)
			}
			if s.Active() != tc.active {
				t.Errorf("active %v, want %v: the hook does not change it", s.Active(), tc.active)
			}
		})
	}
}

// TestEscapingHold holds rule "escape": the hold runs until escapeRetry after the
// UseItem (no cast started), then the trip walks and the hold ends.
func TestEscapingHold(t *testing.T) {
	s := rig(t)
	if s.Escaping(t0) {
		t.Fatal("holds before the scroll")
	}
	s.since = t0
	s.Sent(scrollUse(), t0)
	for _, d := range []time.Duration{0, escapeRetry - time.Second} {
		if !s.Escaping(t0.Add(d)) {
			t.Errorf("no hold %v after the scroll", d)
		}
	}
	if s.Walks() {
		t.Fatal("walks during the hold")
	}
	if s.Escaping(t0.Add(escapeRetry)) {
		t.Error("holds past escapeRetry")
	}
	if !s.Walks() || !s.escapeAt.IsZero() {
		t.Errorf("walk %v escapeAt %v after the hold, want walk and cleared", s.Walks(), s.escapeAt)
	}
}

// TestWarped holds the supply trip's end on the bot's own teleport: the path's onward
// count is the trip's own, and a correction in place ends nothing.
func TestWarped(t *testing.T) {
	gate := botclient.Point{X: 90000}
	tests := []struct {
		name      string
		setup     func(s *SupplyTrip)
		fast      bool
		gk        bool
		onward    int
		wantEnded bool
		wantArr   int
		wantWalk  bool
	}{
		{"the recall landed", func(s *SupplyTrip) { s.escapeAt = t0 }, false, false, 0, true, 1, false},
		{"a correction in place", func(s *SupplyTrip) { s.escapeAt = t0 }, true, false, 0, false, 0, false},
		{"a teleport of another cause", func(s *SupplyTrip) {}, false, false, 0, true, 0, false},
		{"the gatekeeper trip landed", func(s *SupplyTrip) { s.gate = true }, false, true, 0, true, 1, false},
		{"a landing on the path's way", func(s *SupplyTrip) { s.gate = true }, false, true, 2, false, 0, false},
		{"the gatekeeper's teleport of another trip", func(s *SupplyTrip) { s.gate = true }, false, false, 0, true, 0, false},
		{"the recall short of the goal town", func(s *SupplyTrip) { s.escapeAt, s.goal = t0, gate }, false, false, 0, false, 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, 0, Point{}, nil, nil)
			s := e.s
			var arrived, inTown int
			s.d.Arrived = func(time.Time) { arrived++ }
			s.d.Persona.Supply.InTown = func(*botclient.World) { inTown++ }
			s.since = t0
			e.tr.SetOnward(tc.onward)
			tc.setup(s)
			s.Warped(facts.OwnWarp{Fast: tc.fast}, t0, tc.gk)
			if ended := !s.Active(); ended != tc.wantEnded {
				t.Errorf("ended %v, want %v", ended, tc.wantEnded)
			}
			if arrived != tc.wantArr || inTown != tc.wantArr {
				t.Errorf("arrivals %d, InTown calls %d, want %d", arrived, inTown, tc.wantArr)
			}
			if s.Walks() != tc.wantWalk {
				t.Errorf("walk %v, want %v", s.Walks(), tc.wantWalk)
			}
		})
	}
	s := rig(t)
	s.Warped(facts.OwnWarp{}, t0, true)
	if s.Active() || !s.endedAt.IsZero() {
		t.Error("a teleport with no trip under way ends one")
	}
}

// TestLoadSendsHome holds the load triggers on both sides of each bound: past
// ReturnLoad with ShedMin percent of the limit to shed, or in the half-speed band
// with anything to shed.
func TestLoadSendsHome(t *testing.T) {
	const max = 1000
	tests := []struct {
		name string
		load int32
		shed int64
		want bool
	}{
		{"at ReturnLoad", 400, 500, false},
		{"past ReturnLoad, shed at ShedMin", 401, 100, true},
		{"past ReturnLoad, shed under ShedMin", 401, 99, false},
		{"past ReturnLoad, nothing to shed", 401, 0, false},
		{"half-speed band, a little to shed", 700, 1, true},
		{"half-speed band, nothing to shed", 700, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := rig(t)
			s.d.Persona.Supply.ReturnLoad, s.d.Persona.Supply.ShedMin = 40, 10
			s.d.Persona.Supply.HandOff = func(*botclient.World) int64 { return tc.shed }
			s.d.World.Self.MaxLoad, s.d.World.Self.Load = max, tc.load
			if got := s.LoadSendsHome(); got != tc.want {
				t.Errorf("load %d shed %d: %v, want %v", tc.load, tc.shed, got, tc.want)
			}
		})
	}
	s := rig(t)
	s.d.Persona.Supply.HandOff = func(*botclient.World) int64 { return 1000 }
	s.d.World.Self.MaxLoad, s.d.World.Self.Load = max, 900
	if s.LoadSendsHome() {
		t.Error("a bot with no ReturnLoad is sent home by its load")
	}
}

// TestRuleWithNothingToDo holds the row: no travel map takes no trip, and a trip
// under way with no scroll and no town walks nowhere and ends, which the bot
// farms on after.
func TestRuleWithNothingToDo(t *testing.T) {
	s := rig(t)
	if a, ok := s.Rule(t0); ok || a.Kind() != 0 || s.Active() {
		t.Errorf("a bot with no travel map takes a trip: %v %v", a, ok)
	}
	s.since = t0
	if _, ok := s.Rule(t0); ok || s.Active() || s.endedAt.IsZero() {
		t.Errorf("the trip with no town to walk to did not end: active %v ended %v", s.Active(), s.endedAt)
	}
}

// TestErrand holds the trip as an errand: a town errand with no visit of its own,
// dropped with no give-up.
func TestErrand(t *testing.T) {
	s := rig(t)
	now := t0.Add(time.Hour)
	e := s.Errand(func() time.Time { return now })
	if e.Name() != "supply" || !e.Town() || e.Active() || e.Visits() != nil {
		t.Fatalf("errand %q town %v active %v visits %v", e.Name(), e.Town(), e.Active(), e.Visits())
	}
	e.Drop()
	if !s.endedAt.IsZero() {
		t.Error("Drop ended a trip that was not under way")
	}
	s.since, s.gate = t0, true
	if !e.Active() {
		t.Fatal("a trip under way is no active errand")
	}
	e.Drop()
	if e.Active() || !s.endedAt.Equal(now) {
		t.Errorf("Drop left active %v endedAt %v, want ended at %v", e.Active(), s.endedAt, now)
	}
}

// TestPrepGate holds the town preparation gate: it arms for a bot with a spot
// registry, a travel map and the shop, and not without any of them; a gate with
// nothing short opens at its first read; an order to a spot ends it.
func TestPrepGate(t *testing.T) {
	armed := func() *SupplyTrip {
		s := rig(t)
		s.d.Cfg.Spots, s.d.Cfg.Travel = botclient.NewSpotRegistry(nil, 1), botclient.NewTravelMap(&datapack.Datapack{Spawnlist: &datapack.Spawnlist{}}, botclient.DefaultSupplyConfig())
		s.d.Shop = shop.New(shop.Deps{})
		return s
	}
	s := armed()
	s.Arm(t0)
	if !s.PrepArmed() {
		t.Fatal("the gate is not armed for a bot with the registry, the map and the shop")
	}
	s.ToSpot(t0)
	if s.PrepArmed() || s.Preparing() {
		t.Error("an order to a spot left the gate armed")
	}
	s.Arm(t0)
	if s.Preparing() || s.PrepArmed() {
		t.Error("a gate with nothing short held the bot, or stayed armed after it opened")
	}
	for name, mod := range map[string]func(s *SupplyTrip){
		"no registry": func(s *SupplyTrip) { s.d.Cfg.Spots = nil },
		"no map":      func(s *SupplyTrip) { s.d.Cfg.Travel = nil },
		"no shop":     func(s *SupplyTrip) { s.d.Shop = nil },
	} {
		s := armed()
		mod(s)
		s.Arm(t0)
		s.Start(t0)
		if s.PrepArmed() {
			t.Errorf("%s: the gate is armed", name)
		}
	}
}

// TestArrivalArmsAndTells holds the arrival: the gate is armed and the features
// that start their town work are told once.
func TestArrivalArmsAndTells(t *testing.T) {
	s := rig(t)
	s.d.Cfg.Spots, s.d.Cfg.Travel = botclient.NewSpotRegistry(nil, 1), botclient.NewTravelMap(&datapack.Datapack{Spawnlist: &datapack.Spawnlist{}}, botclient.DefaultSupplyConfig())
	s.d.Shop = shop.New(shop.Deps{})
	var arrived int
	s.d.Arrived = func(time.Time) { arrived++ }
	s.Arrival(t0)
	if !s.PrepArmed() || arrived != 1 {
		t.Errorf("armed %v told %d, want armed and told once", s.PrepArmed(), arrived)
	}
}

// TestTriggersOfTheFeaturesAbove holds the triggers the features above give: each hook
// that holds names its cause, in the order of the present supplyCause, and with none
// set (a feature off) none holds.
func TestTriggersOfTheFeaturesAbove(t *testing.T) {
	yes := func() bool { return true }
	tests := []struct {
		name  string
		hooks Hooks
		shop  bool
		load  int32
		want  Cause
	}{
		{"no hook", Hooks{}, true, 0, CauseNone},
		{"a scroll a workshop wants", Hooks{DemandFound: yes}, false, 0, CauseSale},
		{"a customer sale names it", Hooks{BuyCalled: func(time.Time) bool { return true }}, false, 0, CauseBuy},
		{"the sale goes before the buy", Hooks{DemandFound: yes, BuyCalled: func(time.Time) bool { return true }}, false, 0, CauseSale},
		{"the gear goal paid, with the shop", Hooks{GearPaid: yes}, true, 0, CauseGear},
		{"the gear goal paid, no shop", Hooks{GearPaid: yes}, false, 0, CauseNone},
		{"kept items to stash, in the half-speed band", Hooks{Stash: yes}, false, 700, CauseStash},
		{"kept items to stash, not in the band", Hooks{Stash: yes}, false, 500, CauseNone},
		{"the gear goal goes before the sale", Hooks{GearPaid: yes, DemandFound: yes}, true, 0, CauseGear},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := rig(t)
			s.d.Cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{Spawnlist: &datapack.Spawnlist{}}, botclient.DefaultSupplyConfig())
			s.d.Persona.Supply.ReturnLoad = 40
			s.d.World.Self.MaxLoad, s.d.World.Self.Load = 1000, tc.load
			s.d.Hooks = tc.hooks
			if tc.shop {
				s.d.Shop = shop.New(shop.Deps{})
			}
			if got := s.triggers(t0); got != tc.want {
				t.Errorf("cause %d, want %d", got, tc.want)
			}
		})
	}
}
