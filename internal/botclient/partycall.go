package botclient

import "time"

// partyCall is why the bot's preset holds it out of its farming phase at now
// (Status.PartyCall, #1008), "" while it farms: a store session ("store"); a
// workshop's town spell, before its first spell, or with its hunting spell
// over (huntOver), and a town bot's town spell ("town spell"); a pvp bot's
// arena trip ("arena"), duel ("duel"), or a hunt its latest decision made
// ("hunt"). The organizer groups no bot so called and drops it from an auto
// party, so the preset's own schedule wins over the party.
func (b *Brain) partyCall(now time.Time) string {
	switch {
	case b.store.active() || b.world.Self.StoreType != 0:
		return "store"
	case b.workshops() && (b.ws.town || b.ws.until.IsZero() || b.huntOver(now)):
		return "town spell"
	case b.rotates() && !b.rota.farm:
		return "town spell"
	case b.pvp.arena.active():
		return "arena"
	case b.duel(now).Phase != DuelIdle:
		return "duel"
	case b.lastRule == "hunt":
		return "hunt"
	}
	return ""
}
