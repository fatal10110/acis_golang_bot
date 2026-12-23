package party

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// CarryTrip reports whether the bot leads a bot party carrying a stranded member
// (carrying, #946) and its own gatekeeper trip to a spot of the party's band is
// planned or under way: the fare call (fareHold, #970), the gather, the jumps
// (Status.CarryTrip, #1045; status' Hooks.CarryTrip). The leader holds no spot on
// it, and the organizer holds its party's no-spot timer meanwhile. Off: false.
func (p *Party) CarryTrip() bool {
	if !p.active() {
		return false
	}
	return p.trip.Active() && !p.trip.Follow() && view.LeadsBotParty(p.w, p.slot()) && view.Carrying(p.w, p.cfg)
}

// Call is why the bot's preset holds it out of its farming phase at now
// (Status.PartyCall, #1008; status' Hooks.PartyCall), "" while it farms: a store
// session ("store"); a workshop's town spell, before its first spell, or with its
// hunting spell over, and a town bot's town spell ("town spell"); a pvp bot's arena
// trip ("arena"), duel ("duel"), or a hunt for as long as that fight is on
// ("hunt"). The organizer groups no bot so called and drops it from an auto party,
// so the preset's own schedule wins over the party. Off: "".
func (p *Party) Call(now time.Time) string {
	if !p.active() {
		return ""
	}
	h := &p.hooks
	switch {
	case h.StoreOpen != nil && h.StoreOpen() || p.w.Self.StoreType != 0:
		return "store"
	case h.WorkshopCall != nil && h.WorkshopCall(now):
		return "town spell"
	case p.hops != nil && p.hops.TownSpell():
		return "town spell"
	case h.ArenaTrip != nil && h.ArenaTrip():
		return "arena"
	case duelUnderway(p.pvp.DuelRef(now)):
		return "duel"
	case p.hunting():
		return "hunt"
	}
	return ""
}

// hunting reports whether the fight rule "hunt" started is still on: the bot holds
// the player it hunted, alive and in sight, as its target or the one it attacked.
// The rule itself matches only until the bot is in combat, so its latest decision
// would not last the fight. Without Hooks.Hunted: no.
func (p *Party) hunting() bool {
	if p.hooks.Hunted == nil {
		return false
	}
	hunted, engaged := p.hooks.Hunted()
	if hunted == 0 || (p.w.Target != hunted && engaged != hunted) {
		return false
	}
	o := p.w.Object(hunted)
	return o != nil && !o.Dead
}

// duelUnderway reports whether d is a duel in any phase, a challenge asked
// included: the present b.duel(now).Phase != DuelIdle.
func duelUnderway(d *pvp.Duel) bool { return d != nil && d.Phase != pvp.DuelIdle }
