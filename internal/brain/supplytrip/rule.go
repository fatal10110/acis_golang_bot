package supplytrip

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// EscapeRule is rule "escape", the escaping hold: from the Scroll of Escape's UseItem
// until the teleport or the recall's end, every later rule that moves, attacks,
// loots, casts or clicks is held, since the server queues a move or a cast sent
// mid-cast and runs it at the cast's end, after the teleport (network/movement.go
// tryLiveMoveTo). Damage does not break the recall (cast/controller.go:
// InterruptOnDamage stops magic casts only). A recall that ended with no teleport
// sends the trip walking. Off: no hold.
func (s *SupplyTrip) EscapeRule(now time.Time) (botclient.Action, bool) {
	return botclient.Action{}, s.Escaping(now)
}

// Escaping reports whether the escaping hold runs at now: the recall cast runs, or
// less than escapeRetry has passed since its end (escapeWait), the
// TeleportToLocation landing just after it, or since the UseItem when no cast
// started (a refusal). Past that, the trip walks. Off: false (combat's
// Hooks.Escaping).
func (s *SupplyTrip) Escaping(now time.Time) bool {
	if !s.on() || s.escapeAt.IsZero() {
		return false
	}
	self := &s.d.World.Self
	if self.Casting(now) || now.Sub(escapeWait(s.escapeAt, self.CastEnd())) < escapeRetry {
		return true
	}
	s.escapeAt = time.Time{}
	s.walkInstead(now)
	return false
}

// escapeWait is when the wait for a recall asked at asked counts from: the end of
// the recall cast when one ran after it (the server teleports when the cast
// completes, so the TeleportToLocation lands just after castEnd), else when it was
// asked.
func escapeWait(asked, castEnd time.Time) time.Time {
	if castEnd.After(asked) {
		return castEnd
	}
	return asked
}

// Rule is rule "supply": a farmer at its spot whose triggers hold (due) releases the
// spot to the registry and goes home. With a Scroll of Escape it waits for a safe
// moment, no attacker (view.SafeToEscape), stands up and reads it; the escaping hold
// (rule "escape") takes over until the teleport, which ends the trip. With no
// scroll, with no safe moment within Supply.SafeWait, or after a recall that took it
// nowhere, it walks to the nearest town (walkHome), or takes a gatekeeper when it
// cannot walk there (planTown). A trip for the gear goal that another town sells, or
// a restock or load trip carrying a sale scroll only another board town's workshop
// buys, or a customer sale's claim in the board town it was posted in, goes on there
// by gatekeeper from where the recall lands or the walk starts (towardGoal). Every
// goal is planned from the town the trip starts in: the one the scroll lands in,
// else the one it walks to (Trip.PlanGoal). Back in town the spot rule picks again,
// as at a level-up. Off: no row.
func (s *SupplyTrip) Rule(now time.Time) (botclient.Action, bool) {
	if !s.on() {
		return botclient.Action{}, false
	}
	self := &s.d.World.Self
	if !s.Active() {
		cause := s.due(now)
		if cause == CauseNone {
			return botclient.Action{}, false
		}
		s.since, s.cause = now, cause
		s.d.Trip.PlanGoal(now)
		if cause == CauseSale && s.d.Hooks.DemandTripped != nil {
			s.d.Hooks.DemandTripped(now)
		}
		s.d.Spots.Leave()
	}
	if s.walk {
		return s.walkHome(now)
	}
	if !s.escapeAt.IsZero() {
		return botclient.Action{}, true
	}
	it, ok := s.d.World.Inventory.ByTemplate(scrollOfEscape)
	if !ok {
		s.walkInstead(now)
		return s.walkHome(now)
	}
	if !view.SafeToEscape(s.d.World, now) {
		if now.Sub(s.since) >= s.d.Persona.Supply.SafeWait {
			s.walkInstead(now)
			return s.walkHome(now)
		}
		return botclient.Action{}, true
	}
	switch {
	case self.Sitting:
		return s.stand(now), true
	case self.Casting(now) || now.Sub(s.stoodAt()) < storeStandSettle:
		// The server queues an item cast behind a cast or a stand-up
		// (item_skill_cast.go itemAICastBusy): wait them out.
		return botclient.Action{}, true
	}
	return view.UseItemAction(it), true
}

func (s *SupplyTrip) stand(now time.Time) botclient.Action {
	if s.d.Stand == nil {
		return botclient.Action{}
	}
	return s.d.Stand(now)
}

func (s *SupplyTrip) stoodAt() time.Time {
	if s.d.StoodAt == nil {
		return time.Time{}
	}
	return s.d.StoodAt()
}

// Sent records the supply trip's Scroll of Escape going out at now (the sent hook
// supplyTripSent). It does not change whether the trip is active. Off: nothing.
func (s *SupplyTrip) Sent(a botclient.Action, now time.Time) {
	if s.Active() && a.Kind() == botclient.ActUseItem && a.Item() == scrollOfEscape {
		s.escapeAt = now
	}
}

