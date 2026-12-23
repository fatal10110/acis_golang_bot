package botclient

import (
	"maps"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The shop's seam: the merchants of a travel map, the game data a visit
// weighs its purchases and its junk by, and the bounds of a visit.

// AddShops replaces the merchants of m with those of lists, spawned where
// spawns says. A merchant with no spawn is one the bot knows only once it
// sees it.
func AddShops(m *TravelMap, spawns map[int32][]Point, lists ...datapack.BuyList) {
	m.shops, m.cheapest = indexShops(lists)
	m.spawns = maps.Clone(spawns)
	m.spawnedSold = spawnedSold(m.shops, m.spawns)
}

// AddGear puts the gear and arrow templates of the white-box fixtures
// (arrowTemplates) on m, priced by its shops.
func AddGear(m *TravelMap) {
	m.gear, m.shopGear = indexGear(arrowTemplates, m.cheapest)
	m.arrows = indexArrows(arrowTemplates)
}

// SuppliesPart is the persona part of the shop and the supply trip
// (suppliesPart): the hunter plus supplies is HuntingPart and this.
var SuppliesPart = suppliesPart

// AddReagents puts the reagent of each skill level of skills (the item one
// cast consumes and its count) on m.
func AddReagents(m *TravelMap, skills map[datapack.SkillRef]datapack.Skill) {
	m.reagents = indexReagents(skills)
}

// SetWeights puts the weights of item templates on m.
func SetWeights(m *TravelMap, weights map[int32]int32) { m.weights = weights }

// The bounds of a shop visit and the bag and book values it reads.
const (
	ShopReplyTimeout     = shopReplyTimeout
	ShopRetry            = shopRetry
	VisitShunFor         = visitShunFor
	BagNear              = bagNear
	SpellbookRequirement = spellbookRequirement
)
