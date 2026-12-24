package market

import "github.com/fatal10110/acis_golang_bot/internal/botclient"

// WorkshopCovers reports whether the board workshop l could register the scroll of recipe and
// cover its chain over inventory inv and the private warehouse stock stock by its Create Item
// and max MP and by listing every step but the scroll's recipe: the market's boardWorkshop and
// workshopNeed and the project's covered in one (the trade's Hooks.WorkshopCovers; the first
// two return types botclient keeps unexported). A chain covered lacks nothing but adena,
// which no craft takes from the stock (D19). Off: false.
func (m *Market) WorkshopCovers(l botclient.MarketListing, recipe int32, inv, stock map[int32]int64) bool {
	if !m.on() || m.travel() == nil {
		return false
	}
	need, ok := m.workshopNeed(m.boardWorkshop(l), recipe, inv, stock, recipe)
	if !ok {
		return false
	}
	for _, g := range need.Lacks {
		if g.ItemID != adenaID && g.Count > 0 {
			return false
		}
	}
	return true
}
