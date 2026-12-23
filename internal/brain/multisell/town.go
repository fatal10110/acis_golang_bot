package multisell

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The multisell trip's town (#913, #925, docs/multisell.md section 4): the rental and the
// exchange visit a list's NPC only in sight or spawned within Shop.Reach, and only six
// towns rent shadow weapons, Giran alone has the luxury shop. With no gear goal paid, a
// supply trip takes the bot to a town whose NPC opens the list, by the same fares as the
// gear goal's town. The port of botclient's multisell_town.go.

// MultisellTown is the town a supply trip goes to for a list's NPC (gear's
// Hooks.MultisellTown), and whether the adena past the gear tier's floor pays the row
// there with the gatekeepers' fare: a shadow rental due (rentalTown), else the planned
// exchange ready (exchangeTown). A member of a party other than its own bot party and a
// bot told to follow never visit an NPC out of sight (Visitor.Pick), so they take no such
// trip. The rests and the shuns read the brain's clock: GearPaid has no now. Off: none.
func (m *Multisell) MultisellTown() (Point, bool) {
	if !m.on() {
		return Point{}, false
	}
	w := m.d.World
	if w.Party.In() && !view.InBotParty(w, view.Slot(m.d.Cfg)) || m.d.Following != nil && m.d.Following() {
		return Point{}, false
	}
	now := m.d.Clock.Now()
	if t, ok := m.rentalTown(now); ok {
		return t, true
	}
	return m.exchangeTown(now)
}

// rentalTown is the town of a shadow rental (rental) the bot holds no live shadow weapon
// for: a renewal stays decided at a visit and sends no trip. None while the rental rests
// after a visit (restUntil, a refusal's shadowRest), and its shunned merchants left out.
func (m *Multisell) rentalTown(now time.Time) (Point, bool) {
	r := &m.rent
	if r.v.Active() || now.Before(r.restUntil) {
		return Point{}, false
	}
	if w := m.worn(); m.shadowsHeld(&w) > 0 {
		return Point{}, false
	}
	offer, ok := m.rental(now)
	if !ok {
		return Point{}, false
	}
	return m.listTown(m.shadowNPCs(offer, now), offer.price, now)
}

// exchangeTown is the town of the planned exchange ready (ready): none while the exchange
// rests after a visit (restUntil), and its shunned NPCs left out.
func (m *Multisell) exchangeTown(now time.Time) (Point, bool) {
	r := &m.ex
	if r.v.Active() || now.Before(r.restUntil) {
		return Point{}, false
	}
	o, ok := m.ready()
	if !ok {
		return Point{}, false
	}
	return m.listTown(m.exchangeNPCs(&o, now), o.Spend, now)
}

// listTown is the town a supply trip goes to for one of the NPCs npcs (Gear.TripTown, the
// cheapest fare among the towns with one spawned within Shop.Reach), and whether the adena
// past the gear tier's floor pays price and the fare there; a row taking no adena needs
// the fare only. None while one is in sight or spawned within Shop.Reach of the bot
// (Visitor.Pick: its errand visits it from where it stands), when no town has one, or the
// gatekeepers reach none.
func (m *Multisell) listTown(npcs []int32, price int64, now time.Time) (Point, bool) {
	if !m.d.Persona.Has(botclient.FeatureMultisell) || len(npcs) == 0 || m.d.Visitor == nil {
		return Point{}, false
	}
	if _, ok := m.d.Visitor.Pick(npcs, m.d.Persona.Shop.Reach, now); ok {
		return Point{}, false
	}
	var spawns []Point
	for _, id := range npcs {
		spawns = append(spawns, m.travel().Spawns()[id]...)
	}
	town, fare, sold := m.d.Gear.TripTown([][]Point{spawns})
	if !sold || fare < 0 {
		return Point{}, false
	}
	return town, price <= 0 && fare == 0 || m.left()-fare >= price
}
