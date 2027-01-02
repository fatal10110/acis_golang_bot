package store

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// storeRows is the list of the opening, at most MaxRows and, with the adena carried, within the
// largest int32 the server takes (privatestore FillSell): first the released valuables'
// (Hooks.ValuableRows), kept in the store's valuables for countSold; then the candidates that are
// loot not handed off to the NPC shop errand (handedOff), priced (LootPrice of the reference
// price the manage list shows, kept in the store's prices), within the store budget left.
func (s *Store) storeRows() []Row {
	p := &s.d.Persona.Store
	left := p.Budget - s.sold
	var adena int64
	if it, ok := s.d.World.Inventory.ByTemplate(adenaID); ok {
		adena = int64(it.Count)
	}
	room := math.MaxInt32 - adena
	rows := s.valuableRows(&room)
	for _, c := range s.candidates {
		if len(rows) >= p.MaxRows {
			break
		}
		it, ok := s.d.World.Inventory.Items[c.ObjectID]
		if !ok || !s.Loot(it) || s.handedOff(c.TemplateID) {
			continue
		}
		if _, ok := s.prices[c.TemplateID]; !ok {
			if s.prices == nil {
				s.prices = make(map[int32]int32)
			}
			if price := s.LootPrice(c.TemplateID, c.ReferencePrice); price > 0 {
				s.prices[c.TemplateID] = price
			}
		}
		price := int64(s.prices[c.TemplateID])
		if price <= 0 {
			continue
		}
		n := min(int64(c.Count), left/price, room/price)
		if n < 1 {
			continue
		}
		rows = append(rows, Row{Object: c.ObjectID, Count: int32(n), Price: int32(price)})
		left -= n * price
		room -= n * price
	}
	s.setListed(rows)
	return rows
}

// valuableRows are the released valuables' rows of the opening, from the valuables' hook; the
// store keeps them in its valuables, with the units their object held when listed.
func (s *Store) valuableRows(room *int64) []Row {
	s.valuables = nil
	f := s.d.Hooks.ValuableRows
	if f == nil {
		return nil
	}
	rows := f(s.candidates, room)
	for _, r := range rows {
		it := s.d.World.Inventory.Items[r.Object]
		s.valuables = append(s.valuables, listedRow{row: r, item: it.TemplateID, enchant: it.Enchant, atList: int64(it.Count)})
	}
	return rows
}

// setListed keeps the sell list's rows in the store's listed, for the market board (publish).
func (s *Store) setListed(rows []Row) {
	s.listed = s.listed[:0]
	for _, r := range rows {
		it := s.d.World.Inventory.Items[r.Object]
		s.listed = append(s.listed, listedRow{row: r, item: it.TemplateID, enchant: it.Enchant, atList: int64(it.Count)})
	}
}

// logProducts writes what a products store opened with, "template x units @ price" per row
// (#1777): the log's only record of what such a store offered.
func (s *Store) logProducts() {
	if !s.products || s.d.Log == nil {
		return
	}
	rows := make([]string, len(s.listed))
	for i, r := range s.listed {
		rows[i] = fmt.Sprintf("%dx%d@%d", r.item, r.row.Count, r.row.Price)
	}
	s.d.Log.Info("store: products listed", "rows", strings.Join(rows, " "))
}

// publish sets the open store's listing on the market board at now (docs/crafter-market.md
// section 6): each row the list carried with the units it has left, its object's units at
// listing less still carried taken off the row's; a workshop's recipes and a buy store's rows
// come from Hooks.Publish. The rule calls it on the opening and on each decision of the open
// store, so each sale shows; an unchanged listing moves nothing. The place's release drops it.
func (s *Store) publish(now time.Time) {
	if !s.claimed {
		return
	}
	self := &s.d.World.Self
	var l Listing
	l.SetOwner(self.ObjectID)
	l.SetName(self.Name)
	var sell []botclient.MarketSellRow
	for _, r := range s.listed {
		if left := int64(r.row.Count) - min(int64(r.row.Count), max(r.atList-s.kept(r.row.Object), 0)); left > 0 {
			var row botclient.MarketSellRow
			row.SetItem(r.item)
			row.SetEnchant(r.enchant)
			row.SetCount(int32(left))
			row.SetPrice(r.row.Price)
			sell = append(sell, row)
		}
	}
	l.SetSell(sell)
	if f := s.d.Hooks.Publish; f != nil {
		f(&l)
	}
	s.d.Cfg.Stores.Publish(s.claim, l, now)
}
