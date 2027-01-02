package trip

import (
	"time"

	actorplayer "github.com/fatal10110/acis_golang/shared/model/actor/player"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Where a Scroll of Escape lands, and the town a supply trip is planned from
// (#1077). Two questions have two answers: the nearest town is the town closest
// to walk to, the escape town the one a scroll or a restart puts the bot in.

// scrollOfEscape is the Scroll of Escape, an etc item of type SCROLL that
// teleports the bot to the town its restart point names (botclient's
// scrollOfEscape).
const scrollOfEscape int32 = 736

// EscapeTown is the town a Scroll of Escape, or a restart, takes the bot
// standing at at to (#1077): the travel town by the places it may land in
// (LandingPlaces). A position with none answers the nearest town. Nil without a
// travel map or towns.
func (t *Trip) EscapeTown(at Point) *Point {
	if !t.on() {
		return nil
	}
	if places, ok := t.LandingPlaces(at); ok {
		if town := t.landingTown(places); town != nil {
			return town
		}
	}
	return t.nearestTown(at)
}

// LandingPlaces are the places a Scroll of Escape, or a restart, lands the bot
// standing at at in: the server draws one of the places of the restart point it
// resolves there (restart.Table.CalculatedPoint: a restart area's point for the
// race of the class played, else the map region's, a point banning the race the
// character was created as redirecting). Karma picks another list of the same
// point, not another point, and the list here is the one without. False for a
// position with no restart point, a travel map without them, or trip off; the
// siege and clan hall restart points are the server's own state, which the bot
// does not know.
func (t *Trip) LandingPlaces(at Point) ([]location.Location, bool) {
	if !t.on() || t.d.Cfg.Travel == nil {
		return nil, false
	}
	s := &t.d.World.Self
	created := actorplayer.Race(s.Race)
	played := created
	if race, ok := datapack.ClassRace(s.ClassID); ok {
		played = actorplayer.Race(race)
	}
	loc := location.Location{X: int(at.X), Y: int(at.Y), Z: int(at.Z)}
	return t.d.Cfg.Travel.RestartPlaces(loc, played, created)
}

// landingTown is the town nearest the most of places, the first of them on a
// tie: the server draws one of a restart point's places at random
// (network/restartpoint.go restartDestination), and Rune Township's lie by two
// travel towns. Nil for no place or no town.
func (t *Trip) landingTown(places []location.Location) *Point {
	var best *Point
	count := make(map[Point]int, 2)
	for _, l := range places {
		town := t.nearestTown(Point{X: int32(l.X), Y: int32(l.Y), Z: int32(l.Z)})
		if town == nil {
			return nil
		}
		count[*town]++
		if best == nil || count[*town] > count[*best] {
			best = town
		}
	}
	return best
}

// TripStart is the town a supply trip planned now starts from: the town its
// Scroll of Escape lands in (EscapeTown) when the bot carries one and does not
// walk (Hooks.SupplyWalk), else the town nearest, the one it walks to. Nil
// without a travel map or towns.
func (t *Trip) TripStart() *Point {
	if !t.on() {
		return nil
	}
	at := t.d.World.Self.Move().To()
	if _, ok := t.d.World.Inventory.ByTemplate(scrollOfEscape); ok && !t.supplyWalks() {
		return t.EscapeTown(at)
	}
	return t.nearestTown(at)
}

// PlanGoal sets the supply trip's goal town for its cause (the gear goal's
// town, the sale's, the buy town), planned from the town the trip starts at
// (TripStart). The other causes have none: the trip ends in that town.
func (t *Trip) PlanGoal(now time.Time) {
	if !t.on() || t.hooks.SupplyCause == nil || t.hooks.SetGoal == nil {
		return
	}
	switch t.hooks.SupplyCause() {
	case CauseGear:
		if t.hooks.GearTown != nil {
			t.hooks.SetGoal(t.hooks.GearTown())
		}
	case CauseSale:
		if t.hooks.SaleTown != nil {
			t.hooks.SetGoal(t.hooks.SaleTown(now))
		}
	case CauseBuy:
		if t.hooks.BuyTown != nil {
			t.hooks.SetGoal(t.hooks.BuyTown(now))
		}
	}
}

// WalkInstead turns the supply trip into a walk, its scroll not read or gone
// nowhere. A goal planned from the town the scroll lands in is planned again
// when the walk ends in another one.
func (t *Trip) WalkInstead(now time.Time) {
	if !t.on() {
		return
	}
	if t.hooks.SetWalk != nil {
		t.hooks.SetWalk()
	}
	at := t.d.World.Self.Move().To()
	if escape, walk := t.EscapeTown(at), t.nearestTown(at); escape != nil && walk != nil && *escape != *walk {
		t.PlanGoal(now)
	}
}

// supplyWalks is Hooks.SupplyWalk, false when off.
func (t *Trip) supplyWalks() bool { return t.hooks.SupplyWalk != nil && t.hooks.SupplyWalk() }
