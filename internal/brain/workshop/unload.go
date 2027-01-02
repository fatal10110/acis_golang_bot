package workshop

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The unload of the town spell (#1725, docs/new-brain/workshop.md "Unload"). A
// workshop claims a sale and takes a crafting drop only while the load stays under
// the half-speed band, and nothing but the crafts took its stock out of the bag
// again, so one past the band stayed there.
const (
	// unloadPercent is the weight percent the stock request unloads the bag to: under
	// the half-speed band by supplytrip's least shed, so the spell's purchases have
	// room.
	unloadPercent int64 = 40
	// unloadSlots is the free slots it keeps in the bag (view.FreeSlots).
	unloadSlots = 5
)

// unit is the weight of one unit of template t.
func (w *Workshop) unit(t int32) int64 { return int64(w.d.Cfg.Travel.Weights()[t]) }

// weighs reports whether load is percent of the bot's weight limit or more; false
// with the limit unknown.
func (w *Workshop) weighs(load, percent int64) bool {
	limit := int64(w.d.World.Self.MaxLoad)
	return limit > 0 && load*100 >= limit*percent
}

// overfull reports whether a bag of load load with free free slots wants unloading.
func (w *Workshop) overfull(load int64, free int) bool {
	return w.weighs(load, unloadPercent) || free < unloadSlots
}

// Sheds reports whether the town spell's bag wants unloading, so the shop errand
// sells what junk it has (shop's Hooks.Sheds). Off: false.
func (w *Workshop) Sheds() bool {
	return w.workshops() && w.town && w.overfull(int64(w.d.World.Self.Load), view.FreeSlots(w.d.World))
}

// saleStock reports whether template t is stock the workshop keeps only to sell:
// a learned target's product or a sold crystal no chain takes.
func saleStock(keep keepSets, t int32) bool {
	return keep.products[t] || soldCrystal(t) && !keep.materials[t]
}

// unloadable are the carried stacks the town spell may bank beside the materials
// no craft takes, in the order it banks them: first what the bot neither uses nor
// sells (the warehouse's StashRows), then the sale stock, each heaviest stack
// first. Never what the warehouse does not spare (Spare: worn, used, a valuable,
// gear the gear errand wants), what the persona's own hook keeps (StashRows has
// that test of its own, which holds crystal gear too), or sale stock the craft
// step crystallizes. No sale waits for a material of the bag (#1713): a workshop
// makes no customer sale (view.ItemSaleOn).
func (w *Workshop) unloadable(keep keepSets) []Row {
	house, world := w.errand(), w.d.World
	var idle, stock []Row
	for _, r := range house.StashRows() {
		if it := world.Inventory.Items[r.Object]; !keep.materials[it.TemplateID] && !saleStock(keep, it.TemplateID) {
			idle = append(idle, r)
		}
	}
	for _, it := range world.Inventory.Items {
		if !saleStock(keep, it.TemplateID) || !house.Spare(it) || w.unwantedGear(it) ||
			w.holds != nil && w.holds(world, it).Keep {
			continue
		}
		stock = append(stock, Row{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
	}
	for _, rows := range [][]Row{idle, stock} {
		slices.SortFunc(rows, func(a, b Row) int {
			return cmp.Or(cmp.Compare(w.rowWeight(b), w.rowWeight(a)), cmp.Compare(a.Object, b.Object))
		})
	}
	return append(idle, stock...)
}

// rowWeight is the weight of row r.
func (w *Workshop) rowWeight(r Row) int64 { return w.unit(r.TemplateID) * int64(max(r.Count, 1)) }

// unload finishes stock request req, which takes takes for its crafts: with the
// load it leaves at unloadPercent or more, or too few slots free, it banks the
// unloadable stacks until neither holds, and then, with the load still past the
// half-speed band, the shots past what it keeps (bankShots); else it takes
// stored sale stock back out while both have room, so what a fuller spell banked
// is sold after all.
func (w *Workshop) unload(req *Request, keep keepSets, takes map[int32]int64) {
	// The offered marks are the last stock request's alone (bankShots): a request
	// that banks no shot at all drops them too.
	offered := w.offered
	w.offered = nil
	world := w.d.World
	// An unknown slot limit is no bound, and stays none as rows free slots.
	load, free := int64(world.Self.Load), min(view.FreeSlots(world), math.MaxInt32)
	carried := make(map[int32]int64)
	for _, it := range world.Inventory.Items {
		if !it.Equipped {
			carried[it.TemplateID] += int64(it.Count)
		}
	}
	for _, r := range req.Withdraw {
		load += w.rowWeight(r)
		if carried[r.TemplateID] == 0 {
			free--
		}
	}
	for _, r := range req.Deposit {
		load -= w.rowWeight(r)
		if int64(r.Count) == carried[r.TemplateID] {
			free++
		}
	}
	if w.overfull(load, free) {
		for _, r := range w.unloadable(keep) {
			if !w.overfull(load, free) {
				return
			}
			// A stack that weighs nothing frees only a slot.
			if takes[r.TemplateID] > 0 || w.rowWeight(r) == 0 && free >= unloadSlots {
				continue
			}
			req.Deposit = append(req.Deposit, r)
			load -= w.rowWeight(r)
			free++
		}
		w.bankShots(req, keep, load, offered)
		return
	}
	for _, it := range w.errand().Private().Contents {
		t := it.TemplateID
		stored := Item{ObjectID: it.ObjectID, TemplateID: t, Count: it.Count, Enchant: it.Enchant}
		if !saleStock(keep, t) || takes[t] > 0 || free-1 < unloadSlots || !w.errand().Spare(stored) {
			continue
		}
		n := int64(it.Count)
		if unit := w.unit(t); unit > 0 && world.Self.MaxLoad > 0 {
			n = min(n, (int64(world.Self.MaxLoad)*unloadPercent/100-load-1)/unit)
		}
		if n < 1 {
			continue
		}
		row := Row{TemplateID: t, Count: rowCount(n), Object: it.ObjectID}
		req.Withdraw = append(req.Withdraw, row)
		load += w.rowWeight(row)
		free--
	}
}

// fixedLoad is the load the stock request cannot take out of the bag: all but the
// chains' materials and the unloadable stacks.
func (w *Workshop) fixedLoad(keep keepSets) int64 {
	load := int64(w.d.World.Self.Load)
	for _, it := range w.d.World.Inventory.Items {
		if !it.Equipped && keep.materials[it.TemplateID] && !keep.products[it.TemplateID] {
			load -= w.unit(it.TemplateID) * int64(it.Count)
		}
	}
	for _, r := range w.unloadable(keep) {
		load -= w.rowWeight(r)
	}
	return load
}

// heaviestLines is how many stacks the town spell's load line names.
const heaviestLines = 3

// logLoad logs the load the town spell's stock request left (#1725), with the
// heaviest carried stacks ("template x count = weight") while it still wants
// unloading, and with the carried shots and what the workshop keeps of each
// (shotsLine).
func (w *Workshop) logLoad() {
	world := w.d.World
	s := &world.Self
	heaviest := ""
	if w.overfull(int64(s.Load), view.FreeSlots(world)) {
		var rows []Row
		for _, it := range world.Inventory.Items {
			if !it.Equipped {
				rows = append(rows, Row{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
			}
		}
		slices.SortFunc(rows, func(a, b Row) int {
			return cmp.Or(cmp.Compare(w.rowWeight(b), w.rowWeight(a)), cmp.Compare(a.Object, b.Object))
		})
		var text []string
		for _, r := range rows[:min(len(rows), heaviestLines)] {
			text = append(text, fmt.Sprintf("%dx%d=%d", r.TemplateID, r.Count, w.rowWeight(r)))
		}
		heaviest = strings.Join(text, " ")
	}
	w.info("workshop town spell load", "band", view.WeightBand(s.Load, s.MaxLoad), "load", s.Load, "max_load", s.MaxLoad,
		"slots", len(world.Inventory.Items), "slot_limit", s.InvLimit, "heaviest", heaviest, "shots", w.shotsLine())
}
