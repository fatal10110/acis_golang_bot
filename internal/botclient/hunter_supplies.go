package botclient

// HunterSuppliesPersona is the hunter with the supplies (docs/composition.md,
// NB10; #1160): the hunting core and the shop and the supply trip. It claims a
// spot, fights, rests, loots and drinks its potions as the hunter does, and
// buys its shots, potions and scrolls in town before it sets off, goes home
// with a Scroll of Escape when they run low, sells its loot and restocks. It
// has no other errand, party or market. It plays the Damage role, as the
// hunter does; its other values are its parts'.
func HunterSuppliesPersona() Persona {
	p := ComposePersona(HuntingPart, suppliesPart)
	p.Role = RoleDamage
	return p
}
