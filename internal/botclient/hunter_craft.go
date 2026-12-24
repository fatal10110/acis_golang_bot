package botclient

// clanCraftPart is the clan member and the crafting, the two features of the clan's crafting that
// have a port on the new brain (#1164): craftingPart also holds the recipe project and the
// workshop, which have none, so the persona that plays on the new brain declares the smaller
// part. It sets no value: the crafter's cycle, the clan invitation and the member option are the
// persona's roles' (HunterCraftPersona), configured by the preset or the
// scenario.
var clanCraftPart = personaPart{
	name:     "clan crafting",
	features: []Feature{FeatureClanMember, FeatureCrafting},
	apply:    func(*Persona) {},
}

// HunterCraftPersona is the hunter that plays the clan's crafting (docs/composition.md, NB10;
// #1164): the hunter with the supplies and the town errands (HunterTownPersona) and the clan
// member's and the crafting's two features, which the new brain has (the recipe project and the
// workshop have no port yet, so it names neither). It plays the Damage role, as the hunter does;
// its other values are its parts'.
//
// It is the base of the two roles of a clan with a crafter, which the scenario or the preset
// sets: a clan member sets ClanMember (the option, off here as on DefaultPersona); the clan
// crafter sets the Crafter policy, the clan invitation and the crafter line (CrafterPersona's
// values). A persona with crafting but no clan member publishes no shot grades on the new
// brain, which is why it has both features (docs/new-brain/clan.md).
func HunterCraftPersona() Persona {
	p := ComposePersona(HuntingPart, suppliesPart, errandsPart, clanCraftPart)
	p.Role = RoleDamage
	return p
}
