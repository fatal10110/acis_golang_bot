package enchant

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// InTown reports whether the bot stands in a town at now (view.TownOf: the town zone of a
// town of the travel map, then the circle of botclient.StoreTownRadius; it is no height
// band). Off: false.
func (e *Enchant) InTown(now time.Time) bool {
	if !e.on() || e.d.Cfg == nil || e.d.Cfg.Travel == nil {
		return false
	}
	m := e.d.Cfg.Travel
	if e.towns == nil {
		e.towns = m.Towns()
	}
	_, ok := view.TownOf(m, e.towns, e.d.World.Self.Position(now))
	return ok
}
