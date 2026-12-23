package gear

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Point is botclient's, named here for the signatures.
type Point = botclient.Point

// The gear goal's town (#880, docs/items.md section 7): the gear plan ranks every piece
// a spawned merchant sells (TravelMap.ShopGear), whichever town sells it, and a supply
// trip fetching the goal goes to that town.

// gearTown is the town a supply trip fetches the gear goal (ShopGoal) from, and whether
// the adena past the gear tier's floor pays the goal there (GearPaid), the goal fitting
// under the half-speed band on top of the load carried (loadFits) as Wants requires. A
// piece got at an exchange list stands for the gear ingredients merchants sell
// (Hooks.MerchantGoal).
//
// The town is the zero point for the town the trip starts at (Trip.TripStart: where the
// bot's Scroll of Escape lands, else the town it walks to) when that town sells the goal
// (townSells), or no town of the travel map does. Else it is the town selling the goal
// its gatekeepers take the bot to for the least adena (Trip.TownFare), and that fare is
// paid from the adena too, with the way back to a spot of its level (Trip.WayBack,
// #915): a town with none within Wander keeps the fare from there to one that has, so
// the purchase does not leave a low-level bot broke in a town it cannot farm from. A goal
// no town the gatekeepers reach sells (no fare within Travel.MaxPrice, or a bot with
// karma, which takes no gatekeeper), or sold only in towns with no way back, is not
// paid.
//
// With no gear goal paid, the trip goes to a list's NPC instead: a shadow rental due,
// then a planned exchange ready (Hooks.MultisellTown, #913, #925).
func (g *Gear) gearTown() (town Point, paid bool) {
	if !g.on() || !g.d.Persona.Gear.Buy || g.travel() == nil {
		return Point{}, false
	}
	if town, paid = g.goalTown(); paid {
		return town, true
	}
	if h := g.d.Hooks.MultisellTown; h != nil {
		if t, ok := h(); ok {
			return t, true
		}
	}
	return town, false
}

// GearTown is the town a supply trip fetches the gear goal from (the trip's
// Hooks.GearTown): the zero point for the town the trip starts at. Off: the zero point.
func (g *Gear) GearTown() Point {
	town, _ := g.gearTown()
	return town
}

// GearPaid reports whether the adena the bot carries past the gear tier's floor pays its
// merchant gear goal at the cheapest base prices (ShopGoal: a piece only stores sell
// never sends it to town) and the gatekeepers' fare to the town that sells it, and the
// goal fits under the half-speed band on top of the load it carries now (loadFits), as
// Wants requires: a goal it would not buy never sends it to town. With no gear goal
// paid, a shadow rental due or a ready exchange paid with the fare to its NPC's town
// counts too (Hooks.MultisellTown). It is the supply trip's Hooks.GearPaid. Off: false.
func (g *Gear) GearPaid() bool {
	_, paid := g.gearTown()
	return paid
}

// goalTown is gearTown for the merchant gear goal alone.
func (g *Gear) goalTown() (Point, bool) {
	goal := g.merchantGoal(g.ShopGoal())
	if len(goal) == 0 || !g.loadFits(oneEach(goal)...) {
		return Point{}, false
	}
	price := g.spend(goal)
	if price <= 0 {
		return Point{}, false
	}
	left := int64(view.Carried(g.d.World, adenaID)) - g.d.Shop.Floor(needs.TierGear)
	town, fare, sold := g.tripTown(g.goalSellers(goal))
	switch {
	case !sold:
		return Point{}, left >= price
	case fare < 0:
		return Point{}, false
	}
	return town, left-fare >= price
}

// merchantGoal is goal narrowed to what merchants sell (Hooks.MerchantGoal), goal as it
// is when no exchange is wired.
func (g *Gear) merchantGoal(goal []int32) []int32 {
	if h := g.d.Hooks.MerchantGoal; h != nil {
		return h(goal)
	}
	return goal
}

// tripTown is the town a supply trip fetches what sellers sell from (goalSellers' shape:
// every piece's spawn points) and the gatekeepers' fare there: the zero point and no fare
// for the town the trip starts at (Trip.TripStart) when it sells everything (townSells),
// else the town selling it its gatekeepers take the bot to for the least adena
// (Trip.TownFare), its way back to a spot of its level (Trip.WayBack, #915) counted in
// the fare: a low-level bot is not left broke in a town it cannot farm from. The fare is
// below 0, the town the zero point, for no such town within Travel.MaxPrice, none with a
// way back, or for a bot with karma, which takes no gatekeeper. sold reports whether a
// town sells it, false too with no town at all.
func (g *Gear) tripTown(sellers [][]Point) (town Point, fare int64, sold bool) {
	near := g.d.Trip.TripStart()
	switch {
	case near == nil:
		return Point{}, 0, false
	case g.townSells(*near, sellers):
		return Point{}, 0, true
	}
	fare = -1
	for _, t := range g.travelTowns() {
		if !g.townSells(t, sellers) {
			continue
		}
		sold = true
		f, ok := g.d.Trip.TownFare(*near, t)
		if !ok {
			continue
		}
		if back, ok := g.d.Trip.WayBack(t); ok && (fare < 0 || f+back < fare) {
			town, fare = t, f+back
		}
	}
	if fare < 0 || g.d.World.Self.Karma > 0 {
		return Point{}, -1, sold
	}
	return town, fare, sold
}

// PaidTowns are the towns of the travel map other than near, the one the bot stands
// nearest (Status.NearestTown), its gatekeepers take it to for a fare within
// Travel.MaxPrice (Trip.TownFare) its adena pays with its way back from there to a spot
// of its level (Trip.WayBack, #915) on top, as tripTown prices a trip: none for no town,
// nor for a bot with karma, which takes no gatekeeper. The organizer seats a healer no
// party of its town takes with a party of one of them (#995). It is the status's
// Hooks.PaidTowns. Off: none.
func (g *Gear) PaidTowns(near *Point) []Point {
	if !g.on() || near == nil || g.d.World.Self.Karma > 0 {
		return nil
	}
	adena := view.Adena(g.d.World)
	var out []Point
	for _, t := range g.travelTowns() {
		if t == *near {
			continue
		}
		f, ok := g.d.Trip.TownFare(*near, t)
		if !ok || f > adena {
			continue
		}
		if back, ok := g.d.Trip.WayBack(t); ok && f+back <= adena {
			out = append(out, t)
		}
	}
	return out
}

// travelTowns are the travel map's towns, read once: none without a travel map.
func (g *Gear) travelTowns() []Point {
	if g.towns == nil && g.travel() != nil {
		g.towns = g.travel().Towns()
	}
	return g.towns
}

// goalSellers are, per piece of goal, the spawn points of the merchants whose buylists
// sell it.
func (g *Gear) goalSellers(goal []int32) [][]Point {
	m := g.travel()
	spawns := m.Spawns()
	out := make([][]Point, len(goal))
	for i, id := range goal {
		for npcID := range m.Shops() {
			if m.NpcSells(npcID, id) {
				out[i] = append(out[i], spawns[npcID]...)
			}
		}
	}
	return out
}

// townSells reports whether every piece of a goal has a merchant (goalSellers) spawned
// within Shop.Reach of town: one the shop errand visits from there.
func (g *Gear) townSells(town Point, sellers [][]Point) bool {
	reach := int64(g.d.Persona.Shop.Reach) * int64(g.d.Persona.Shop.Reach)
	for _, spawns := range sellers {
		sold := false
		for _, at := range spawns {
			if dist2(town, at) <= reach {
				sold = true
				break
			}
		}
		if !sold {
			return false
		}
	}
	return true
}

func dist2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}
