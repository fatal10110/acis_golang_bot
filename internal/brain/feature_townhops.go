package brain

import (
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
)

// The town hops' entry (docs/new-brain.md section 1; docs/new-brain/townhops.md):
// no rule, no handler and no sent hook, as the hop's frames are rule "travel"'s.
// It builds the value and sets the facts the packages below read of it: the
// trip's hop planner, the spots' town spell, rest's farming spell, idle's town
// centre, the status's town spell and the town part of the orders' ToSpot, which
// it chains behind the supply trip's. The supply trip's farmOver is wired the
// other way: the supply trip sits below this feature, so this entry sets it
// (supplytrip.Hooks.FarmOver, #1446): the trip's rotation cause.
func init() {
	register(featureEntry{place: "townhops", feature: botclient.FeatureTownHops, tags: []string{"townhops"}, wire: wireTownHops})
}

func wireTownHops(b *Brain) {
	tr, sp, st := peek[*trip.Trip](b, "trip"), peek[*spots.Spots](b, "spots"), peek[*status.Status](b, "status")
	th := valueOf(b, "townhops", func() *townhops.TownHops {
		return townhops.New(townhops.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Rand: b.rng,
			Trip: tr, Spots: sp, Status: st,
		})
	})
	if h := tr.Hooks(); h != nil {
		h.PlanHop = th.PlanHop
	}
	if h := sp.Hooks(); h != nil {
		h.Rotate = th.Rotate
	}
	if h := peek[*rest.Rest](b, "rest").Hooks(); h != nil {
		h.FarmSpell = th.FarmSpell
	}
	if h := peek[*idle.Idle](b, "idle").Hooks(); h != nil {
		h.Town = th.Town
	}
	if h := st.Hooks(); h != nil {
		h.TownSpell = th.TownSpell
	}
	if h := peek[*orders.Orders](b, "orders").Hooks(); h != nil {
		h.ToSpot = chainToSpot(h.ToSpot, th.FarmNow)
	}
	// A nil supply trip is a persona with no supply trip: no hook to set.
	if h := peek[*supplytrip.SupplyTrip](b, "supplytrip").Hooks(); h != nil {
		h.FarmOver = th.FarmOver
	}
}

// chainToSpot is the orders' ToSpot with prev called first, the hook a feature
// below this one set (the supply trip's, which ends the town preparation gate,
// the present goToSpot's order), then next: the hook is shared, so no feature
// overwrites another's. A nil prev is no hook set.
func chainToSpot(prev, next func(time.Time)) func(time.Time) {
	return func(now time.Time) {
		if prev != nil {
			prev(now)
		}
		next(now)
	}
}
