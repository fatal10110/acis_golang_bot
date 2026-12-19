package botclient

import (
	"maps"
	"slices"
	"time"
)

// MarketReport is the market board at one snapshot (DH2,
// docs/demand-hunts.md): what the panel's GET /api/market serves and the
// "market" metrics count. Its slices are the receiver's own.
type MarketReport struct {
	// Version is the board's version, 0 for a board nothing was put on.
	Version uint64
	// Demand is the customers' demand by item, sorted by item; Customers
	// counts the customers with any.
	Demand    []DemandReport
	Customers int
	// Wants are the workshops' wants by item, sorted by item. WantPieces
	// counts them by workshop and item, Claims the bots' claims on the
	// board.
	Wants      []WantReport
	WantPieces int
	Claims     int
	// Listings are the open stores' rows by item, sorted by item; Stores
	// counts the stores.
	Listings []ListingReport
	Stores   int
	// Handovers are the hand-overs not done yet, by post order (id).
	Handovers []HandoverReport
	// ScrollHunts are the hunt tallies of the C-grade recipe scrolls,
	// since the registry was built, by scroll (ScrollHuntCount).
	ScrollHunts []ScrollHuntCount
}

// DemandReport is the demand of an item: the customers whose gear goal
// holds it, the units they want and the most any of them pays.
type DemandReport struct {
	Item      int32
	Customers int
	Units     int64
	Most      int64
}

// WantReport is the workshops' want of an item (DH1): the units they want,
// the highest price a unit any of them pays, the workshops by object id,
// and the bots that claim it, hunting it or with one found, each sorted.
type WantReport struct {
	Item           int32
	Units          int64
	Price          int64
	Workshops      []int32
	Hunting, Found []int32
}

// ListingReport is what the open stores list of an item: the units the sell
// stores offer and the lowest price among them, the units the buy stores
// still buy and the highest price among them, and the workshops that make
// it and the lowest fee among them. A price or fee is 0 where no store
// lists the item so.
type ListingReport struct {
	Item      int32
	SellUnits int64
	SellPrice int32
	BuyUnits  int64
	BuyPrice  int32
	Crafts    int
	CraftFee  int32
}

// HandoverReport is a hand-over not done yet (docs/crafter-market.md 7.4):
// the customer and the crafter (0 until claimed), the recipe and the sale
// price (0 for a crafting hand-over, which hands Items rows), the board
// town and its state: "posted", "claimed" or "ready".
type HandoverReport struct {
	ID                int
	Customer, Crafter int32
	Recipe, Price     int32
	Items             int
	Town              int
	State             string
}

// handoverStates name the states of a HandoverReport.
var handoverStates = [...]string{HandoverPosted: "posted", HandoverClaimed: "claimed", HandoverReady: "ready", HandoverDone: "done"}

// MarketReport reports the board at now from one snapshot. Like every read
// of the board it drops the hand-overs and claims expired by now.
func (r *StoreRegistry) MarketReport(now time.Time) MarketReport {
	v, _ := r.Snapshot(0, now)
	rep := MarketReport{Version: v.version, Stores: len(v.listings), WantPieces: len(v.wants), Claims: len(v.claims), ScrollHunts: r.ScrollHunts()}

	demand, customers := make(map[int32]*DemandReport), make(map[int32]bool)
	for _, d := range v.demand {
		customers[d.customer] = true
		e := demand[d.item]
		if e == nil {
			e = &DemandReport{Item: d.item}
			demand[d.item] = e
		}
		e.Customers++
		e.Units += int64(d.units)
		e.Most = max(e.Most, d.most)
	}
	rep.Customers = len(customers)
	for _, id := range slices.Sorted(maps.Keys(demand)) {
		rep.Demand = append(rep.Demand, *demand[id])
	}

	owners := make(map[int32][]int32)
	for _, w := range v.wants {
		owners[w.item] = append(owners[w.item], w.owner)
	}
	totals := v.wantTotals()
	for _, id := range slices.Sorted(maps.Keys(totals)) {
		t := totals[id]
		rep.Wants = append(rep.Wants, WantReport{Item: id, Units: int64(t.units), Price: t.price, Workshops: owners[id], Hunting: t.hunting, Found: t.found})
	}

	rows := make(map[int32]*ListingReport)
	row := func(item int32) *ListingReport {
		e := rows[item]
		if e == nil {
			e = &ListingReport{Item: item}
			rows[item] = e
		}
		return e
	}
	for _, l := range v.listings {
		for _, s := range l.sell {
			e := row(s.item)
			e.SellUnits += int64(s.count)
			e.SellPrice = lowest(e.SellPrice, s.price)
		}
		for _, b := range l.buy {
			e := row(b.item)
			e.BuyUnits += int64(b.wanted)
			e.BuyPrice = max(e.BuyPrice, b.price)
		}
		for _, c := range l.craft {
			e := row(c.product)
			e.Crafts++
			e.CraftFee = lowest(e.CraftFee, c.fee)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(rows)) {
		rep.Listings = append(rep.Listings, *rows[id])
	}

	for _, h := range v.handovers {
		if h.state == HandoverDone {
			continue
		}
		rep.Handovers = append(rep.Handovers, HandoverReport{
			ID: h.id, Customer: h.customer, Crafter: h.crafter, Recipe: h.recipe, Price: h.price,
			Items: len(h.rows), Town: h.town, State: handoverStates[h.state],
		})
	}
	return rep
}

// lowest is the lower of a running lowest price p, 0 for none yet, and q.
func lowest(p, q int32) int32 {
	if p == 0 {
		return q
	}
	return min(p, q)
}