// Warped is the handler supplyWarp of the bot's own warp (the derived event OwnWarp):
// a correction in place (Fast) is none, and the loading-screen teleport is the
// recall's landing in town, the gatekeeper trip's last landing, or a teleport of
// another cause (a restart, a GM) that took it elsewhere. gk reports that the travel
// errand's trip was waiting for its teleport (Record.Gatekeeper), and the trip's
// Onward how many teleports its path takes after it: a gatekeeper trip's landing on
// the way does not end the trip, which plans its next teleport from there. A Scroll
// of Escape landing short of the goal town goes on from there (walkHome, towardGoal)
// instead of arriving. The landing of the Scroll of Escape that went out (escapeAt),
// or the gatekeeper trip's, is the arrival in town (Arrival). A restart arms the gate
// through its Revive instead. It runs before the trip's own tripWarp, which ends the
// trip and resets that count. Off: nothing.
func (s *SupplyTrip) Warped(e facts.OwnWarp, now time.Time, gk bool) {
	if !s.on() || !s.Active() || e.Fast {
		return
	}
	onward := s.d.Trip.Onward()
	if !s.gate && !s.escapeAt.IsZero() && s.goal != (Point{}) && botclient.Dist2D(s.d.World.Self.Position(now), s.goal) > botclient.StoreTownRadius {
		s.escapeAt, s.walk = time.Time{}, true
		return
	}
	if s.gate && gk && onward > 0 {
		return
	}
	landed := !s.escapeAt.IsZero() || s.gate && gk
	s.end(now)
	if landed {
		s.Arrival(now)
	}
}

// walkHome walks the trip to the town nearest where it started walking (the travel
// map's towns, by their gatekeeper) and ends it on arrival (Arrival). A town out of
// walking reach (onFoot), or one the walker answers unreachable (its own
// gatekeepers then shunned, shunTown), sends it to a gatekeeper (planTown, gateHome);
// with no trip to take either, a town out of reach is walked to all the same (the
// walker decides), and one it cannot walk to ends the trip there: the bot farms on
// and tries again after supplyTripGap. A trip fetching the gear goal from another
// town takes a gatekeeper trip there instead (towardGoal), from where it starts
// walking or, with none to take from there, from the town it walks to; with none from
// there either it arrives in that town.
func (s *SupplyTrip) walkHome(now time.Time) (botclient.Action, bool) {
	if s.gate {
		return s.gateHome(now)
	}
	if s.town == (Point{}) {
		if s.towardGoal(now) {
			return s.gateHome(now)
		}
		at := s.d.World.Self.Position(now)
		t := s.nearestTown(at)
		if t == nil {
			s.giveUp(errand.StepStart, errand.ReasonNoPath)
			s.end(now)
			return botclient.Action{}, false
		}
		s.town = *t
		if !s.onFoot(at, s.town) && s.planTown(now) {
			return s.gateHome(now)
		}
	}
	if s.d.Walker == nil {
		s.end(now)
		return botclient.Action{}, false
	}
	a, st := s.d.Walker.GoTo(s.town, townArrive, walk.Place, now)
	switch st {
	case walk.Walking:
		return a, true
	case walk.Unreachable:
		s.shunTown(now)
		if s.planTown(now) {
			return s.gateHome(now)
		}
	case walk.Arrived:
		if s.towardGoal(now) {
			return s.gateHome(now)
		}
	}
	s.end(now)
	if st == walk.Arrived {
		s.Arrival(now)
	} else {
		// Unreachable, with no gatekeeper trip to take.
		s.giveUp(errand.StepWalk, errand.ReasonUnreachable)
	}
	return botclient.Action{}, false
}

// shunTown shuns, for trip.ShunFor, the travel map's gatekeepers within townArrive of
// the supply trip's town, which the walker answered unreachable: the town is a
// gatekeeper's spawn (TravelMap.Towns), so a walk to one of them ends where the walk
// home did, and a gatekeeper trip planned from it would fail at its first leg.
func (s *SupplyTrip) shunTown(now time.Time) {
	if s.d.Cfg == nil || s.d.Cfg.Travel == nil {
		return
	}
	for gi, g := range s.d.Cfg.Travel.GatekeeperList() {
		if botclient.Dist2D(g.At(), s.town) > townArrive {
			continue
		}
		s.d.Trip.Shun(gi, now.Add(trip.ShunFor))
	}
}

// onFoot reports whether the bot at at is in walking reach of town: within
// Spots.MaxTravel in straight line, as the trip search walks, and both ends on the
// navigation in one SCC (Spots.NavDistance). Farther it is never on foot; within,
// off the navigation the walker decides.
func (s *SupplyTrip) onFoot(at, town Point) bool {
	reach := int64(s.d.Persona.Spots.MaxTravel)
	if horizontal2(at, town) > reach*reach {
		return false
	}
	if s.d.Walker == nil || s.d.Walker.Nav() == nil {
		return true
	}
	from, ok := s.d.Walker.Locate(at)
	if !ok {
		return true
	}
	to, ok := s.locatePlace(town)
	if !ok {
		return true
	}
	_, ok = s.d.Spots.NavDistance(from, to)
	return ok
}

