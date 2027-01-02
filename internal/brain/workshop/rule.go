package workshop

import (
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// emptyRequest reports whether req asks for nothing.
func emptyRequest(req Request) bool {
	return !req.Look && len(req.Withdraw) == 0 && len(req.Deposit) == 0
}

// Rule is the workshop's rule 9 errand "workshop" (docs/crafter-market.md section 1), after
// "craft": in its town spell it queues the session's first look at the private warehouse, then
// the stock request, as SourceWorkshop requests of the private queue that rule "warehouse" runs;
// recipe scrolls are rule "recipe"'s (Learn). Then the craft step (craftStep), which holds the
// turn while it crafts and states its own pacing. At the sessions step it picks the next store
// session (pickSession), which rule "store" opens; the store sessions are bound by the store
// kinds' pacing. Off: no match.
func (w *Workshop) Rule(now time.Time) (Action, bool) {
	if !w.workshops() || w.d.World.Self.InCombat || !w.Rotate(now) {
		return Action{}, false
	}
	e := w.errand()
	if w.step == stepLook {
		switch {
		case !w.keeper(now):
			// No keeper serves this town: no look, no stock (#835).
			e.Put(warehouse.SourceWorkshop, Request{})
			w.step, w.deadline = stepCraft, now.Add(stepTimeout)
		case e.Private().Known:
			e.Put(warehouse.SourceWorkshop, Request{})
			w.step, w.deadline = stepStock, now.Add(stepTimeout)
		case now.Before(w.deadline):
			// Queued again from its own state each tick until it ran.
			e.Put(warehouse.SourceWorkshop, w.request(Request{Look: true}))
			return Action{}, false
		default:
			e.Put(warehouse.SourceWorkshop, Request{})
			w.step, w.deadline = stepCraft, now.Add(stepTimeout)
		}
	}
	if w.step == stepStock {
		switch {
		case !w.queued:
			req := w.stockRequest(now)
			if emptyRequest(req) {
				w.step, w.deadline = stepCraft, now.Add(stepTimeout)
				break
			}
			e.Put(warehouse.SourceWorkshop, w.request(req))
			w.queued = true
		case e.Running() && e.From() == warehouse.SourceWorkshop:
			// The errand runs it.
		case e.Queued(warehouse.SourceWorkshop) && now.Before(w.deadline):
			// It waits its turn.
		default:
			e.Put(warehouse.SourceWorkshop, Request{})
			w.step, w.deadline = stepCraft, now.Add(stepTimeout)
		}
	}
	if w.step == stepCraft {
		if !w.waitsLogged {
			w.waitsLogged = true
			w.logLoad()
			w.logWaits()
		}
		w.trackAgain(now)
		if a, ok := w.craftStep(now); ok || w.step == stepCraft {
			return a, ok
		}
	}
	if w.step == stepSessions {
		if a, ok := w.walkBack(now); ok {
			return a, true
		}
		if w.craftAgain(now) {
			// A material the plan wants arrived: the craft step again (#1581).
			a, ok := w.craftStep(now)
			if w.d.Crafting.Own() {
				w.agains++
			}
			if ok || w.step == stepCraft {
				return a, ok
			}
		}
		w.pickSession(now)
	}
	return Action{}, false
}

// keeper reports whether a private keeper may serve the town spell's requests, as the warehouse
// errand picks one: a keeper in sight or a keeper spawn within the persona's Reach of the anchor,
// not one known to keep no private warehouse nor one shunned. Without one the warehouse steps are
// skipped (#835): a town with no keeper in reach has nothing to look at.
func (w *Workshop) keeper(now time.Time) bool {
	m, e := w.d.Cfg.Travel, w.errand()
	reach := int64(w.d.Persona.Workshop.Reach) * int64(w.d.Persona.Workshop.Reach)
	near := func(npcID int32, at Point) bool {
		dx, dy := int64(w.anchor.X-at.X), int64(w.anchor.Y-at.Y)
		return m.Keepers()[npcID] && !e.NoPrivate(npcID) && !e.Shunned(npcID, now) && dx*dx+dy*dy <= reach
	}
	for _, o := range w.d.World.Objects {
		if o.Kind == botclient.KindNPC && !o.Dead && near(o.NPCID, o.Position(now)) {
			return true
		}
	}
	for npcID := range m.Keepers() {
		for _, at := range m.Spawns()[npcID] {
			if near(npcID, at) {
				return true
			}
		}
	}
	return false
}

// walkBack walks the bot back to where its town spell began before a store session (#835): the
// warehouse steps walk it to the private keeper nearest the anchor, which may stand past
// StoreTownRadius from the town's gatekeeper (Gludin's stands 3928 away), where the store registry
// has no place and no session would open. It starts only out of every town of the registry, to an
// anchor inside one, and once started walks all the way, so the store opens at the anchor and not
// on the town's edge, the bot at a standstill. It walks through the walker (one
// MoveBackwardToLocation per checked segment, through the frame pacer) and holds the turn while
// it walks. A walk that arrives ends; one that ends unreachable or runs stepTimeout is not tried
// again this spell, and the sessions go on where the bot stands.
func (w *Workshop) walkBack(now time.Time) (Action, bool) {
	r, h := w.d.Cfg.Stores, &w.hooks
	if r == nil || w.d.Walker == nil || h.Active != nil && h.Active() || w.d.World.Self.StoreType != 0 ||
		h.Called != nil && h.Called() || !w.backBy.IsZero() && !now.Before(w.backBy) {
		return Action{}, false
	}
	if w.backBy.IsZero() {
		if _, in := r.Town(w.d.World.Self.Position(now)); in {
			return Action{}, false
		}
		if _, ok := r.Town(w.anchor); !ok {
			return Action{}, false
		}
		w.backBy = now.Add(stepTimeout)
	}
	switch a, st := w.d.Walker.GoTo(w.anchor, botclient.AnchorArrive, walk.Place, now); st {
	case walk.Walking:
		return a, true
	case walk.Arrived:
		w.backBy = time.Time{}
	default:
		w.backBy = now
	}
	return Action{}, false
}

// request is req at the private keeper nearest where the town spell began.
func (w *Workshop) request(req Request) Request {
	req.Anchor, req.Reach = w.anchor, w.d.Persona.Workshop.Reach
	return req
}

// rowCount is n as a warehouse row's count, at most the largest int32.
func rowCount(n int64) int32 { return int32(min(n, math.MaxInt32)) }

// stockRequest is the town spell's stock request (docs/crafter-market.md section 1, step 1):
// withdraw what the chains of this spell's crafts take that the bot does not carry (the best
// crafts learned targets the stock covers, and beside them one craft of each learned shot target
// the stock covers and the bag holds too few of (shotsFull)), deposit the keep hook's materials no
// such chain takes, and keep one unit of every base material carried, withdrawing one when none is:
// what the buy store may list (#791);
// withdraw the unwanted gear the craft step crystallizes (gearRows); withdraw and keep the
// planned exchange's crystals (the Crystal C batch); and unload a bag that nears the half-speed
// band or its slot limit (unload).
func (w *Workshop) stockRequest(now time.Time) Request {
	keep := w.keepSets(now)
	carried := view.CraftStock(w.d.World, w.d.Persona, w.d.Cfg.Travel)
	stock := make(map[int32]int64)
	for _, r := range w.errand().Private().Contents {
		stock[r.TemplateID] += int64(r.Count)
	}
	in := w.input(carried, stock)
	// left is the stock the crafts picked so far leave: each next craft is checked against it, so
	// two crafts never count the same material.
	left := in
	left.Inventory, left.Stock = maps.Clone(carried), maps.Clone(stock)
	takes := make(map[int32]int64)
	n := 0
	m := w.d.Cfg.Travel
	targets := craftplan.Targets(in, w.Gear())
	taken := make(map[int32]bool)
	// held is the load the bag keeps past this spell's crafts: what it cannot take
	// out, and the parts of the chains that wait for a purchase.
	held := w.fixedLoad(keep)
	// Two passes over the targets by value: the chains the stock covers whole (and a shot's), then,
	// for the crafts slots left, the gear chains that wait for a purchase and nothing else
	// (view.SoldChain: the market's plan has the shop errand buy it, #1574, so the chain's parts
	// stay carried). A chain waiting for its purchase never takes the slot of one that can be
	// crafted now.
	for pass := range 2 {
		for _, t := range targets {
			shot := view.WorkshopShot(m, t.Product)
			if !t.Learned || taken[t.Recipe] || n == crafts && !shot || shot && w.shotsFull(t.Product) {
				continue
			}
			need, ok := craftplan.Shortfall(left, craftplan.DefaultConfig(), t.Recipe, 1)
			if !ok || need.Exhausted {
				continue
			}
			whole := !slices.ContainsFunc(need.Lacks, func(g datapack.Ingredient) bool { return g.ItemID != adenaID })
			if pass == 0 && !whole || pass == 1 && (shot || whole || !view.SoldChain(m, left, craftplan.DefaultConfig(), t.Recipe, need)) {
				continue
			}
			if pass == 1 {
				// A waiting chain's parts stay carried, so it is taken only while
				// they leave the bag under the half-speed band (#1725).
				var parts int64
				for _, g := range need.Takes {
					parts += w.unit(g.ItemID) * int64(g.Count)
				}
				if w.weighs(held+parts, crafterWeightPercent) {
					continue
				}
				held += parts
			}
			taken[t.Recipe] = true
			for _, g := range need.Takes {
				id, c := g.ItemID, int64(g.Count)
				takes[id] += c
				from := min(c, left.Inventory[id])
				left.Inventory[id] -= from
				left.Stock[id] = max(0, left.Stock[id]-(c-from))
			}
			if !shot {
				n++
			}
		}
	}
	// The planned exchange's crystals (the Crystal C batch) are carried to it: withdrawn, never
	// deposited.
	if o, ok := w.d.Multisell.Planned(); ok {
		for i, c := range o.Crystals {
			takes[exchangeCrystals[i]] += c
		}
	}
	var req Request
	withdrawn := make(map[int32]bool)
	for _, id := range slices.Sorted(maps.Keys(takes)) {
		if c := min(stock[id], takes[id]-carried[id]); c > 0 {
			req.Withdraw = append(req.Withdraw, Row{TemplateID: id, Count: rowCount(c)})
			withdrawn[id] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(keep.base)) {
		if carried[id] == 0 && !withdrawn[id] && stock[id] > 0 {
			req.Withdraw = append(req.Withdraw, Row{TemplateID: id, Count: 1})
		}
	}
	req.Withdraw = append(req.Withdraw, w.gearRows()...)
	for _, id := range slices.Sorted(maps.Keys(carried)) {
		if !keep.materials[id] || keep.products[id] || w.recipeScroll(id) {
			continue
		}
		hold := takes[id]
		if keep.base[id] {
			hold = max(hold, 1)
		}
		if c := carried[id] - hold; c > 0 {
			req.Deposit = append(req.Deposit, Row{TemplateID: id, Count: rowCount(c)})
		}
	}
	w.unload(&req, keep, takes)
	return req
}

// exchangeCrystals are the crystals of an exchange offer, in the order of Offer.Crystals.
var exchangeCrystals = [2]int32{botclient.CrystalD, botclient.CrystalC}

// gearRows are the stock request's withdrawal rows of the private warehouse's unwanted gear
// (unwantedGear), for the craft step to crystallize: the travel map's CrystallizeWant pick, at
// most crystallizePerCycle items and no more weight than the weight guard's room.
func (w *Workshop) gearRows() []Row {
	level, s := w.d.World.Skills[skillCrystallize].Level, &w.d.World.Self
	if level <= 0 {
		return nil
	}
	var room int64
	if s.MaxLoad > 0 {
		if room = int64(s.MaxLoad)*crafterWeightPercent/100 - int64(s.Load); room <= 0 {
			return nil
		}
	}
	var contents []botclient.WarehouseItem
	for _, it := range w.errand().Private().Contents {
		if w.unwantedGear(Item{TemplateID: it.TemplateID, Count: it.Count}) {
			contents = append(contents, it)
		}
	}
	want := w.d.Cfg.Travel.CrystallizeWant(contents, nil, level, room)
	rows := make([]Row, 0, len(want))
	for _, t := range slices.Sorted(maps.Keys(want)) {
		rows = append(rows, Row{TemplateID: t, Count: want[t]})
	}
	return rows
}
