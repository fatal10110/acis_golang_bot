package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The market's seam: the reference prices a store's rows are capped by, and
// the bounds of a store visit.

// SetMarketPrices puts the reference prices of item templates on m: the price
// a store row is capped by when its list gives none (marketCap).
func SetMarketPrices(m *TravelMap, prices map[int32]int32) { m.prices = prices }

// The bounds of a store visit.
const (
	MarketReplyTimeout = marketReplyTimeout
	VisitClicks        = visitClicks
)

// The workshop chain's and the gear peek's seam (spec_market_orders_test.go):
// game data with a gear merchant, the Salamander Mail no merchant sells, the
// recipes that make it and their reference prices, and the gear a bot of
// Expertise D wears that no merchant piece beats.

// The chain: the Salamander Mail is made at ChainTop from a ChainB and a
// ChainZ, ChainB at ChainMid from a ChainA and a ChainY, ChainA at ChainLow
// from two ChainX.
const (
	MarketMail = salamanderMail
	ChainLow   = chainLow
	ChainMid   = chainMid
	ChainTop   = chainTop
	ChainX     = chainX
	ChainA     = chainA
	ChainY     = chainY
	ChainB     = chainB
	ChainZ     = chainZ
)

// MarketChainTravel is the game data of the gear tests (merchant 30001, list
// gearShop, spawned at (5000, 0)) with the chain's recipes, all dwarven at
// 100 %, and the reference prices of its items and the mail's.
func MarketChainTravel() *TravelMap {
	shops, cheapest := indexShops([]datapack.BuyList{{ID: 1, NPCID: gearMerchant, Products: gearShop}})
	gear, shopGear := indexGear(gearTemplates, cheapest)
	return &TravelMap{
		spawns: map[int32][]Point{gearMerchant: {{X: 5000}}}, shops: shops, cheapest: cheapest, gear: gear, shopGear: shopGear,
		recipes: chainRecipes(),
		prices:  map[int32]int32{chainX: 100, chainA: 300, chainY: 200, chainB: 600, chainZ: 400, salamanderMail: 429000},
	}
}

// MarketWornGear is the Artisan's Sword, the leather shirt, the wooden gaiters
// and the leather helmet, equipped: the best of each slot merchant 30001 sells
// to a bot of Expertise D, so only a store's piece can improve them.
func MarketWornGear() []Item {
	return []Item{
		{ObjectID: 231, TemplateID: artisansSword, Count: 1, Equipped: true, BodySlot: partRHand},
		{ObjectID: 402, TemplateID: leatherShirt22, Count: 1, Equipped: true, BodySlot: partChest},
		{ObjectID: 403, TemplateID: woodenGaiters, Count: 1, Equipped: true, BodySlot: partLegs},
		{ObjectID: 404, TemplateID: leatherHelmet, Count: 1, Equipped: true, BodySlot: partHead},
	}
}
