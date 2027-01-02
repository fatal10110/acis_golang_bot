package trip

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// SpotTrip takes the gatekeeper toward spot i, which the bot claimed for a want and would walk to
// from here (a demand claim, #1769), where the path by a landing costs less than the walk: walk time
// at TravelPolicy.SecondPrice, the fare on top, as every trip is priced. One teleport, under the
// guards of PlanQuery; the bot keeps its claim and walks on from the landing. It reports whether it
// planned a trip. It is Hooks.SpotTrip of the spots.
func (t *Trip) SpotTrip(here walk.NavPoint, now time.Time, i int) bool {
	if !t.on() || t.d.Spots == nil {
		return false
	}
	at, ok := t.d.Spots.SpotPoint(i, here)
	if !ok {
		return false
	}
	d, ok := t.d.Spots.NavDistance(here, at)
	if !ok {
		return false
	}
	claimed := func(j int) bool { return j == i }
	return t.PlanQuery(here, now, Query{Tiers: []func(int) bool{claimed}, MaxHops: 1, Under: t.walkCost(d)})
}
