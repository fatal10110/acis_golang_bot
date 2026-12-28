package market

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// WorkshopCovers reports whether the board workshop l could register the scroll of recipe and
// cover its chain over inventory inv and the private warehouse stock stock by its Create Item
// and max MP and by listing every step but the scroll's recipe: the market's boardWorkshop and
// workshopNeed and the project's covered in one (the trade's Hooks.WorkshopCovers; the first
// two return types botclient keeps unexported). A chain covered lacks nothing but adena,
// which no craft takes from the stock (D19). A workshop whose shelf leaves it no way to learn
// the scroll covers nothing (registers). Off: false.
func (m *Market) WorkshopCovers(l botclient.MarketListing, recipe int32, inv, stock map[int32]int64) bool {
	if !m.on() || m.travel() == nil || !m.registers(l.Owner(), recipe) {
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

// registers reports whether the shelf of owner's workshop, as its roster entry tells it, leaves it
// to learn recipe from a hand-over's scroll (#1614), read as the sellers read it (project's shut):
// not for one whose book has the recipe, nor for one whose page for it is full and either deletes
// nothing (no ReadsDrive: the present brain's) or names the scroll in its skips. A page with a
// place takes it whatever the skips name, since its claim reads the place (trade's takesHandover).
// True with no entry on the roster.
func (m *Market) registers(owner, recipe int32) bool {
	r := m.travel().Recipes()[recipe]
	for _, e := range m.readBoard(m.now()).Roster() {
		if e.Owner() != owner {
			continue
		}
		if slices.Contains(e.Book(), recipe) {
			return false
		}
		full := view.PageFull(m.d.World, m.travel().Recipes(), e.Book(), r.Dwarven)
		return !full || e.ReadsDrive() && !slices.Contains(e.Skip(), r.ScrollID)
	}
	return true
}
