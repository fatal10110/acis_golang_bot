package market

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// sellsToBot reports whether player o runs a sell store the bot may click: store type
// sell (a package store sells only its whole list; a buy or a manufacture store opens
// another window), alive, and neither flagged nor attackable without force, whom the
// server attacks on the second click instead of opening its store
// (network/player_follow.go actOnPlayer).
func sellsToBot(o *botclient.Object) bool {
	return o != nil && o.Kind == botclient.KindPlayer && o.StoreType == botclient.StoreTypeSell && !o.Dead && !botclient.Flagged(o) && !o.Attackable
}

// buysFromBot reports whether player o runs a buy store the bot may click to sell to:
// store type buy, alive, and neither flagged nor attackable without force.
func buysFromBot(o *botclient.Object) bool {
	return o != nil && o.Kind == botclient.KindPlayer && o.StoreType == botclient.StoreTypeBuy && !o.Dead && !botclient.Flagged(o) && !o.Attackable
}

// worksForBot reports whether player o runs a workshop the bot may click: store type
// manufacture (open, not being set up), alive, and neither flagged nor attackable
// without force, whom the server attacks on the second click instead of opening its
// window (network/player_follow.go actOnPlayer).
func worksForBot(o *botclient.Object) bool {
	return o != nil && o.Kind == botclient.KindPlayer && o.StoreType == botclient.StoreTypeManufacture && !o.Dead && !botclient.Flagged(o) && !o.Attackable
}

// readBoard is the brain's view of the market board at now, taken again only when the
// board's version moved (StoreRegistry.Snapshot; the view is shared with the other
// brains and read-only), its sell listings then taken into the listing cache
// (boardListings); empty without a board (Config.Market).
func (m *Market) readBoard(now time.Time) *botclient.MarketView {
	if m.d.Cfg != nil && m.d.Cfg.Market != nil {
		if v, ok := m.d.Cfg.Market.Snapshot(m.board.Version(), now); ok {
			m.board = v
			m.boardListings(now)
		}
	}
	return &m.board
}

// Board is the brain's copy of the market board at now (readBoard): the trade and the
// project read it, and never write it. A nil Market answers an empty board.
func (m *Market) Board(now time.Time) *botclient.MarketView {
	if !m.on() {
		return &botclient.MarketView{}
	}
	return m.readBoard(now)
}

// boardListings takes the board's sell store listings (the brain's copy) into the
// listing cache, as a peek would read them: a board listing is read without a click
// (docs/crafter-market.md 7.1). Each owner's rows at or under their price cap
// (marketCap) replace its listing; an owner the board no longer lists loses its board
// listing (endListing, the price held for ListingTTL). The bot's own store is left out.
// readBoard calls it when the board's version moved, which on a live board is mostly
// for something else than a sell store: an owner whose rows are the cached ones keeps
// them, their prices held anew as endListing holds them, and the market prices are
// rebuilt only when some owner's rows changed, came or went (#1613). While no sell
// listing of the board changed since the last intake and the cache dropped none
// (boardIntake), every board listing of the cache is the one the board still lists: their
// prices are held anew and no listing of the board is read.
func (m *Market) boardListings(now time.Time) {
	p, k := m.policy(), &m.book
	if p.ListingTTL <= 0 || p.MaxOverReference <= 0 || m.travel() == nil {
		return
	}
	read := boardIntake{sell: m.board.SellVersion(), self: m.d.World.Self.ObjectID, maxOver: p.MaxOverReference}
	if k.intake == read {
		for owner, l := range k.byOwner {
			if l.board {
				m.holdPrices(l.rows, now)
				k.byOwner[owner] = storeListing{rows: l.rows, read: now, board: true}
			}
		}
		return
	}
	listed := make(map[int32]bool)
	changed := false
	var rows []listingRow
	for _, l := range m.board.Listings() {
		if l.Kind() != botclient.StoreKindSell || l.Owner() == m.d.World.Self.ObjectID {
			continue
		}
		listed[l.Owner()] = true
		rows = rows[:0]
		for _, r := range l.Sell() {
			if r.Count() < 1 || r.Price() <= 0 {
				continue
			}
			if limit, ok := m.marketCap(r.Item(), 0); ok && int64(r.Price()) <= limit {
				rows = append(rows, listingRow{item: r.Item(), enchant: int32(r.Enchant()), count: r.Count(), price: int64(r.Price())})
			}
		}
		cached, had := k.byOwner[l.Owner()]
		if had && slices.Equal(cached.rows, rows) {
			// Every item whose held price this writes is listed, so no market price moves.
			m.holdPrices(cached.rows, now)
			k.byOwner[l.Owner()] = storeListing{rows: cached.rows, read: now, board: true}
			continue
		}
		m.endListing(l.Owner(), now)
		if len(rows) > 0 {
			if k.byOwner == nil {
				k.byOwner = make(map[int32]storeListing)
			}
			k.byOwner[l.Owner()] = storeListing{rows: slices.Clone(rows), read: now, board: true}
		}
		changed = changed || had || len(rows) > 0
	}
	for owner, l := range k.byOwner {
		if l.board && !listed[owner] {
			m.endListing(owner, now)
			changed = true
		}
	}
	if changed {
		m.priceListings()
	}
	// Set past every endListing above, which forgets it.
	k.intake = read
}

