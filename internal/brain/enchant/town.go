package enchant

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// InTown reports whether the bot stands in a town at now: in the town zone of a town of the
// travel map (the gatekeepers' spawns) holding its ground plan, else within
// botclient.StoreTownRadius of one. The zone carries a town past the circle where it reaches
// farther (Gludio's west part, #974); the circle still holds where it reaches past the
// zone, and for a town with no zone or a map loaded with none. It is not view.InTown, which
// is banded by height. A private copy of the tests of supplytrip and townhops (the present
// brain's inTown, townOf), which one lane replaces (docs/new-brain/enchant.md). Off: false.
func (e *Enchant) InTown(now time.Time) bool {
	if !e.on() || e.d.Cfg == nil || e.d.Cfg.Travel == nil {
		return false
	}
	m := e.d.Cfg.Travel
	if e.towns == nil {
		e.towns = m.Towns()
	}
	at := e.d.World.Self.Position(now)
	for _, z := range m.Zones().Towns {
		if !z.HoldsXY(at.X, at.Y) {
			continue
		}
		for _, t := range e.towns {
			if z.HoldsXY(t.X, t.Y) {
				return true
			}
		}
	}
	for _, t := range e.towns {
		if botclient.Dist2D(at, t) <= botclient.StoreTownRadius {
			return true
		}
	}
	return false
}
