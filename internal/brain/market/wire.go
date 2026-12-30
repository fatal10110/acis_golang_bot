package market

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// Feature is the name the market registers its wants and keeps under (its place in the
// layer order).
const Feature = "market"

// Wants are the wants the market gives the shop through the needs list: the shot crafts'
// ore a spawned merchant sells (the workshop tier, WorkshopOre) and the workshop chain's
// base materials one sells (the chain tier, ChainLacks). The ones a store sells are the
// market errand's own (marketWants). Off: none.
func (m *Market) Wants() []needs.Want {
	if !m.on() || m.travel() == nil {
		return nil
	}
	var out []needs.Want
	for _, r := range m.WorkshopOre() {
		out = append(out, needs.Want{Row: r, Tier: needs.TierWorkshop})
	}
	for _, r := range m.chainLacks(true) {
		out = append(out, needs.Want{Row: r, Tier: needs.TierChain})
	}
	return out
}

// Keeps reports whether the market keeps template id: a material of the chain (ChainKeeps), a
// recipe scroll kept for a sale to a workshop (saleScroll, also while saleItems asks what the
// bot keeps for its own use: the present keepsOwn holds it), and an item a buyer posts more for
// than a merchant pays, which so waits for its customer sale (demandKept; not while saleItems
// asks). Off: false.
func (m *Market) Keeps(id int32) bool {
	return m.ChainKeeps(id) || m.on() && (m.saleScroll(id) || !m.ownKeeps && m.demandKept(id))
}

// SaleScroll reports whether template id is a recipe scroll kept for a sale to a workshop
// (saleScroll, #903): the warehouse's Hooks.SaleScroll, which the market sets (the sale's
// rule is the market's, docs/new-brain/demand.md). Off: false.
func (m *Market) SaleScroll(id int32) bool { return m.on() && m.saleScroll(id) }

// Stop is the market row's stop, when Run ends: the bot leaves the market board with its
// listings, demand, wants, claims and hand-overs (StoreRegistry.Leave), and forgets what it
// published, so a later run publishes afresh. Off: nothing.
func (m *Market) Stop() {
	if !m.on() {
		return
	}
	if r := m.registry(); r != nil && m.d.World.Self.ObjectID != 0 {
		r.Leave(m.d.World.Self.ObjectID)
	}
	if r := m.registry(); r != nil && m.d.World.Self.ObjectID != 0 {
		r.NoteHeld(m.d.World.Self.ObjectID, nil, time.Time{})
		r.NoteHeldParts(m.d.World.Self.ObjectID, nil, time.Time{})
	}
	m.pub = publishedDemand{}
	m.posted, m.unclaimed = postedSale{}, nil
	m.hunt.pubNext, m.hunt.pubSent, m.hunt.bought, m.hunt.lootWants, m.hunt.interScrolls = time.Time{}, nil, nil, nil, nil
	m.hunt.heldSent, m.hunt.heldAt = nil, time.Time{}
	m.hunt.partsSent, m.hunt.partsAt = nil, time.Time{}
}

// Wire sets the hooks of the packages below that the market owns, in full: gear's
// Listings (the listing cache's prices and store-only pieces), the shots' MarketPrices,
// multisell's MarketPrice, the warehouse's QueueChain, Wanted, TakeBack and TookBack, and inspect's Market (a visit is
// under way), and registers the market's wants and keeps in the shop's needs list at
// layer (the market's index in the layer order). They read the market's value at call time.
// Not set here, the customer's side (the demand lane of this package): the status'
// Demand, the spots' demand hooks, the supply trip's DemandFound, BuyCalled and
// DemandTripped, the trip's BuyTown and the shop's demandKept. Not set either, the shop's
// ShopGoal: gear owns it (docs/new-brain/gear.md). A nil package is that feature off, with
// no hook to set. Off: nothing.
func (m *Market) Wire(g *gear.Gear, st *shots.Shots, ms *multisell.Multisell, w *warehouse.Warehouse, in *inspect.Inspect, list *needs.List, layer int) {
	if m == nil {
		return
	}
	if h := g.Hooks(); h != nil {
		h.Listings = m.Listings
	}
	if h := st.Hooks(); h != nil {
		h.MarketPrices = m.Prices
	}
	if h := ms.Hooks(); h != nil {
		h.MarketPrice = m.Price
	}
	if h := w.Hooks(); h != nil {
		h.QueueChain = m.QueueChain
		h.Wanted, h.TakeBack, h.TookBack = m.WantedForSale, m.TakeBack, m.TookBack
	}
	if h := in.Hooks(); h != nil {
		h.Market = m.Active
	}
	list.Add(needs.Provider{Feature: Feature, Layer: layer, Wants: m.Wants, Keeps: m.Keeps})
}
