package workshop

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	// waitGrade is the lowest grade of a product whose wait the workshop logs: C (the crystal
	// grade of botclient.GearItem.Grade, 1 for D).
	waitGrade = 2
	// waitLines caps the lines one town spell logs.
	waitLines = 16
)

// Wait is what a learned target waits for: the base materials its chain still lacks from what the
// workshop carries and stores (craftplan.Shortfall, one craft), by template. Adena is not listed:
// it is the workshop's floor's, not a material to wait for.
type Wait struct {
	Product, Recipe int32
	// Lacks are the base materials short, ascending by template; empty for a chain the stock
	// covers.
	Lacks []datapack.Ingredient
}

// Waits are the waits of every learned target of the C grade or better, best value first, each
// planned alone against the whole stock: what each known C-grade recipe waits for (#1574). Off:
// none.
func (w *Workshop) Waits() []Wait {
	if !w.workshops() || w.d.Cfg.Travel.Recipes() == nil {
		return nil
	}
	m := w.d.Cfg.Travel
	carried := view.CraftStock(w.d.World, w.d.Persona, m)
	stock := make(map[int32]int64)
	for _, r := range w.errand().Private().Contents {
		stock[r.TemplateID] += int64(r.Count)
	}
	in := w.input(carried, stock)
	var out []Wait
	for _, t := range craftplan.Targets(in, w.Gear()) {
		if !t.Learned || m.Gear()[t.Product].Grade() < waitGrade {
			continue
		}
		need, ok := craftplan.Shortfall(in, craftplan.DefaultConfig(), t.Recipe, 1)
		if !ok {
			continue
		}
		wt := Wait{Product: t.Product, Recipe: t.Recipe}
		for _, g := range need.Lacks {
			if g.ItemID != adenaID {
				wt.Lacks = append(wt.Lacks, g)
			}
		}
		slices.SortFunc(wt.Lacks, func(a, b datapack.Ingredient) int { return int(a.ItemID) - int(b.ItemID) })
		out = append(out, wt)
	}
	return out
}

// logWaits logs the waits of the town spell (Waits), one line a target, at most waitLines: the
// product, its recipe and each material short with its count ("2130x9 1958x8"), "nothing" for a
// chain the stock covers.
func (w *Workshop) logWaits() {
	for i, wt := range w.Waits() {
		if i == waitLines {
			return
		}
		w.info("workshop waits", "product", wt.Product, "recipe", wt.Recipe, "for", waitText(wt.Lacks))
	}
}

// waitText is lacks as "item x count" pairs, "nothing" for none.
func waitText(lacks []datapack.Ingredient) string {
	if len(lacks) == 0 {
		return "nothing"
	}
	parts := make([]string, len(lacks))
	for i, g := range lacks {
		parts[i] = fmt.Sprintf("%dx%d", g.ItemID, g.Count)
	}
	return strings.Join(parts, " ")
}
