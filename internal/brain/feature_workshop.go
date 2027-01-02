package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/crafting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/project"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/store"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/brain/workshop"
)

// The workshop's entry (docs/new-brain.md sections 1 and 5, docs/new-brain/workshop.md): the row
// "workshop" of the play table (after "craft", a karma row), the session's start (the craft
// breaker's hold the Bot keeps), the handler "noteShopGear" of the inventory arm (crafting's mark
// of the crystal gear the shop errand bought), and the keep hook the persona's Holds wraps after
// the clan member's. The row has no stop.
//
// It sets what the packages around it read of it: crafting's WorkshopLearn, OwnReplan, OwnTrip,
// OwnEnd and the crystal supply's reads; the spots' WorkshopGear and WorkshopRotate; the party's
// WorkshopCall; the supply trip's HuntOver; the market's WorkshopGear, HuntScrolls, HuntShortfall
// and WorkshopFinds; the shop's Sheds; the trade's WorkshopSessions, ScrollRefused, ForceWorkshop
// and Learnable; and the inspect's Workshop. What it reads of the store, which sits above it, are
// the workshop's Hooks, closures over the store's value that run after the wiring (a peek in a
// call, not in the wire); the store's sessions are store-sessions-port's.
func init() {
	register(featureEntry{place: "workshop", feature: botclient.FeatureWorkshop, tags: []string{"workshop"}, wire: wireWorkshop})
}

func wireWorkshop(b *Brain) {
	cr, sp := peek[*crafting.Crafting](b, "crafting"), peek[*spots.Spots](b, "spots")
	mk, tr := peek[*market.Market](b, "market"), peek[*trade.Trade](b, "trade")
	w := valueOf(b, "workshop", func() *workshop.Workshop {
		return workshop.New(workshop.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Rand: b.rng, Now: b.clock.Now, Log: b.log, Walker: b.walker(),
			Spots: sp, Warehouse: peek[*warehouse.Warehouse](b, "warehouse"), Crafting: cr, Market: mk, Trade: tr,
			Shots:     peek[*shots.Shots](b, "shots"),
			Multisell: peek[*multisell.Multisell](b, "multisell"), Gear: peek[*gear.Gear](b, "gear"),
		})
	})
	w.Wire()
	wireWorkshopStore(b, w)
	if h := peek[*shop.Shop](b, "shop").Hooks(); h != nil {
		h.Sheds = w.Sheds
	}
	if h := w.Hooks(); h != nil {
		// The project sits above the workshop: found when the call runs (Recipe is nil-safe).
		h.ProjectRecipe = func() int32 { return peek[*project.Project](b, "project").Recipe() }
	}
	b.starts = append(b.starts, w.Start)
	b.supplyRule(botclient.FeatureWorkshop, "workshop", rule{run: w.Rule})
	// The answer to a buy of the crystal supply's gear (an ItemList or an InventoryUpdate): the
	// pieces it brought are marked bought to crystallize.
	b.handle("noteShopGear", func(ev any, _ time.Time) {
		switch ev.(type) {
		case botclient.ItemList, botclient.InventoryUpdate:
			cr.NoteShopGear()
		}
	}, botclient.BuyList{}, botclient.SellList{}, botclient.ItemList{}, botclient.InventoryUpdate{})

	if h := cr.Hooks(); h != nil {
		h.WorkshopLearn, h.OwnReplan, h.OwnTrip, h.OwnEnd = w.Learn, w.Replan, w.Trip, w.End
		h.WorkshopRoom, h.WorkshopForgot = w.Room, w.Forgot
		h.Workshop = w.Reads()
	}
	if h := sp.Hooks(); h != nil {
		h.WorkshopGear, h.WorkshopRotate, h.Shelf = w.Gear, w.Rotate, w.Shelf
	}
	if h := peek[*party.Party](b, "party").Hooks(); h != nil {
		h.WorkshopCall = w.Call
	}
	if h := peek[*supplytrip.SupplyTrip](b, "supplytrip").Hooks(); h != nil {
		h.HuntOver = w.HuntOver
	}
	if h := mk.Hooks(); h != nil {
		h.WorkshopGear, h.HuntScrolls, h.HuntShortfall, h.WorkshopFinds = w.Gear, sp.HuntScrolls, sp.HuntShortfall, w.Finds
		h.Shelf = w.Shelf
	}
	if h := tr.Hooks(); h != nil {
		h.WorkshopSessions, h.ScrollRefused, h.ForceWorkshop, h.Learnable = w.WorkshopSessions, w.ScrollRefused, w.ForceWorkshop, w.Learnable
		h.BuysScroll = w.BuysScroll
	}
	if h := peek[*inspect.Inspect](b, "inspect").Hooks(); h != nil {
		h.Workshop = w.Inspect
	}
}

// wireWorkshopStore sets the workshop's reads of the store, which sits above it: closures that
// find the store's value when they run, after the wiring (the place is read by a peek that a call
// may make). A store that is off is a nil one, which answers as the feature off. The store's
// session kinds, whose has-work predicates the selector takes (Workshop.Sessions) and whose
// opening the workshop picks (Hooks.Ready, Pick), and the buy store's reads (BuyListable,
// BuyNeeds), are set by the store's wire (feature_store_sessions.go), which sits above it.
func wireWorkshopStore(b *Brain, w *workshop.Workshop) {
	h := w.Hooks()
	if h == nil {
		return
	}
	st := func() *store.Store { return peek[*store.Store](b, "store") }
	h.Active = func() bool { return st().Active() }
	h.Called = func() bool { return st().Called() }
	h.Products = func() bool { return st().Products() }
	h.Kind = func() workshop.Kind { return workshop.Kind(st().Kind()) }
	h.Figures = func() workshop.Figures {
		s := st()
		f := workshop.Figures{
			Sales: s.Sold() + s.ProductsSold(), Fees: s.Fees(), Orders: s.Orders(), Spent: s.Spent(), Bought: s.Bought(),
		}
		if s.Counting() {
			f.Gain = s.Gain()
		}
		return f
	}
}
