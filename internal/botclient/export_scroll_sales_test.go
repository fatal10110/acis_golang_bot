package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The scroll sales specs' seam (spec_scroll_sales_test.go): a second sale scroll, under the first's
// template, whose product is graded D.
const SaleScrollLow = falchScroll

// ValuableScrollTravel is FixtureRound's map where the valuable sword's template is the scroll of a D-grade
// (SellGrade) recipe of Create Item level SaleRecipeLvl: a scroll that is a valuable and a sale scroll.
func ValuableScrollTravel() *TravelMap {
	m := FixtureRound()
	m.recipes = map[int32]datapack.Recipe{artisanRecipe: {
		ID: artisanRecipe, ScrollID: ledgerSword, Level: 4, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: projPart, Count: 20}}, Product: datapack.Ingredient{ItemID: artisansSword, Count: 1},
	}}
	m.craftItems = indexCraftItems(m.recipes)
	m.grades = map[int32]int{artisansSword: 2}
	return m
}
