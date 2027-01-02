package workshop

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The workshop's own shot stock (#1725, docs/new-brain/workshop.md "Unload").
// It crafted shots for as long as it had their materials and kept every one of a
// grade a weapon of its own charges, also of the weapon it falls back to under a
// rented one, whose shots it fires only while no rental is worn.

// shotBound is how many shots of template t the workshop keeps (shots.Stock). ok
// is false for an item it crafts as no shot, and for a shot no weapon of its own
// charges, which is stock to sell.
func (w *Workshop) shotBound(t int32) (int32, bool) {
	if !view.WorkshopShot(w.d.Cfg.Travel, t) {
		return 0, false
	}
	return w.d.Shots.Stock(t)
}

// shotsFull reports whether the bag holds the shots of template t the workshop
// keeps, so no craft adds to them.
func (w *Workshop) shotsFull(t int32) bool {
	n, ok := w.shotBound(t)
	return ok && view.Carried(w.d.World, t) >= n
}

// carriedShots are the carried shot stacks, heaviest first.
func (w *Workshop) carriedShots() []Row {
	table := view.ShotTable(w.d.Cfg.Travel)
	var rows []Row
	for _, it := range w.d.World.Inventory.Items {
		if _, shot := table[it.TemplateID]; shot && !it.Equipped {
			rows = append(rows, Row{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
		}
	}
	slices.SortFunc(rows, func(a, b Row) int {
		return cmp.Or(cmp.Compare(w.rowWeight(b), w.rowWeight(a)), cmp.Compare(a.Object, b.Object))
	})
	return rows
}

// bankShots adds to req the shots past what the workshop keeps (shotBound), with
// load, the load req's other rows leave, still past the half-speed band. Nothing
// takes a banked shot back out while the bot keeps its kind, so it banks them
// last, and of a stack only as many as bring the load under unloadPercent.
//
// The stock request runs before the town spell's store sessions, so the excess of
// a product a customer asks for is offered first (#1777): the first request that
// would bank it leaves it carried, for that spell's sell sessions to list, and the
// next one banks what did not sell.
func (w *Workshop) bankShots(req *Request, keep keepSets, load int64) {
	heavy := w.weighs(load, crafterWeightPercent)
	asked := make(map[int32]bool)
	for _, d := range w.d.Market.Board(w.now()).Demand() {
		asked[d.Item()] = true
	}
	// The most a load under unloadPercent of the limit weighs; a load no
	// heavier leaves n below 1.
	most := (int64(w.d.World.Self.MaxLoad)*unloadPercent - 1) / 100
	for _, r := range w.carriedShots() {
		bound, ok := w.shotBound(r.TemplateID)
		unit := w.unit(r.TemplateID)
		if !ok || unit <= 0 {
			continue
		}
		excess := int64(r.Count) - int64(bound)
		if excess < 1 {
			delete(w.offered, r.TemplateID)
			continue
		}
		n := min(excess, (load-most+unit-1)/unit)
		if !heavy || n < 1 {
			continue
		}
		if t := r.TemplateID; keep.products[t] && asked[t] && !w.offered[t] {
			if w.offered == nil {
				w.offered = make(map[int32]bool)
			}
			w.offered[t] = true
			continue
		}
		delete(w.offered, r.TemplateID)
		r.Count = rowCount(n)
		req.Deposit = append(req.Deposit, r)
		load -= w.rowWeight(r)
	}
}

// shotsLine is the carried shots of the town spell's load line, "template x
// carried / kept", the kept "-" for a shot the workshop only sells.
func (w *Workshop) shotsLine() string {
	var text []string
	for _, r := range w.carriedShots() {
		kept := "-"
		if n, ok := w.shotBound(r.TemplateID); ok {
			kept = fmt.Sprint(n)
		}
		text = append(text, fmt.Sprintf("%dx%d/%s", r.TemplateID, r.Count, kept))
	}
	return strings.Join(text, " ")
}
