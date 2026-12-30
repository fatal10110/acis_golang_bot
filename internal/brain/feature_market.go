package brain

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/sevensigns"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// The market's entry (docs/new-brain.md sections 1 and 5, docs/new-brain/market.md and
// docs/new-brain/demand.md): rule "market" (the visit at another player's store or workshop,
// a row of the play table the karma filter skips and the stays filter keeps), the errand
// "market" (a counted one: the status does not name it), the handlers of the store's and the
// workshop's answers ("market", "listing", "order"), of a town arrival ("chainArrival") and of
// the chain's unlinked keeper ("chainUnlinked"), the sent hooks of the visit's and the
// order's frames, the three calls before the first rule (the listing cache, the chain and the
// demand tick), and the market's wants and keeps on the kernel's list of needs.
//
// It carries the demand hunts too (docs/demand-hunts.md): the tag "demand" has no package of
// its own, and its specs (the gear ledger's published pieces, the status's hunt orders) are
// the market's. It sets what the packages below read of it: the status's Demand, the spots'
// demand hooks, the supply trip's DemandFound, BuyCalled and DemandTripped, the trip's
// BuyTown, and (through market.Wire) the gear's, the shots', the multisell's, the warehouse's
// and the inspect's. The trade's hooks of the market are set here too (trade is below the
// market in the layer order, so the market's wire sets them); the hooks of the features above
// the market (the project, the workshop, the clan) are set by those features' wire calls.
func init() {
	register(featureEntry{place: "market", feature: botclient.FeatureMarket, tags: []string{"market", "demand"}, wire: wireMarket})
}

func wireMarket(b *Brain) {
	or := peek[*orders.Orders](b, "orders")
	g, st := peek[*gear.Gear](b, "gear"), peek[*shots.Shots](b, "shots")
	ms, wh := peek[*multisell.Multisell](b, "multisell"), peek[*warehouse.Warehouse](b, "warehouse")
	in, tr := peek[*inspect.Inspect](b, "inspect"), peek[*trade.Trade](b, "trade")
	sp, sup := peek[*spots.Spots](b, "spots"), peek[*supplytrip.SupplyTrip](b, "supplytrip")
	m := valueOf(b, "market", func() *market.Market {
		return market.New(market.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Visitor: b.visitor(errand.Config{
				World: b.world, Walker: b.walker(), Cfg: &b.cfg, Stand: b.sitStand().Action,
				AppearedAt: func() time.Time { return b.appearedAt },
				Following:  func() bool { return or.Following() != 0 },
			}),
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics),
			Stand:    b.sitStand().Action, Rand: b.rng, Metrics: b.metrics,
			Shop: peek[*shop.Shop](b, "shop"), Meter: peek[*usemeter.Meter](b, "usemeter"), Pvp: peek[*pvp.Pvp](b, "pvp"),
			Gear: g, Multisell: ms, Warehouse: wh, SupplyTrip: sup, Spots: sp,
			Shots: st, Trade: tr, Trip: peek[*trip.Trip](b, "trip"), Signs: peek[*sevensigns.SevenSigns](b, "sevensigns"),
			Walker: b.walker(), Now: b.clock.Now, Log: b.log, Build: func() facts.Build { return b.built },
		})
	})
	m.Wire(g, st, ms, wh, in, b.needsList(), slices.Index(layerOrder, "market"))
	b.addErrand(m.Errand(b.clock.Now))
	b.supplyRule(botclient.FeatureMarket, "market", rule{run: m.Rule, stop: m.Stop})
	b.supplyCall("listingsTick", m.ListingsTick)
	b.supplyCall("chainTick", m.ChainTick)
	b.supplyCall("demandTick", m.DemandTick)
	inventory := []any{botclient.BuyList{}, botclient.SellList{}, botclient.ItemList{}, botclient.InventoryUpdate{}}
	b.handle("market", func(ev any, _ time.Time) { m.Event(ev.(botclient.Event)) },
		append([]any{botclient.PrivateStoreListSell{}, botclient.PrivateStoreListBuy{}}, inventory...)...)
	b.handle("listing", func(ev any, now time.Time) { m.Listing(ev.(botclient.PrivateStoreListSell), now) }, botclient.PrivateStoreListSell{})
	b.handle("order", func(ev any, now time.Time) { m.Order(ev.(botclient.Event), now) },
		append([]any{botclient.RecipeShopSellList{}, botclient.RecipeShopItemInfo{}, botclient.SystemMessage{}}, inventory...)...)
	handleKind(b, "chainArrival", func(facts.TownArrived, time.Time) { m.Arrived() })
	handleKind(b, "chainUnlinked", func(_ facts.ChainUnlinked, now time.Time) { m.Unlinked(now) })
	b.supplySent("marketSent", []botclient.ActionKind{
		botclient.ActSelect, botclient.ActTalk, botclient.ActStoreBuy, botclient.ActStoreSell, botclient.ActOrder, botclient.ActMakeInfo,
	}, m.Sent)
	b.supplySent("orderSent", []botclient.ActionKind{botclient.ActOrder}, m.OrderSent)

	// What the packages below read of the demand hunt and the customer sale.
	if h := peek[*status.Status](b, "status").Hooks(); h != nil {
		h.Demand = m.DemandStatus
	}
	if h := sp.Hooks(); h != nil {
		h.DemandWants, h.DemandCands, h.DemandHolds, h.HuntMoves = m.DemandWants, m.DemandCands, m.DemandHolds, m.HuntMoves
		h.ClaimWantsAt, h.ReleaseWants, h.ClaimHuntSpot = m.ClaimWantsAt, m.ReleaseWants, m.ClaimHuntSpot
	}
	if h := sup.Hooks(); h != nil {
		h.DemandFound, h.BuyCalled, h.DemandTripped = m.DemandFound, m.BuyCalled, m.DemandTripped
	}
	if h := peek[*trip.Trip](b, "trip").Hooks(); h != nil {
		h.BuyTown, h.SaleTown = m.BuyTown, m.SaleTown
	}
	if h := peek[*loot.Loot](b, "loot").Hooks(); h != nil {
		h.DemandWants = m.LootWants
	}
	if h := wh.Hooks(); h != nil {
		h.SaleScroll = m.SaleScroll
	}
	if h := tr.Hooks(); h != nil {
		h.ReadBoard, h.ChainStock = m.Board, m.ChainStock
		h.WorkshopCovers, h.WantSaleOver = m.WorkshopCovers, m.WantSaleOver
		h.ItemBuy, h.BuysUnits, h.PostItemSale, h.ItemSaleOver = m.ItemBuy, m.BuysUnits, m.PostItemSale, m.ItemSaleOver
		h.ItemBought, h.ItemSaleStands = m.ItemBought, m.ItemSaleStands
		h.ItemSaleUnclaimed = m.ItemSaleUnclaimed
	}
}
