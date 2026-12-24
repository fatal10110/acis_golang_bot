package botclient

import "time"

// The party fare and loot specs' seam (spec_party_fare_test.go,
// spec_party_loot_test.go): the workshop recipes on a travel map a spec built
// for another feature, and the crafting hand-overs of the market board, which
// no spec can post or read on its own (a post's rows are unexported).

// WithWorkshopRecipes puts the recipes of the workshop fixture on m and
// returns it: its ore and gems are crafting items.
func WithWorkshopRecipes(m *TravelMap) *TravelMap {
	m.recipes, m.craftItems = wsRecipes, indexCraftItems(wsRecipes)
	return m
}

// CraftPost is a crafting hand-over of the board: what its customer posted for
// its crafters, at what price, and where it stands (posted, claimed, ready or
// done).
type CraftPost struct {
	Customer int32
	Crafters []int32
	Rows     []BoardRow
	Price    int32
	State    string
}

// CraftPosts are the crafting hand-overs on the board at now, by post order.
func (r *StoreRegistry) CraftPosts(now time.Time) []CraftPost {
	names := [...]string{HandoverPosted: "posted", HandoverClaimed: "claimed", HandoverReady: "ready", HandoverDone: "done"}
	v, _ := r.Snapshot(0, now)
	var out []CraftPost
	for _, h := range v.handovers {
		if h.rows == nil {
			continue
		}
		p := CraftPost{Customer: h.customer, Crafters: h.crafters, Price: h.price, State: names[h.state]}
		for _, row := range h.rows {
			p.Rows = append(p.Rows, BoardRow{Item: row.Item, Count: row.Count})
		}
		out = append(out, p)
	}
	return out
}

// PostCraftRows posts customer's crafting hand-over of rows for crafter in the
// town of at, as a member's session does, and reports whether at is in one.
func (r *StoreRegistry) PostCraftRows(customer, crafter int32, at Point, now time.Time, rows ...BoardRow) bool {
	town, ok := r.Town(at)
	if !ok {
		return false
	}
	var buy []buyRow
	for _, row := range rows {
		buy = append(buy, buyRow{Item: row.Item, Count: row.Count})
	}
	r.PostCraftHandover(customer, crafter, town, buy, now)
	return true
}
