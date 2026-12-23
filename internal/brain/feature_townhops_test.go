package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/idle"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/townhops"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

var townHopsPlaces = []string{"spots", "rest", "orders", "status", "trip", "idle", "supplytrip", "townhops"}

var townHopsFeatures = []botclient.Feature{
	botclient.FeatureTownHops, botclient.FeatureSpots, botclient.FeatureRest, botclient.FeaturePanelOrders,
	botclient.FeatureGatekeeperTrip, botclient.FeatureIdle, botclient.FeatureSupplyTrip,
}

// TestTownHopsEntry holds the entry to its form: the feature TownHops at the
// place townhops with the tag townhops, no always part and no row, handler or
// sent hook; on, it sets the seven hooks the packages below read of it; off, none.
func TestTownHopsEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "townhops" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureTownHops || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"townhops"}) {
		t.Fatalf("the table holds %+v for townhops, want the TownHops feature, no always part, a wire and the tag townhops", entry)
	}
	on := placesRig(t, townHopsPlaces, townHopsFeatures...)
	if peek[*townhops.TownHops](on.b, "townhops") == nil {
		t.Fatal("the persona names townhops and the brain holds none")
	}
	if peek[*trip.Trip](on.b, "trip").Hooks().PlanHop == nil {
		t.Error("the trip's PlanHop is not set")
	}
	if peek[*spots.Spots](on.b, "spots").Hooks().Rotate == nil {
		t.Error("the spots' Rotate is not set")
	}
	if peek[*rest.Rest](on.b, "rest").Hooks().FarmSpell == nil {
		t.Error("rest's FarmSpell is not set")
	}
	if peek[*idle.Idle](on.b, "idle").Hooks().Town == nil {
		t.Error("idle's Town is not set")
	}
	if peek[*status.Status](on.b, "status").Hooks().TownSpell == nil {
		t.Error("the status's TownSpell is not set")
	}
	if peek[*orders.Orders](on.b, "orders").Hooks().ToSpot == nil {
		t.Error("the orders' ToSpot is not set")
	}
	if peek[*supplytrip.SupplyTrip](on.b, "supplytrip").Hooks().FarmOver == nil {
		t.Error("the supply trip's FarmOver is not set")
	}
	if _, ok := on.b.rules.play["townhops"]; ok {
		t.Error("the town hops supply a row")
	}

	off := placesRig(t, townHopsPlaces, townHopsFeatures[1:6]...)
	if peek[*townhops.TownHops](off.b, "townhops") != nil {
		t.Error("a brain whose set lacks townhops holds one")
	}
	if peek[*trip.Trip](off.b, "trip").Hooks().PlanHop != nil || peek[*spots.Spots](off.b, "spots").Hooks().Rotate != nil ||
		peek[*rest.Rest](off.b, "rest").Hooks().FarmSpell != nil || peek[*idle.Idle](off.b, "idle").Hooks().Town != nil ||
		peek[*status.Status](off.b, "status").Hooks().TownSpell != nil || peek[*orders.Orders](off.b, "orders").Hooks().ToSpot != nil {
		t.Error("a hook is set with the feature off")
	}
	// The supply trip on and the town hops off: the trip's rotation cause has no
	// spell to read.
	tripOnly := placesRig(t, townHopsPlaces, townHopsFeatures[1:]...)
	if peek[*supplytrip.SupplyTrip](tripOnly.b, "supplytrip").Hooks().FarmOver != nil {
		t.Error("the supply trip's FarmOver is set with the town hops off")
	}
	// With no supply trip the wire has no hook to set and no value to read.
	noTrip := placesRig(t, townHopsPlaces, slices.DeleteFunc(slices.Clone(townHopsFeatures), func(f botclient.Feature) bool { return f == botclient.FeatureSupplyTrip })...)
	if peek[*supplytrip.SupplyTrip](noTrip.b, "supplytrip") != nil || peek[*townhops.TownHops](noTrip.b, "townhops") == nil {
		t.Error("a persona with no supply trip holds one, or loses the town hops")
	}
}

