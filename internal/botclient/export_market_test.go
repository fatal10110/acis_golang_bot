package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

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

// The market board's seam (spec_market_board_test.go): what other bots'
// stores list on a registry, which no spec can claim and publish on its own
// (a listing's rows are unexported).

// BoardRow is a row of a listing: count units of item at price, wanted of them
// still bought by a buy store.
type BoardRow struct{ Item, Count, Price, Wanted int32 }

// BoardSellStore is owner's sell store listing rows.
func BoardSellStore(owner int32, rows ...BoardRow) MarketListing {
	l := MarketListing{kind: storeSell, owner: owner, name: "seller"}
	for _, r := range rows {
		l.sell = append(l.sell, MarketSellRow{item: r.Item, count: r.Count, price: r.Price})
	}
	return l
}

// BoardBuyStore is owner's buy store listing rows.
func BoardBuyStore(owner int32, rows ...BoardRow) MarketListing {
	l := MarketListing{kind: storeBuy, owner: owner, name: "buyer"}
	for _, r := range rows {
		l.buy = append(l.buy, MarketBuyRow{item: r.Item, count: r.Count, price: r.Price, wanted: r.Wanted})
	}
	return l
}

// BoardWorkshop is owner's workshop listing recipes of the chain at its fees,
// its crafter at Create Item 5 and 500 max MP.
func BoardWorkshop(owner int32, recipes ...int32) MarketListing {
	return BoardWorkshopAt(owner, 5, recipes...)
}

// BoardWorkshopAt is BoardWorkshop with the crafter at Create Item level.
func BoardWorkshopAt(owner, level int32, recipes ...int32) MarketListing {
	products := map[int32]int32{chainLow: chainA, chainMid: chainB, chainTop: salamanderMail}
	l := MarketListing{kind: storeManufacture, owner: owner, name: "crafter", createItem: level, maxMP: 500}
	for _, r := range recipes {
		l.craft = append(l.craft, MarketCraftRow{recipe: r, product: products[r], fee: allChainFee[r]})
	}
	return l
}

// BoardPublish claims the place at at on r for l, a workshop's when it is one,
// and publishes it at now, as the bot that owns the store does.
func BoardPublish(tb testing.TB, r *StoreRegistry, at Point, l MarketListing, now time.Time) {
	tb.Helper()
	claim, ok := r.Claim(at, l.kind == storeManufacture)
	if !ok || !r.Publish(claim, l, now) {
		tb.Fatalf("claim or publish of %#x at %v refused", l.owner, at)
	}
}

// MarketChainTownTravel is MarketChainTravel with a gatekeeper at (400, 0),
// the town a supply trip on foot ends within reach of, and the warehouse
// keeper FixtureRound spawns 300 east.
func MarketChainTownTravel() *TravelMap {
	m := MarketChainTravel()
	m.spawns[keeperNPC], m.keepers = []Point{{X: 300}}, map[int32]bool{keeperNPC: true}
	m.gatekeepers = []Gatekeeper{{npcID: townGK, at: Point{X: 400}}}
	m.restarts = regionMap(0)
	// A merchant spawned elsewhere sells the potion: a supply trip is for it,
	// and none in reach of the town keeps the shop errand from it (prepShort).
	m.spawnedSold = map[int32]bool{lesserHealingPotion: true}
	return m
}

// MarketChainSpots is a spot at (1500, 0) of level 13 to 17, the farm a bot
// of MarketChainTownTravel leaves on a supply trip to the town at (400, 0).
func MarketChainSpots() *SpotRegistry {
	return NewSpotRegistry([]datapack.Spot{testSpot("chain", 1500, 0, 13, 17, 9)}, 1)
}

// The demand hunt's seam (spec_market_demand_test.go): the scroll a workshop
// wants, the spots that give it and the board that holds the want, which no
// spec can build on its own (game data and the board's rows are unexported).

// The demand hunt's cast: the Scavenger class, the D soulshot's recipe scroll
// a workshop wants at DemandPrice, the Turek War Hound that spoils it, the
// toad of the band spot worth 100 adena a kill, and the workshop's object id.
const (
	ClassScavenger            = classScavenger
	LesserHealingPotion       = lesserHealingPotion
	DemandScroll              = dhScroll
	DemandTurek               = dhTurek
	DemandBandMob             = dhBandMob
	DemandWorkshop            = dhWorkshop
	DemandPrice         int64 = dhPrice
)

// DemandTravel is the game data of the demand hunt: the recipe 20 of the D
// soulshot sold as scroll 1804 at a reference price, the Turek War Hound's
// spoil of it at 2.48 %, a band toad worth 100 adena a kill and a healing
// potion.
func DemandTravel() *TravelMap {
	m := &TravelMap{heals: map[int32]PotionHeal{lesserHealingPotion: {total: 112, rate: 8}}}
	m.recipes = map[int32]datapack.Recipe{dhRecipe: {
		ID: dhRecipe, ScrollID: dhScroll, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: dhShot, Count: 156},
	}}
	m.craftItems = indexCraftItems(m.recipes)
	m.grades = map[int32]int{dhShot: 1}
	m.prices = map[int32]int32{dhScroll: 15_000, dhShot: 1000}
	m.drops = indexDrops(map[int32]datapack.NPC{dhTurek: dropsOf(datapack.DropKindSpoil, 100, dhScroll, 2.48, 1, 1)})
	m.killValues = map[int32]float64{dhBandMob: 100, dhTurek: 1}
	return m
}

// DemandSpots are the band spot at x 1000, of toads of level band that pay in
// adena, and the Turek spot at x 3000, of level 24, that gives the scroll.
func DemandSpots(band int) []datapack.Spot {
	return []datapack.Spot{dhSpot("band", 1000, dhBandMob, band), dhSpot("turek", 3000, dhTurek, 24)}
}

// DemandBoard is a market board over m with no want on it.
func DemandBoard(m *TravelMap) *StoreRegistry { return NewStoreRegistry(nil, m, 5, 150) }

// BoardWant has owner want units of item at price on r, the ledger built at now.
func BoardWant(r *StoreRegistry, owner, item int32, units int32, price int64, now time.Time) {
	r.SetWants(owner, []WantPiece{{item: item, units: units, price: price}})
	BoardLedger(r, now)
}

// BoardLedger builds the board's ledger at now, as the process's ledger
// goroutine does every minute (RunLedger).
func BoardLedger(r *StoreRegistry, now time.Time) { r.rebuildLedger(now) }

// BoardClaimWant is bot's claim on the want of item on r at now, a find when
// found; it reports whether the board took it (a want's claims are bounded).
func BoardClaimWant(r *StoreRegistry, bot, item int32, found bool, now time.Time) bool {
	return r.ClaimWant(bot, item, found, wantClaimTTL, now)
}

// BoardWantClaims are the bots claiming the want of item on r at now, sorted.
func BoardWantClaims(r *StoreRegistry, item int32, now time.Time) []int32 {
	return claimsOf(r, item, now)
}

// BoardNoWants takes owner's wants off r: the workshop wants nothing any more.
func BoardNoWants(r *StoreRegistry, owner int32) { r.SetWants(owner, nil) }
