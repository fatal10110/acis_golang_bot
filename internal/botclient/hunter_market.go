package botclient

// HunterMarketPersona is the hunter at the market (docs/composition.md, NB10; #1163): the hunter
// in a party (HunterPartyPersona) and the market and the trade, which is buying gear, shots and
// materials at other players' stores and workshops, taking part in the demand hunts, selling to a
// customer by trade and handing over what a party's fares and crafting loot need. It plays the
// Damage role, as the hunter does; its other values are its parts'.
//
// It has no store of its own, no workshop, crafting, recipe project, valuables, clan or PvP: a
// scroll sale needs the project, so the persona sells none, and a market board exists in a run
// only with -workshops (cmd/bots wires it), which the new brain refuses beside it, so a run of
// this persona on the new brain reads no board. It is a persona of the presets' catalog with the
// weight 0 in -party-weights, as hunter-party is.
func HunterMarketPersona() Persona {
	p := ComposePersona(HuntingPart, suppliesPart, errandsPart, partyPart, marketPart)
	p.Role = RoleDamage
	return p
}
