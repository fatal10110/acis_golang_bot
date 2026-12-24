package botclient

import (
	"maps"
)

// The project and scroll sale specs' seam (spec_project_more_test.go): the
// project tests' recipes on the game data of the customer chain's town, the
// listings of a workshop that lists them, and the board's roster entry.

// ProjectTownTravel is MarketChainTownTravel (a warehouse keeper 300 east, a
// gatekeeper at 400) with the project tests' recipes and reference prices
// besides the chain's: the margin recipe ProjectScroll teaches, whose chain
// is a step ProjectMidRcp and a step ProjectRecipe.
func ProjectTownTravel() *TravelMap {
	m := MarketChainTownTravel()
	m.recipes = maps.Clone(m.recipes)
	maps.Copy(m.recipes, projRecipes)
	m.craftItems = indexCraftItems(m.recipes)
	m.prices = maps.Clone(m.prices)
	maps.Copy(m.prices, projPrices)
	return m
}

// ProjectMidRcp is the margin recipe's first step, whose product it takes two
// of.
const ProjectMidRcp = projMidRecipe

// ProjectBoardWorkshop is owner's workshop listing the project recipes at 100
// adena each, its crafter at Create Item level and 500 max MP.
func ProjectBoardWorkshop(owner, createItem int32, recipes ...int32) MarketListing {
	l := MarketListing{kind: storeManufacture, owner: owner, name: "crafter", createItem: createItem, maxMP: 500}
	for _, r := range recipes {
		l.craft = append(l.craft, MarketCraftRow{recipe: r, product: projRecipes[r].Product.ItemID, fee: 100})
	}
	return l
}

// The scroll sale's cast: the Artisan's Sword's scroll, a level 4 recipe whose
// product is graded C, at its reference price.
const (
	SaleScroll          = artisanScroll
	SalePrice     int32 = salePrice
	SaleRecipeLvl int32 = 4
)

// SetSaleRecipes gives m the project tests' recipes, the scroll's reference
// price and the crystal grades of the two swords, the data a scroll sale
// reads: the Artisan's Sword's scroll sells at SalePrice.
func SetSaleRecipes(m *TravelMap) {
	m.recipes, m.craftItems = projRecipes, indexCraftItems(projRecipes)
	m.prices = maps.Clone(projPrices)
	m.prices[artisanScroll], m.prices[falchScroll] = salePrice, 9000
	m.grades = map[int32]int{artisansSword: 2, falchion: 1}
}

// BoardRoster puts workshop owner's roster entry on r: in the registry's first
// town, at Create Item level, its book holding book and its scrolls bought on
// no sale skip.
func BoardRoster(r *StoreRegistry, owner, createItem int32, skip []int32, book ...int32) {
	r.SetRoster(owner, &RosterEntry{owner: owner, createItem: createItem, book: book, skip: skip})
}