// TestTownHopsFarmOverIsTheSupplyTrips holds the supply trip's FarmOver to the
// town hops' value (#1446): the farming spell the trip reads is the one the spots'
// Rotate started, over at its end and not before, and an order to a spot starts a
// new one.
func TestTownHopsFarmOverIsTheSupplyTrips(t *testing.T) {
	r := placesRig(t, townHopsPlaces, townHopsFeatures...)
	r.b.cfg.Persona.Town = botclient.TownPolicy{
		HopMin: time.Hour, HopMax: time.Hour, StayMin: time.Minute, StayMax: time.Minute, FarmMin: time.Hour, FarmMax: time.Hour,
	}
	r.b.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "s", MinLevel: 1, MaxLevel: 80, MaximumNPCs: 9}}, 1)
	over := peek[*supplytrip.SupplyTrip](r.b, "supplytrip").Hooks().FarmOver
	sp := peek[*spots.Spots](r.b, "spots").Hooks()
	if over(t0) {
		t.Fatal("the farming spell is over before it started")
	}
	sp.Rotate(t0)                // the town spell starts
	sp.Rotate(t0.Add(time.Hour)) // and ends: the farming spell starts at once
	if started := t0.Add(time.Hour); over(started.Add(time.Hour-time.Second)) || !over(started.Add(time.Hour)) {
		t.Fatalf("the spell's end is not the hour after its start: %v %v", over(started.Add(time.Hour-time.Second)), over(started.Add(time.Hour)))
	}
	peek[*orders.Orders](r.b, "orders").Hooks().ToSpot(t0.Add(3 * time.Hour))
	if over(t0.Add(3 * time.Hour)) {
		t.Error("an order to a spot did not start a new farming spell")
	}
}

// TestTownHopsHooksReadTheRotation holds the hooks to the value they were set
// from: the town spell a rotating bot starts with reads as such through the
// status and rest and the idle's centre, the spots' Rotate advances it into the
// farming spell, and an order to a spot starts the farming spell at once.
func TestTownHopsHooksReadTheRotation(t *testing.T) {
	r := placesRig(t, townHopsPlaces, townHopsFeatures...)
	p := &r.b.cfg.Persona
	p.Town = botclient.TownPolicy{
		HopMin: time.Hour, HopMax: time.Hour, StayMin: time.Minute, StayMax: time.Minute, FarmMin: time.Hour, FarmMax: time.Hour,
	}
	r.b.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "s", MinLevel: 1, MaxLevel: 80, MaximumNPCs: 9}}, 1)
	sp := peek[*spots.Spots](r.b, "spots").Hooks()
	st := peek[*status.Status](r.b, "status").Hooks()
	rs := peek[*rest.Rest](r.b, "rest").Hooks()
	or := peek[*orders.Orders](r.b, "orders").Hooks()

	if !sp.Rotate(t0) || !st.TownSpell() || rs.FarmSpell() {
		t.Fatal("the first decision does not start the town spell")
	}
	if sp.Rotate(t0.Add(time.Minute)) || st.TownSpell() || !rs.FarmSpell() {
		t.Fatal("the town spell over does not start the farming spell")
	}
	// An order to a spot with the farming spell over starts a new one.
	th := peek[*townhops.TownHops](r.b, "townhops")
	later := t0.Add(3 * time.Hour)
	if !th.FarmOver(later) {
		t.Fatal("the farming spell is not over after its hour")
	}
	or.ToSpot(later)
	if th.FarmOver(later) {
		t.Error("ToSpot did not start a new farming spell")
	}
}

// TestChainToSpot holds the shared hook: the one set before is called first and
// the town hops' after it, a nil one is no hook, and neither is dropped.
func TestChainToSpot(t *testing.T) {
	now := t0
	tests := []struct {
		name     string
		prev     bool
		wantCall []string
	}{
		{name: "after the supply trip's", prev: true, wantCall: []string{"prev", "next"}},
		{name: "no hook before it", wantCall: []string{"next"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			var prev func(time.Time)
			if tt.prev {
				prev = func(got time.Time) {
					if !got.Equal(now) {
						t.Error("prev got another time")
					}
					calls = append(calls, "prev")
				}
			}
			chainToSpot(prev, func(time.Time) { calls = append(calls, "next") })(now)
			if !slices.Equal(calls, tt.wantCall) {
				t.Fatalf("calls %v, want %v", calls, tt.wantCall)
			}
		})
	}
}
