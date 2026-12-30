package warehouse

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Materials a workshop asks for (#1596, docs/new-brain/warehouse.md "Wanted
// materials"): a private deposit leaves them carried, and a private visit made
// anyway takes the stored ones back out for the customer sale.

// depositable are the rows of a private deposit but those of a material a workshop
// asks for (Hooks.Wanted). The weight and slot limits come first: in the half-speed
// band or with a full bag every row goes in. A valuable goes in too: the bot never
// sells it (D33).
func (w *Warehouse) depositable(rows []Row, now time.Time) []Row {
	h, world := &w.d.Hooks, w.d.World
	if h.Wanted == nil || view.Slowed(world) || view.BagFull(world) {
		return rows
	}
	return slices.DeleteFunc(slices.Clone(rows), func(r Row) bool {
		it, ok := world.Inventory.Items[r.Object]
		if !ok {
			it = Item{ObjectID: r.Object, TemplateID: r.TemplateID, Count: r.Count}
		}
		return h.Wanted(r.TemplateID, now) && (h.Valuable == nil || !h.Valuable(it))
	})
}

// takeBack are the rows of the private warehouse's contents a visit takes out
// (Hooks.TakeBack), less the valuables, which the valuables' ledger holds there.
func (w *Warehouse) takeBack(contents []botclient.WarehouseItem, now time.Time) []Row {
	h := &w.d.Hooks
	if h.TakeBack == nil {
		return nil
	}
	stored := make([]Row, 0, len(contents))
	for _, it := range contents {
		if it.Count <= 0 || h.Valuable != nil && h.Valuable(Item{ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count, Enchant: it.Enchant}) {
			continue
		}
		stored = append(stored, Row{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
	}
	slices.SortFunc(stored, func(a, c Row) int { return int(a.Object) - int(c.Object) })
	return h.TakeBack(stored, now)
}
