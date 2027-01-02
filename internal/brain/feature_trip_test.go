package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// tripRig is a brain with the places status, spots and trip, a travel map of
// one gatekeeper and the persona that names the trip and the spots.
func tripRig(t *testing.T) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Persona = personaOf(botclient.FeatureGatekeeperTrip, botclient.FeatureSpots)
	cfg.Persona.Travel = botclient.TravelPolicy{MaxPrice: 50000, Gap: 5 * 60e9, SecondPrice: 10}
	cfg.AttachLink()
	const keeper = int32(30006)
	cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		NPCs: map[int32]datapack.NPC{keeper: {ID: keeper, Type: "Gatekeeper"}},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "towns", Spawns: []datapack.Spawn{
			{NPCID: keeper, Positions: []datapack.Position{{X: 2000}}},
		}}}},
		Teleports: travel.TeleportTable{int(keeper): {{Kind: travel.KindStandard, PriceID: 57, PriceCount: 100, Location: location.Location{X: 90000}}}},
	}, botclient.DefaultSupplyConfig())
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains([]string{"spots", "status", "trip"}, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r
}

// TestTripEntry holds the entry to its form: the place trip with the tag trip
// and the gatekeeper trip's feature, and what it supplies and sets for the
// packages below: the handlers of the page, the warp and the claimed spot, and
// the planners, the active trip and the fare wait of the spots and the
// status's trip.
func TestTripEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "trip" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureGatekeeperTrip || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"trip"}) {
		t.Fatalf("the table holds %+v for trip, want the gatekeeper trip's feature, no always part, a wire and the tag trip", entry)
	}
	r := tripRig(t)
	tr := peek[*trip.Trip](r.b, "trip")
	if tr == nil {
		t.Fatal("the trip is not wired")
	}
	for _, name := range []string{"tripPage", "gatekeeperFlag", "tripWarp", "onwardEnd", "ownWarp"} {
		if _, ok := r.b.lists.handlers[name]; !ok {
			t.Errorf("handler %q is not registered", name)
		}
	}
	if _, ok := r.b.sends.hooks["tripSent"]; !ok {
		t.Error("the sent hook tripSent is not supplied")
	}
	h := peek[*spots.Spots](r.b, "spots").Hooks()
	if h.PlanTrip == nil || h.StarterTrip == nil || h.LowerTrip == nil || h.SpotTrip == nil || h.TripActive == nil || h.Onward == nil || h.UnpaidUntil == nil || h.Claimed == nil {
		t.Errorf("the spots' trip hooks are not all set: %+v", h)
	}
	if peek[*status.Status](r.b, "status").Hooks().TripActive == nil {
		t.Error("the status's trip hook is not set")
	}
}

// TestTripEndsOnTheOwnWarp holds the kernel's ownWarp emitter and the trip's end
// on it: the bot's own loading-screen teleport ends the trip, keeping its onward
// count; a correction in place or another's teleport does not.
func TestTripEndsOnTheOwnWarp(t *testing.T) {
	r := tripRig(t)
	tr := peek[*trip.Trip](r.b, "trip")
	events := func(e botclient.TeleportToLocation) {
		t.Helper()
		if err := r.b.events([]botclient.Event{e}, t0); err != nil {
			t.Fatal(err)
		}
	}
	tr.Begin(0, botclient.Destination{})
	tr.SetOnward(2)
	events(botclient.TeleportToLocation{ObjectID: self + 1})
	events(botclient.TeleportToLocation{ObjectID: self, Fast: true})
	if !tr.Active() {
		t.Fatal("another's teleport or a correction in place ended the trip")
	}
	events(botclient.TeleportToLocation{ObjectID: self, Pos: botclient.Point{X: 90000}})
	if tr.Active() || tr.Onward() != 2 {
		t.Errorf("after the own warp: active %v, onward %d, want the trip ended with its onward count", tr.Active(), tr.Onward())
	}
}

// TestTripEndsItsPathOnAClaim holds the derived event of a spot claimed after a
// landing, which the spots emit through their Claimed hook.
func TestTripEndsItsPathOnAClaim(t *testing.T) {
	r := tripRig(t)
	tr := peek[*trip.Trip](r.b, "trip")
	tr.SetOnward(3)
	peek[*spots.Spots](r.b, "spots").Hooks().Claimed()
	if tr.Onward() != 0 {
		t.Errorf("onward = %d after a claim, want 0", tr.Onward())
	}
	tr.SetOnward(3)
	r.b.emit(facts.SpotClaimed{}, t0)
	if tr.Onward() != 0 {
		t.Errorf("onward = %d after the derived event, want 0", tr.Onward())
	}
}
