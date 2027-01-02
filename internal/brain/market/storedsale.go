package market

import (
	"maps"
	"slices"
	"sort"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Stored materials a workshop asks for (#1596, docs/new-brain/warehouse.md "Wanted
// materials"): the warehouse leaves them out of a deposit and takes them back out on a visit
// made anyway, and the customer sale sells them.

// WantedForSale reports whether a workshop asks for material template t at now at more than a
// merchant pays, of a bot that sells to one (itemSaleOn), keeps what a buyer wants
// (DemandSettings.Keep) and does not demand it itself. It is the warehouse's Hooks.Wanted.
// Off: false.
func (m *Market) WantedForSale(t int32, now time.Time) bool {
	if !m.on() || !m.itemSaleOn() || m.demandSettings().Keep <= 0 || !m.countable(t) || m.demands(t) {
		return false
	}
	self, pays := m.d.World.Self.ObjectID, m.merchantPays(t)
	for _, w := range m.readBoard(now).Wants() {
		if w.Item() == t && w.Owner() != self && w.Price() > pays {
			return true
		}
	}
	return false
}

// TakeBack are the rows of stored, the private warehouse's, a visit takes out for a customer
// sale at now: of each material the bot sells (sells) and the workshops of the town it stands
// in want, the units they still ask for (storedWanted), as many as keep it under the
// half-speed band within the warehouse's row limit (view.WithdrawRows) and its free slots.
// None for a bot with no sale route, one already in that band, which would not keep them
// (demandKept), and with no DemandSettings.Keep. It changes nothing. It is the warehouse's
// Hooks.TakeBack. Off: none.
func (m *Market) TakeBack(stored []botclient.WarehouseRow, now time.Time) []botclient.WarehouseRow {
	if !m.on() || !m.itemSaleOn() || m.demandSettings().Keep <= 0 {
		return nil
	}
	town, ok := m.d.Trade.BoardTown(now)
	if !ok {
		return nil
	}
	held := make(map[int32]bool)
	for _, r := range stored {
		held[r.TemplateID] = true
	}
	want, slots := make(map[int32]int64), view.FreeSlots(m.d.World)
	for _, t := range slices.Sorted(maps.Keys(held)) {
		if !m.countable(t) || !m.sells(m.d.Shop.KeepPass(), t) || m.carried(t) == 0 && slots == 0 {
			continue
		}
		// view.WithdrawRows takes no more than is stored.
		n := m.storedWanted(t, town, now)
		if n <= 0 {
			continue
		}
		// The most of them that fit: the load grows with the count.
		fit := sort.Search(int(n), func(i int) bool {
			want[t] = int64(i + 1)
			_, ok := view.WithdrawRows(m.d.World, m.travel(), stored, want, false)
			return !ok
		})
		want[t] = int64(fit)
		if fit > 0 && m.carried(t) == 0 {
			slots--
		}
	}
	rows, _ := view.WithdrawRows(m.d.World, m.travel(), stored, want, false)
	return rows
}

// storedWanted are the units of item the workshops of town still ask for at more than a
// merchant pays: each one's want less the units the other sellers' posts bring it (onWay),
// less what the bot carries to sell already.
func (m *Market) storedWanted(item int32, town int, now time.Time) int64 {
	pays := m.merchantPays(item)
	offers := m.itemOffers(item, town, now)
	open := make(map[int32]int32)
	for _, w := range m.readBoard(now).Wants() {
		if _, here := offers[w.Owner()]; here && w.Item() == item && w.Price() > pays {
			open[w.Owner()] += w.Units()
		}
	}
	var n int64
	for owner, units := range open {
		n += int64(max(units-m.onWay(item, owner, now), 0))
	}
	return n - int64(m.spareUnits(item))
}

// TookBack is told the rows a take-back withdrawal moved into the bag at now: each material is
// kept for its buyer (demandKept) from now, before the shop could sell it; it is no find of
// the demand hunt (wantChecks), which would claim it and start a sale trip; and the visit
// may post its sale (PostItemSale). It is the warehouse's Hooks.TookBack. Off: nothing.
func (m *Market) TookBack(rows []botclient.WarehouseRow, now time.Time) {
	if !m.on() || len(rows) == 0 {
		return
	}
	town, _ := m.d.Trade.BoardTown(now)
	for _, r := range rows {
		if n, seen := m.hunt.held[r.TemplateID]; seen {
			m.hunt.held[r.TemplateID] = n + r.Count
		}
		if m.hunt.kept == nil {
			m.hunt.kept = make(map[int32]time.Time)
		}
		m.hunt.kept[r.TemplateID] = now
		m.log().Info("demand: stored material taken for a buyer", "item", r.TemplateID, "count", r.Count, "town", town)
	}
	m.items.stored = true
}