// townListings are the market board's listings of kind (the brain's copy, readBoard) in
// the town the bot stands in (StoreRegistry.Town) whose owner is out of sight and not
// the bot: what a visit in that town walks to (docs/crafter-market.md 7.1 to 7.3), a
// sell store for a supply trip (startMarket), a buy store for a sale (startSale), a
// workshop for a chain step (startOrder). The caller checks the rows. A listing in
// another town is not: choosing a farther town is backlog. Nil outside a town or
// without a board.
func (m *Market) townListings(now time.Time, kind botclient.StoreKind) []botclient.MarketListing {
	if m.d.Cfg == nil || m.d.Cfg.Market == nil {
		return nil
	}
	town, ok := m.d.Cfg.Market.Town(m.d.World.Self.Position(now))
	if !ok {
		return nil
	}
	var out []botclient.MarketListing
	for _, l := range m.readBoard(now).Listings() {
		if l.Kind() == kind && l.Town() == town && l.Owner() != m.d.World.Self.ObjectID && m.d.World.Object(l.Owner()) == nil {
			out = append(out, l)
		}
	}
	return out
}

// walkListed is the next leg of the market visit toward a store the market board lists,
// its owner out of sight: through the walker (the visitor's WalkTo, the frame pacer) to
// where the listing stands. The listing read is the visit's kind: a buy store for a sale
// (buyer), a workshop for an order (workshop), else a sell store. It reports false,
// ending the visit, once the listing is gone from the board or stands elsewhere, the
// walk there is unreachable, or the bot stood there a look with the owner still out of
// sight.
func (m *Market) walkListed(now time.Time) (Action, bool) {
	v := &m.v
	kind := botclient.StoreKindSell
	switch {
	case v.buyer:
		kind = botclient.StoreKindBuy
	case v.workshop:
		kind = botclient.StoreKindManufacture
	}
	if l, ok := m.readBoard(now).Listing(v.obj, kind); !ok || l.At() != v.at {
		v.v.SetWhy(errand.ReasonLost)
		return Action{}, false
	}
	return m.d.Visitor.WalkTo(&v.v, now)
}

// listedWants reports whether a sell store listing rows has a row that one of wants
// buys: a template counting toward the want (storeUnits) at or under the want's cap for
// it (offerCap), one of it paid by the adena past the want's tier floor (for the project
// tier, its share of it). Board rows carry no reference price: the travel map's caps
// them.
func (m *Market) listedWants(rows []botclient.MarketSellRow, wants []needs.Want) bool {
	adena := int64(m.carried(adenaID))
	for _, w := range wants {
		t := w.Tier
		if _, ok := m.travel().Gear()[w.Item]; ok {
			t = max(t, needs.TierGear)
		}
		left := adena - m.d.Shop.Floor(t)
		if w.Tier == needs.TierProject {
			left = m.projectShare(left)
		}
		for _, r := range rows {
			if storeUnits(w.Item, r.Item()) == 0 || r.Count() < 1 || r.Price() < 0 {
				continue
			}
			if limit, ok := m.offerCap(w, r.Item(), 0); ok && int64(r.Price()) <= limit && int64(r.Price()) <= left {
				return true
			}
		}
	}
	return false
}
