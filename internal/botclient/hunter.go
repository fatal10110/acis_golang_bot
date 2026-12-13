package botclient

// HunterPersona is the hunter's persona (docs/composition.md, FM4 and NB10;
// #1124): the hunting core alone, so it claims a spot, fights, rests, loots,
// drinks its potions, dies and restarts, with no town errand, party or
// market. It plays the Damage role, as every preset that farms alone does
// (D21); its other values are the core's.
func HunterPersona() Persona {
	p := composePersona(huntingPart)
	p.Role = RoleDamage
	return p
}
