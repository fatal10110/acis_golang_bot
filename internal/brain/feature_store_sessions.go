package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/crafting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/store"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/brain/workshop"
)

// The store's sessions (docs/new-brain/storesessions.md): the buy, products and manufacture stores of
// the workshop and the released valuables' rows of the sell store. The valuables and the workshop sit
// below the store in the layer order, so their hooks on the store cannot be set by their own wire (a
// peek of a later place panics): the store's wire sets them, from peek of both, and sets the hooks
// those two read of the store (valuables' StoreActive, StorePrice, StoreListed and TradeReady, the
// workshop's Ready, Pick, BuyListable and BuyNeeds, multisell's FreeCrystals) and registers the
// workshop's kinds with the session selector. A package that is off is a nil peek: its hooks stay
// unset, which the store reads as the feature off.
func wireStoreSessions(b *Brain, s *store.Store) {
	v, w := peek[*valuables.Valuables](b, "valuables"), peek[*workshop.Workshop](b, "workshop")
	ms := peek[*multisell.Multisell](b, "multisell")
	ss := store.NewSessions(s, storeSessionReads(b))
	h := s.Hooks()
	if v != nil {
		h.Valuable, h.Released, h.ValuablesLeft = v.Valuable, v.Released, v.Left
		h.ValuableRows, h.ValuablesSold = ss.ValuableRows, ss.ValuablesSold
		h.Held = v.HoldsStore
		if vh := v.Hooks(); vh != nil {
			vh.StoreActive, vh.StorePrice, vh.TradeReady = s.Active, s.Markup, s.TradeReady
			vh.StoreListed = func(k valuables.Key) (int64, bool) { return s.ListedKey(k.Template(), k.Enchant()) }
		}
	}
	if w == nil {
		return
	}
	h.Start, h.Packets, h.Idle, h.Deadline = ss.Start, ss.Packets, ss.Idle, ss.Deadline
	h.Listed, h.Counted, h.Ended, h.Publish = ss.Listed, ss.Counted, ss.Ended, ss.Publish
	sel := w.Sessions()
	sel.Register(workshop.Sell, ss.ProductWork)
	sel.Register(workshop.Buy, ss.BuyWork)
	sel.Register(workshop.Manufacture, ss.ManufactureWork)
	if wk := w.Hooks(); wk != nil {
		wk.Ready, wk.BuyListable, wk.BuyNeeds = s.MayPick, ss.BuyListable, ss.BuyNeeds
		wk.Pick = func(k workshop.Kind, _ time.Time) { s.Pick(store.Kind(k)) }
	}
	if mh := ms.Hooks(); mh != nil {
		mh.FreeCrystals = ss.FreeCrystals
	}
	handleKind(b, "buyManageList", func(e botclient.PrivateStoreManageListBuy, _ time.Time) { ss.BuyManageList(e) })
	handleKind(b, "workshopManageList", ss.WorkshopManageList)
	handleKind(b, "workshopOrder", ss.WorkshopOrder)
	b.handle("buyInventory", func(ev any, _ time.Time) {
		if _, ok := ev.(botclient.InventoryUpdate); ok {
			ss.BuyInventory()
		}
	}, botclient.BuyList{}, botclient.SellList{}, botclient.ItemList{}, botclient.InventoryUpdate{})
}

// storeSessionReads is what the sessions read of the packages below the store: a closure over each
// of the valuables, the workshop, crafting, the market, multisell, the warehouse and the shop. A
// package that is off is a nil peek, whose methods answer as the feature off.
func storeSessionReads(b *Brain) store.SessionReads {
	v, w := peek[*valuables.Valuables](b, "valuables"), peek[*workshop.Workshop](b, "workshop")
	cr, mk := peek[*crafting.Crafting](b, "crafting"), peek[*market.Market](b, "market")
	ms, wh, sh := peek[*multisell.Multisell](b, "multisell"), peek[*warehouse.Warehouse](b, "warehouse"), peek[*shop.Shop](b, "shop")
	return store.SessionReads{
		Gear: w.Gear, Keep: w.Keep, ShotBound: w.ShotBound, Scroll: w.Scroll, ScrollRefused: w.ScrollRefused, SpareScroll: w.SpareScroll,
		StampProducts: w.StampProducts, MarkBought: w.MarkBought, TownDeadline: w.TownDeadline,
		Released: cr.Released, CrystalDShort: cr.CrystalDShort, BuyGear: cr.BuyGear, GearWork: cr.GearWork,
		Board:           mk.Board,
		PlannedCrystals: func() ([2]int64, bool) { o, ok := ms.Planned(); return o.Crystals, ok },
		Private:         wh.Private,
		Floor:           func() int64 { return sh.Floor(needs.TierChain) },
		OwnTradeRequest: v.OwnTradeRequest, ByScore: v.ByScore, ValuableFloor: v.Floor, AddSold: v.AddSold,
	}
}