// locatePlace is the walker's Locate for a static place, the same for every bot (a
// town's gatekeeper): the hierarchy's place table answers it after the first time.
func (s *SupplyTrip) locatePlace(p Point) (walk.NavPoint, bool) {
	cell, ok := s.d.Walker.Plan().Locate(toLoc(p))
	if !ok {
		return walk.NavPoint{}, false
	}
	m, err := s.d.Walker.Nav().Hier.LocatePlace(cell)
	if err != nil {
		return walk.NavPoint{}, false
	}
	p.Z = int32(cell.Z)
	return walk.NavPoint{At: p, M: m}, true
}

// planTown plans the supply trip's gatekeeper trip from where the bot stands
// (Trip.PlanPath): the cheapest path whose last teleport lands in the trip's town,
// else in any town of the travel map within Wander of a spot of its level (FarmsNear:
// none that strands it), within Travel.MaxPrice and the adena carried, and after
// Travel.Gap since the last trip unless a landing on the way plans the next teleport.
// It reports whether it planned one, and marks the trip a gatekeeper's.
func (s *SupplyTrip) planTown(now time.Time) bool {
	tr := s.d.Trip
	if tr == nil || s.d.Walker == nil {
		return false
	}
	here, ok := s.d.Walker.Locate(s.d.World.Self.Position(now))
	if !ok {
		return false
	}
	onward := tr.Onward()
	if !tr.PlanPath(here, now, []Point{s.town}, botclient.StoreTownRadius) {
		tr.SetOnward(onward)
		farms := slices.DeleteFunc(slices.Clone(s.travelTowns()), func(t Point) bool { return !tr.FarmsNear(t) })
		if len(farms) == 0 || !tr.PlanPath(here, now, farms, botclient.StoreTownRadius) {
			return false
		}
	}
	s.gate = true
	return true
}

// towardGoal plans the supply trip's gatekeeper trip from where the bot stands to the
// goal's town (goal: the gear goal's, or the sale scrolls') when it stands in none of
// its towns: the cheapest path whose last teleport lands there (Trip.PlanPath, within
// Travel.MaxPrice, the adena carried and Travel.Gap). It reports whether it planned
// one, and makes the goal's town the trip's, the trip a gatekeeper's (gateHome).
func (s *SupplyTrip) towardGoal(now time.Time) bool {
	tr := s.d.Trip
	at := s.d.World.Self.Position(now)
	if tr == nil || s.d.Walker == nil || s.goal == (Point{}) || botclient.Dist2D(at, s.goal) <= botclient.StoreTownRadius {
		return false
	}
	here, ok := s.d.Walker.Locate(at)
	if !ok {
		return false
	}
	onward := tr.Onward()
	if !tr.PlanPath(here, now, []Point{s.goal}, botclient.StoreTownRadius) {
		tr.SetOnward(onward)
		return false
	}
	s.town, s.gate = s.goal, true
	return true
}

// gateHome runs the supply trip's gatekeeper trip through the travel errand
// (Trip.Rule), and plans the next teleport after a landing on the way. A trip that
// ends with no teleport (refused, a gatekeeper no route reaches) and no next one to
// plan ends the supply trip: the bot farms on and tries again after supplyTripGap. In
// a fight the errand yields.
func (s *SupplyTrip) gateHome(now time.Time) (botclient.Action, bool) {
	tr := s.d.Trip
	if !tr.Active() && !s.planTown(now) {
		s.giveUp(errand.StepStart, errand.ReasonNoPath)
		s.end(now)
		return botclient.Action{}, false
	}
	// Read before Rule: ending its trip resets the step.
	sent := tr.Gone()
	a, ok := tr.Rule(now)
	if !ok && !tr.Active() {
		// The travel errand records its own give-up with the cause; this one is the
		// supply trip it ends.
		step, why := errand.StepTalk, errand.ReasonNoPath
		if sent {
			step, why = errand.StepRequest, errand.ReasonUnanswered
		}
		s.giveUp(step, why)
		s.end(now)
	}
	return a, ok
}

// travelTowns are the travel map's towns, read once.
func (s *SupplyTrip) travelTowns() []Point {
	if s.towns == nil && s.d.Cfg != nil && s.d.Cfg.Travel != nil {
		s.towns = s.d.Cfg.Travel.Towns()
	}
	return s.towns
}

// horizontal2 is the squared horizontal distance between a and b.
func horizontal2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}

// toLoc is p as the navigation's location.
func toLoc(p Point) location.Location {
	return location.Location{X: int(p.X), Y: int(p.Y), Z: int(p.Z)}
}
