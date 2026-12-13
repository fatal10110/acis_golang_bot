package botclient

import (
	"time"

	actorplayer "github.com/fatal10110/acis_golang/shared/model/actor/player"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Where a Scroll of Escape lands, and the town a supply trip is planned from
// (#1077). Two questions have two answers: nearestTown is the town closest to
// walk to, escapeTown the one a scroll or a restart puts the bot in.

// restartTable is the datapack's restart points and areas as the server's
// table of them (shared model/restart), without what only the server reads.
func restartTable(points []datapack.RestartPoint, areas []restart.Area) restart.Table {
	t := restart.Table{Areas: areas, Points: make([]restart.Point, len(points))}
	for i, p := range points {
		tiles := make([]location.Point, len(p.Tiles))
		for j, m := range p.Tiles {
			tiles[j] = location.Point{X: m.X, Y: m.Y}
		}
		t.Points[i] = restart.Point{
			Name: p.Name, Points: p.Spawns, MapRegions: tiles,
			HasBannedRace: p.HasBannedRace, BannedRace: p.BannedRace, BannedPoint: p.BannedPoint,
		}
	}
	return t
}

// escapeTown is the town a Scroll of Escape, or a restart, takes the bot
// standing at at to: the travel town by the places of the restart point the
// server resolves there (restart.Table.CalculatedPoint: a restart area's
// point for the race of the class played, else the map region's, a point
// banning the race the character was created as redirecting). Karma picks
// another list of the same point, not another point. A position with no
// restart point, or a travel map without them, answers the nearest town; the
// siege and clan hall restart points are the server's own state, which the
// bot does not know. Nil without a travel map or towns.
func (b *Brain) escapeTown(at Point) *Point {
	if m := b.cfg.Travel; m != nil {
		s := &b.world.Self
		created := actorplayer.Race(s.Race)
		played := created
		if race, ok := datapack.ClassRace(s.ClassID); ok {
			played = actorplayer.Race(race)
		}
		loc := location.Location{X: int(at.X), Y: int(at.Y), Z: int(at.Z)}
		if p, ok := m.restarts.CalculatedPoint(loc, played, created); ok {
			if t := b.landingTown(p.Points); t != nil {
				return t
			}
		}
	}
	return b.nearestTown(at)
}

// landingTown is the town nearest the most of places, the first of them on a
// tie: the server draws one of a restart point's places at random
// (network/restartpoint.go restartDestination), and Rune Township's lie by
// two travel towns. Nil for no place or no town.
func (b *Brain) landingTown(places []location.Location) *Point {
	var best *Point
	count := make(map[Point]int, 2)
	for _, l := range places {
		t := b.nearestTown(Point{X: int32(l.X), Y: int32(l.Y), Z: int32(l.Z)})
		if t == nil {
			return nil
		}
		count[*t]++
		if best == nil || count[*t] > count[*best] {
			best = t
		}
	}
	return best
}

// tripStart is the town a supply trip planned now starts from: the town its
// Scroll of Escape lands in (escapeTown) when the bot carries one and does
// not walk, else the town nearest, the one it walks to (walkHome). Nil
// without a travel map or towns.
func (b *Brain) tripStart() *Point {
	at := b.world.Self.move.to
	if _, ok := b.world.Inventory.ByTemplate(scrollOfEscape); ok && !b.supplyTrip.walk {
		return b.escapeTown(at)
	}
	return b.nearestTown(at)
}

// planGoal sets the supply trip's goal town for its cause (gearTown,
// saleTown, buyTown), planned from the town the trip starts at (tripStart).
// The other causes have none: the trip ends in that town.
func (b *Brain) planGoal(now time.Time) {
	v := &b.supplyTrip
	switch v.cause {
	case causeGear:
		v.goal, _ = b.gearTown()
	case causeRunOut, causePotions, causeLoad, causeStash, causeSale:
		v.goal = b.saleTown(now)
	case causeBuy:
		v.goal, _ = b.buyTown(now)
	}
}

// walkInstead turns the supply trip into a walk, its scroll not read or gone
// nowhere. A goal planned from the town the scroll lands in is planned again
// when the walk ends in another one.
func (b *Brain) walkInstead(now time.Time) {
	b.supplyTrip.walk = true
	at := b.world.Self.move.to
	if escape, walk := b.escapeTown(at), b.nearestTown(at); escape != nil && walk != nil && *escape != *walk {
		b.planGoal(now)
	}
}
