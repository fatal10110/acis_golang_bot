package botclient

import (
	actorplayer "github.com/fatal10110/acis_golang/shared/model/actor/player"
	"github.com/fatal10110/acis_golang/shared/model/location"
)

// Gates is the number of gatekeepers the trip search takes: the standard ones
// (Gatekeepers), then the Seven Signs dungeon ones, which Gate indexes past them.
func (m *TravelMap) Gates() int { return len(m.gatekeepers) + len(m.dungeonGates) }

// RestartPlaces are the places the server's restart point for loc puts a
// character of race played (the class played) and created (the race it was
// created as) in: a restart area's point for that race, else the map region's
// (restart.Table.CalculatedPoint). False for a position with no restart point.
func (m *TravelMap) RestartPlaces(loc location.Location, played, created actorplayer.Race) ([]location.Location, bool) {
	p, ok := m.restarts.CalculatedPoint(loc, played, created)
	return p.Points, ok
}
