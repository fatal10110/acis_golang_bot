package botclient

import "time"

// The multisell trip's town (#913, #925, docs/multisell.md section 4): the
// rental (ruleShadow) and the exchange (ruleExchange) visit a list's NPC
// only in sight or spawned within Shop.Reach, and only six towns rent
// shadow weapons, Giran alone has the luxury shop. With no gear goal paid,
// a supply trip (causeGear, gearTown) takes the bot to a town whose NPC
// opens the list, by the same fares as the gear goal's town.

// multisellTown is the town a supply trip goes to for a list's NPC
// (gearTown), and whether the adena past the gear tier's floor pays the
// row there with the gatekeepers' fare: a shadow rental due (rentalTown),
// else the planned exchange ready (exchangeTown). A member of a party other
// than its own bot party and a bot told to follow never visit an NPC out of
// sight (pickVisit), so they take no such trip. The rests and shuns read
// the brain's clock: gearPaid has no now.
func (b *Brain) multisellTown() (Point, bool) {
	if b.world.Party.In() && !b.inBotParty() || b.orders.follow != 0 {
		return Point{}, false
	}
	now := b.clock.Now()
	if t, ok := b.rentalTown(now); ok {
		return t, true
	}
	return b.exchangeTown(now)
}

// rentalTown is the town of a shadow rental (rental) the bot holds no live
// shadow weapon for: a renewal stays decided at a visit and sends no trip.
// None while the rental rests after a visit (shadowErrand.restUntil, a
// refusal's shadowRest), and its shunned merchants left out.
func (b *Brain) rentalTown(now time.Time) (Point, bool) {
	r := &b.shadow
	if r.v.active() || now.Before(r.restUntil) {
		return Point{}, false
	}
	if w := b.worn(); b.shadowsHeld(&w) > 0 {
		return Point{}, false
	}
	offer, ok := b.rental(now)
	if !ok {
		return Point{}, false
	}
	level := b.world.Self.Level
	var npcs []int32
	for _, reach := range offer.src.list.reach {
		if reach.inBand(level) && !r.shunned.held(reach.npc, now) {
			npcs = append(npcs, reach.npc)
		}
	}
	return b.listTown(npcs, offer.price, now)
}

// exchangeTown is the town of the planned exchange ready (exchangeReady):
// none while the exchange rests after a visit (exchangeErrand.restUntil),
// and its shunned NPCs left out.
func (b *Brain) exchangeTown(now time.Time) (Point, bool) {
	r := &b.exchange
	if r.v.active() || now.Before(r.restUntil) {
		return Point{}, false
	}
	o, ok := b.exchangeReady()
	if !ok {
		return Point{}, false
	}
	var npcs []int32
	for _, reach := range o.src.list.reach {
		if !r.shunned.held(reach.npc, now) {
			npcs = append(npcs, reach.npc)
		}
	}
	return b.listTown(npcs, o.spend, now)
}

// listTown is the town a supply trip goes to for one of the NPCs npcs
// (tripTown, the cheapest fare among the towns with one spawned within
// Shop.Reach), and whether the adena past the gear tier's floor pays price
// and the fare there; a row taking no adena needs the fare only. None while
// one is in sight or spawned within Shop.Reach of the bot (pickVisit: its
// errand visits it from where it stands), when no town has one, or the
// gatekeepers reach none.
func (b *Brain) listTown(npcs []int32, price int64, now time.Time) (Point, bool) {
	if !b.persona.has(FeatureMultisell) {
		return Point{}, false
	}
	if len(npcs) == 0 {
		return Point{}, false
	}
	if _, ok := b.pickVisit(npcs, b.persona.Shop.Reach, now); ok {
		return Point{}, false
	}
	var spawns []Point
	for _, id := range npcs {
		spawns = append(spawns, b.cfg.Travel.spawns[id]...)
	}
	town, fare, sold := b.tripTown([][]Point{spawns})
	if !sold || fare < 0 {
		return Point{}, false
	}
	left := int64(b.carried(adenaID)) - b.floor(tierGear)
	return town, price <= 0 && fare == 0 || left-fare >= price
}
