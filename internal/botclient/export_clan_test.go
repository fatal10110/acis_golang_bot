package botclient

import "maps"

// The seam of the specs of the clan member option (spec_clan_test.go).

// SetGradedGear makes template graded gear of m: the server crystallizes it
// for count crystals of grade 1, so the clan member keeps it for the clan.
func SetGradedGear(m *TravelMap, template int32) {
	if m.crystals == nil {
		m.crystals = make(map[int32]crystalYield)
	}
	m.crystals[template] = crystalYield{grade: 1, crystal: 1458, count: 100}
}

// SetClanShotCraft makes the clan crafter a shot source for a bot wielding
// template wielded: a D-grade weapon that charges soulshots, the hunt
// recipes and Soulshot D's recipe in m, and the weight of its Soul Ore. It returns the
// recipe ids of a crafter's book that holds them all.
func SetClanShotCraft(m *TravelMap, wielded int32) (book []int32) {
	book = SetCraftRecipes(m)
	m.recipes = maps.Clone(m.recipes)
	m.recipes[20] = shotRecipes[20]
	m.craftItems = indexCraftItems(m.recipes)
	if m.weapons == nil {
		m.weapons = make(map[int32]weapon)
	}
	m.weapons[wielded] = weapon{grade: 1, soulshots: 1, atkSpd: 500}
	if m.weights == nil {
		m.weights = make(map[int32]int32)
	}
	m.weights[soulOre] = 10
	return append(book, 20)
}

// The templates of SetClanShotCraft's recipe: Soulshot D, made of Soul Ore
// and a Crystal D.
const (
	ClanShotRecipe int32 = 20
	ClanSoulOre    int32 = soulOre
	ClanSoulshot   int32 = soulshotD
)
