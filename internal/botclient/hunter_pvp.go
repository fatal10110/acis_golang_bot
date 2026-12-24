package botclient

// HunterPvPPersona is the hunter at the PvP modes (docs/composition.md, NB10; part of #1164): the
// hunter in a party (HunterPartyPersona) and the PvP modes, which are the duels, fighting back and
// hunting players, the party's PvP (its Support's heals of a flagged leader and its members'
// assists), the arena trips, the Olympiad's registration and the siege's war. It plays the Damage
// role, as the hunter does; its other values are its parts' (pvpPart sets the Olympiad's policy).
//
// It has no market, trade, store, workshop, crafting, valuables or clan, and it is not a preset: a
// run's PvP is the pvp preset's, on the present brain (PvPPolicy's modes are D6 persona defaults,
// not a safety boundary), so only the live scenarios of the PvP modes play it (internal/e2e,
// pvp_arms_live_test.go), on both brains. The PvP policy is HuntingPart's (fight back at a
// flagged player only); a scenario sets the modes it plays, as the pvp scenarios do.
func HunterPvPPersona() Persona {
	p := ComposePersona(HuntingPart, suppliesPart, errandsPart, partyPart, pvpPart)
	p.Role = RoleDamage
	return p
}
