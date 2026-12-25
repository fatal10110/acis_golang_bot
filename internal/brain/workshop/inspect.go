package workshop

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// Inspect is the workshop's state at now, for the inspection (inspect's Hooks.Workshop); false for
// a bot that plays none. The totals and the open store's kind are the store's (Hooks.Figures,
// Active, Kind, Products), the hunt's wants and targets the spots' and the lacks the buy store's
// (Hooks.BuyNeeds).
func (w *Workshop) Inspect(now time.Time) (botclient.WorkshopInspection, bool) {
	if !w.workshops() {
		return botclient.WorkshopInspection{}, false
	}
	h, book, m := &w.hooks, &w.d.World.Recipes, w.d.Cfg.Travel
	var f Figures
	if h.Figures != nil {
		f = h.Figures()
	}
	out := botclient.WorkshopInspection{
		Dwarven: len(book.Dwarven), Common: len(book.Common),
		Sales: f.Sales, Fees: f.Fees, Orders: f.Orders, Spent: f.Spent, Bought: f.Bought, Farms: w.Farms(now),
	}
	out.DwarvenRoom, out.CommonRoom = view.BookRoom(w.d.World)
	carried, stock := view.CraftStock(w.d.World, w.d.Persona, m), make(map[int32]int64)
	for _, r := range w.errand().Private().Contents {
		stock[r.TemplateID] += int64(r.Count)
	}
	for _, t := range craftplan.Targets(w.input(carried, stock), w.Gear()) {
		if len(out.Targets) == inspectTargets {
			break
		}
		wt := botclient.WorkshopTarget{Product: t.Product, Recipe: t.Recipe, Scroll: t.Scroll, Learned: t.Learned, Value: t.Value, RecipeWorth: view.RecipeWorth(w.d.Persona, t)}
		if !t.Learned {
			// The sources at the server's drop rates (#1549), the likeliest first.
			src := botclient.RatedScrollSources(m.ScrollSources()[t.Scroll], view.DropRates(w.d.Cfg))
			wt.Sources = src[:min(len(src), inspectSources)]
		}
		out.Targets = append(out.Targets, wt)
	}
	hunt := w.d.Spots.HuntWants(now)
	for _, id := range slices.Sorted(maps.Keys(hunt)) {
		out.HuntWants = append(out.HuntWants, botclient.HuntWant{Item: id, Worth: hunt[id]})
	}
	targets, spoils := w.d.Spots.HuntTargets(now)
	out.HuntTargets, out.HuntSpoils = slices.Clone(targets), spoils
	if h.BuyNeeds != nil {
		need := h.BuyNeeds()
		for _, id := range slices.Sorted(maps.Keys(need)) {
			out.Lacks = append(out.Lacks, botclient.MaterialCount{TemplateID: id, Count: need[id]})
		}
	}
	if h.Active != nil && h.Active() {
		switch {
		case h.Kind != nil && h.Kind() == Manufacture:
			out.Store = "manufacture"
		case h.Kind != nil && h.Kind() == Buy:
			out.Store = "buy"
		case h.Products != nil && h.Products():
			out.Store = "products"
		default:
			out.Store = "sell"
		}
		out.Gain = f.Gain
	}
	return out, true
}
