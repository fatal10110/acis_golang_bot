package botclient

// HunterTownPersona is the hunter with the supplies and the town errands
// (docs/composition.md, NB10; #1161): the hunting core, the shop and the supply
// trip, and the errands of a bot in town: the trainer, the gear, the class
// change with the dyes, the enchanting, the shadow rental and the dual exchange,
// the Newbie Guide, the warehouse, the Seven Signs pass and the gatekeeper hops.
// It plays the Damage role, as the hunter does; its other values are its parts'.
//
// It sets no Town policy, so its town hops never fire (they need a HopMax), and
// no Seven Signs members, so it never joins a side: a run that wants either sets
// the policy, as the scenarios do.
func HunterTownPersona() Persona {
	p := ComposePersona(HuntingPart, suppliesPart, errandsPart)
	p.Role = RoleDamage
	return p
}
