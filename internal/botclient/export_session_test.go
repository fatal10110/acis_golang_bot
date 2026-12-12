package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The seam of the specs of how a session starts and ends
// (spec_session_test.go): the timeouts their bounds on "when" need, the
// travel map a merchant opens a store on and a demand on the market board.

// The timeouts of a logout and of a restart.
const (
	SessionLogoutTimeout      = defaultLogoutTimeout
	SessionLogoutLimit        = shutdownGrace
	SessionLogoutRefusalGrace = logoutRefusalGrace
	SessionLogoutRetry        = logoutRetry
	SessionRestartRetry       = restartRetry
)

// SessionStoreTravel is a travel map a store opens on: an NPC shop that
// sells wooden arrows, and the reference prices of the store fixtures' loot.
func SessionStoreTravel() *TravelMap {
	shops, cheapest := indexShops([]datapack.BuyList{{ID: 1, NPCID: 30001, Products: []datapack.Product{{ItemID: woodenArrow, Price: 2}}}})
	return &TravelMap{spawns: map[int32][]Point{}, shops: shops, cheapest: cheapest, prices: lootPrices}
}

// SessionStoreGoods is what a merchant of SessionStoreTravel has to sell.
func SessionStoreGoods() []Item { return []Item{adenaStack(1000), skinLoot, swordLoot} }

// SessionDemand puts customer's demand for item on the board, as its market
// trip does. The demand a brain publishes follows its gear plan, which takes
// the gear fixtures to reach.
func (r *StoreRegistry) SessionDemand(customer, item int32) {
	r.setDemand(customer, []demandPiece{{item: item, most: 100, units: 1}})
}
