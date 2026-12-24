package view

import "github.com/fatal10110/acis_golang_bot/internal/botclient"

// TownOf is the town at lies in, the one test of being in town of the new brain:
// the town of towns (a gatekeeper's place, TravelMap.Towns) whose town zone
// (zones/TownZone.xml) holds at's ground plan, else the town nearest to at within
// botclient.StoreTownRadius; false outside every town and with no travel map. A
// zone carries a town past the circle where it reaches farther (Gludio's west
// part: its gates stand 4,000 and more from its gatekeeper, #974); the circle
// still holds where it reaches past the zone, and for a town with no zone or a map
// loaded with none. Zone first, then circle. It is not InTown, which tests the
// zones of one named town banded by height.
//
// towns is m.Towns(), which the caller reads once: it merges the gatekeepers on
// every call. It replaces Brain.townOf and Brain.inTown, and the copies of
// supplytrip, townhops, shop, enchant and party.
func TownOf(m *botclient.TravelMap, towns []botclient.Point, at botclient.Point) (botclient.Point, bool) {
	if m == nil {
		return botclient.Point{}, false
	}
	for _, z := range m.Zones().Towns {
		if !z.HoldsXY(at.X, at.Y) {
			continue
		}
		var best botclient.Point
		found := false
		for _, t := range towns {
			if z.HoldsXY(t.X, t.Y) && (!found || botclient.Dist2D(at, t) < botclient.Dist2D(at, best)) {
				best, found = t, true
			}
		}
		if found {
			return best, true
		}
	}
	var nearest *botclient.Point
	for i := range towns {
		if nearest == nil || botclient.Dist2D(at, towns[i]) < botclient.Dist2D(at, *nearest) {
			nearest = &towns[i]
		}
	}
	if nearest == nil || botclient.Dist2D(at, *nearest) > botclient.StoreTownRadius {
		return botclient.Point{}, false
	}
	return *nearest, true
}
