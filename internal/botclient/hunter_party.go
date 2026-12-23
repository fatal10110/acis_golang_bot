package botclient

// HunterPartyPersona is the hunter in a party (docs/composition.md, NB10; #1162): the
// hunter with the town errands (HunterTownPersona) and the party, which is leading, joining and
// following one, the party rooms and the buffs a party's Support casts. It plays the Damage
// role, as the hunter does, so a bot party takes it for a damage dealer. Its other values are its
// parts'.
//
// It is a persona of the presets' catalog with the weight 0 in -party-weights, as hunter-town
// is: a run joins it to bot parties only when the weights name it. The party's organizer treats it
// as any bot with the party feature: it leads a group, joins one and follows its leader.
func HunterPartyPersona() Persona {
	p := ComposePersona(HuntingPart, suppliesPart, errandsPart, partyPart)
	p.Role = RoleDamage
	return p
}
