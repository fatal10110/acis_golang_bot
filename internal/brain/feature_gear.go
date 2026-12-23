package brain

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// The gear feature's entry (docs/new-brain.md section 1 and section 5,
// docs/new-brain/gear.md): the row "gear" of the play table (the errand that wears the
// best carried piece), the errand "gear" (a counted one: a UseItem awaiting its answer,
// which the status does not name), the sent hook "gearSent" of the UseItem it sends, the
// handlers "gearArrival" (a town arrival: the second set's withdrawal is due) and
// "gearUnlinked" (a withdrawal that ended at a keeper with no private link, tried again
// at once), and the wants of the gear tier on the kernel's list of needs.
//
// It sets what the packages below read of it: the shop's, loot's and shots' hooks
// (gear.Wire), the supply trip's GearPaid, the status's PaidTowns, the trip's GearTown,
// and the warehouse's Upgrade, FallsBack, KeepsForSet, SpareSetPiece and QueueSetFetch.
// The hooks of the features above gear (the shadow rental, the exchange, the market's
// listings, the clan's hold) are set by those features in their own wire calls
// (peek[*gear.Gear](b, "gear").Hooks()); a nil one is that feature off.
//
// The gear tier's wants are registered with the layer of gear: the exchange's, which
// the multisell feature registers with a smaller Layer, comes first, then gear, then
// the dyes' (needsAdd, a larger one), as today's order is (docs/new-brain/shop.md).
func init() {
	register(featureEntry{place: "gear", feature: botclient.FeatureGear, tags: []string{"gear"}, wire: wireGear})
}

func wireGear(b *Brain) {
	wh := peek[*warehouse.Warehouse](b, "warehouse")
	tr := peek[*trip.Trip](b, "trip")
	g := valueOf(b, "gear", func() *gear.Gear {
		return gear.New(gear.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Build: func() facts.Build { return b.built },
			Spots: peek[*spots.Spots](b, "spots"), Shots: peek[*shots.Shots](b, "shots"), Pvp: peek[*pvp.Pvp](b, "pvp"),
			Shop: peek[*shop.Shop](b, "shop"), Meter: peek[*usemeter.Meter](b, "usemeter"),
			Trip: tr, SupplyTrip: peek[*supplytrip.SupplyTrip](b, "supplytrip"), Warehouse: wh, Log: b.log,
		})
	})
	g.Wire(peek[*shop.Shop](b, "shop"), peek[*loot.Loot](b, "loot"), peek[*shots.Shots](b, "shots"))
	if wh != nil {
		g.Hooks().Warehouse = wh.Private
	}
	// How the weapon held swings: the world asks it for every swing of the bot's own.
	b.world.SetHeldSwing(g.HeldSwing)
	b.addErrand(g.Errand())
	b.supplyRule(botclient.FeatureGear, "gear", rule{run: g.Rule})
	handleKind(b, "gearArrival", func(facts.TownArrived, time.Time) { g.Arrival() })
	handleKind(b, "gearUnlinked", func(_ facts.SetFetchUnlinked, now time.Time) { g.Unlinked(now) })
	b.supplySent("gearSent", []botclient.ActionKind{botclient.ActUseItem}, g.Sent)
	b.needsList().Add(gearNeeds(g))

	if h := peek[*supplytrip.SupplyTrip](b, "supplytrip").Hooks(); h != nil {
		h.GearPaid = g.GearPaid
	}
	if h := peek[*status.Status](b, "status").Hooks(); h != nil {
		h.PaidTowns = g.PaidTowns
	}
	if h := tr.Hooks(); h != nil {
		h.GearTown = g.GearTown
	}
	if h := wh.Hooks(); h != nil {
		h.Upgrade = func(it botclient.Item) bool {
			w := g.Worn()
			return g.Upgrade(it, &w)
		}
		h.FallsBack, h.KeepsForSet, h.SpareSetPiece = g.FallsBack, g.KeepsForSet, g.SpareSetPiece
		h.QueueSetFetch = g.QueueSetFetch
	}
}

// gearNeeds is gear's provider of the list of needs: the pieces of the plan the adena past the
// gear tier's floor buys (Gear.Wants), each of the gear tier. It is registered with the layer of
// gear and not through needsAdd, which sets the layer of the place: the explicit Layer is what
// holds today's order inside the tier (exchange, gear, dyes, docs/new-brain/shop.md).
func gearNeeds(g *gear.Gear) needs.Provider {
	return needs.Provider{Feature: "gear", Layer: slices.Index(layerOrder, "gear"), Wants: func() []needs.Want { return gearWants(g.Wants()) }}
}

// gearWants are rows as wants of the gear tier, bought one by one (not whole).
func gearWants(rows []gear.BuyRow) []needs.Want {
	out := make([]needs.Want, len(rows))
	for i, r := range rows {
		out[i] = needs.Want{Row: needs.Row{Item: r.Item, Count: r.Count}, Tier: needs.TierGear}
	}
	return out
}
