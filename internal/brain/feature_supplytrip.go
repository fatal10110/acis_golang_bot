package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/deathpenalty"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
)

// The supply trip's entry (docs/new-brain.md section 1 and section 5,
// docs/new-brain/supplytrip.md): the rows "escape" (the hold from the Scroll of
// Escape's read to the teleport) and "supply" (the trip home), the errand
// "supply", the handler "supplyWarp" of the bot's own warp (the trip's end and the
// arrival in town), the sent hook "supplyTripSent" of the Scroll's use, and the
// start that arms the town preparation unless a spot is held. The derived event
// TownArrived is the arrival the features that start their town work handle.
//
// It sets what the packages below read of it: combat's Escaping, spots'
// Preparing, status's and usemeter's PrepArmed, orders' ToSpot (chained: townhops sets it
// too), death's TripActive and Revived, the trip's goal town hooks and the shop's
// LoadSendsHome and SupplyActive. The hooks of the features above the supply trip (market, gear,
// townhops, workshop, warehouse) are set by those features in their own wire calls
// (peek[*supplytrip.SupplyTrip](b, "supplytrip").Hooks()); a nil one is that
// feature off.
func init() {
	register(featureEntry{place: "supplytrip", feature: botclient.FeatureSupplyTrip, tags: []string{"supplytrip"}, wire: wireSupplyTrip})
}

func wireSupplyTrip(b *Brain) {
	tr := peek[*trip.Trip](b, "trip")
	s := valueOf(b, "supplytrip", func() *supplytrip.SupplyTrip {
		return supplytrip.New(supplytrip.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Walker: b.walker(),
			Spots: peek[*spots.Spots](b, "spots"), Status: peek[*status.Status](b, "status"), Trip: tr,
			Meter: peek[*usemeter.Meter](b, "usemeter"), Shots: peek[*shots.Shots](b, "shots"),
			Shop: peek[*shop.Shop](b, "shop"), Deathpenalty: peek[*deathpenalty.Deathpenalty](b, "deathpenalty"),
			Death:    peek[*death.Death](b, "death"),
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics),
			Stand:    b.sitStand().Action, StoodAt: b.stoodAt,
			Arrived: func(now time.Time) { b.emit(facts.TownArrived{}, now) },
		})
	})
	b.addErrand(s.Errand(b.clock.Now))
	// A raised bot's recall (death's rule "leave") holds with the trip's: the row
	// is above "guard", "heal", "servitor" and "raise".
	b.supplyRule(botclient.FeatureSupplyTrip, "escape", rule{run: func(now time.Time) (botclient.Action, bool) {
		a, hold := s.EscapeRule(now)
		return a, hold || peek[*death.Death](b, "death").Recalling(now)
	}})
	b.supplyRule(botclient.FeatureSupplyTrip, "supply", rule{run: s.Rule})
	// Orders' start ran first and applied the standing order: a login prepares
	// before it leaves for a spot, unless one is held.
	b.starts = append(b.starts, s.Start)
	// Before tripWarp ends the gatekeeper trip: the supply trip reads the count of
	// teleports the planned path takes after this one, which the trip keeps, and
	// the flag gatekeeperFlag set.
	handleKind(b, "supplyWarp", func(e facts.OwnWarp, now time.Time) { s.Warped(e, now, b.rec.Gatekeeper) })
	b.supplySent("supplyTripSent", []botclient.ActionKind{botclient.ActUseItem}, s.Sent)

	if h := peek[*combat.Combat](b, "combat").Hooks(); h != nil {
		// A raised bot's recall (death's rule "leave") holds the fight as the
		// trip's does.
		h.Escaping = func(now time.Time) bool {
			return s.Escaping(now) || peek[*death.Death](b, "death").Recalling(now)
		}
	}
	if h := peek[*spots.Spots](b, "spots").Hooks(); h != nil {
		h.Preparing = s.Preparing
	}
	// Status reads the flag as it is, as the present brain's spotWhy and statusErrand
	// do: only the rule "spot" asks Preparing, which opens the gate.
	if h := peek[*status.Status](b, "status").Hooks(); h != nil {
		h.Preparing = s.PrepArmed
	}
	if h := peek[*usemeter.Meter](b, "usemeter").Hooks(); h != nil {
		h.PrepArmed = s.PrepArmed
	}
	if h := peek[*orders.Orders](b, "orders").Hooks(); h != nil {
		prev := h.ToSpot
		h.ToSpot = func(now time.Time) {
			s.ToSpot(now)
			if prev != nil {
				prev(now)
			}
		}
	}
	if h := peek[*death.Death](b, "death").Hooks(); h != nil {
		h.TripActive, h.Revived = s.Active, s.Arm
	}
	if h := tr.Hooks(); h != nil {
		h.SupplyCause, h.SupplyWalk, h.SetGoal, h.SetWalk = s.TripCause, s.Walks, s.SetGoal, s.SetWalk
	}
	if h := peek[*shop.Shop](b, "shop").Hooks(); h != nil {
		h.LoadSendsHome, h.SupplyActive = s.LoadSendsHome, s.Active
	}
}
