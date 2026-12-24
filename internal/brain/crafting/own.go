package crafting

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// The workshop's own cycle (docs/new-brain/workshop.md): the make loop from the bot's own
// stock, which the workshop's craft step runs while the clan cycle stays off. The workshop
// starts it here, re-plans, trips and ends it through its own hooks (Hooks.OwnReplan, OwnTrip,
// OwnEnd); the rest of the loop is the clan crafter's. Every method is safe on a nil receiver
// and answers as a crafter that has no own cycle.

// OwnInput is the planner's input the workshop builds from the stock it carries
// (workshop's workshopInput with the private warehouse's stock left out): the carried stock
// the crystallizing will add to, in; the input, out.
type OwnInput func(inventory map[int32]int64) craftplan.Input

// Own reports whether the cycle is the workshop's own. Off: false.
func (c *Crafting) Own() bool { return c.on() && c.c.own }

// OwnBook opens a page of the recipe book the bot does not know yet, one per
// recipeReplyTimeout: the planner plans only recipes in the book. No open goes out while a
// recipe attempt waits for its page (an open of ours would answer it, #652). Off: no match.
func (c *Crafting) OwnBook(now time.Time) (Action, bool) {
	if !c.on() {
		return Action{}, false
	}
	if e := &c.learn; e.scroll != 0 && (e.opening && now.Before(e.waitUntil) || c.c.bookPending(now)) {
		return Action{}, false
	}
	return c.openBook(now)
}

// OwnStart starts the workshop's make loop at now: the cycle back to its make phase, the gear
// the craft step crystallizes (Hooks.Workshop.Unwanted: every other item the bot carries is its
// own and stays), and the plan from the carried stock. It reports whether anything is left to
// make or crystallize; false leaves the cycle started, for the workshop to end. The bot's last
// book open and its last cycle end survive the reset. Off: false.
func (c *Crafting) OwnStart(now time.Time, input OwnInput) bool {
	if !c.on() || c.d.Cfg == nil || input == nil {
		return false
	}
	y := &c.c
	*y = cycle{own: true, phase: craftMake, deadline: now.Add(crafterPhaseTimeout), bookAt: y.bookAt, ended: y.ended}
	y.crystal = c.ownCrystal()
	return c.OwnPlan(now, input)
}

// ownCrystal is the craft step's crystallizing: every unequipped item the bot carries that
// the workshop does not want (Hooks.Workshop.Unwanted), every other one its own.
func (c *Crafting) ownCrystal() crystalStep {
	cz := crystalStep{own: make(map[int32]bool), want: make(map[int32]int32)}
	unwanted := c.hooks.Workshop.Unwanted
	for _, it := range c.d.World.Inventory.Items {
		if !it.Equipped && unwanted != nil && unwanted(it) {
			cz.want[it.TemplateID] += it.Count
		} else {
			cz.own[it.ObjectID] = true
		}
	}
	return cz
}

// OwnPlan plans the make from the carried stock alone at now: the stock request already
// brought what the spell's crafts take, and the crystals the crystallizing will give count as
// carried. It reports whether anything is left to make or crystallize. Off: false.
func (c *Crafting) OwnPlan(now time.Time, input OwnInput) bool {
	if !c.on() || c.d.Cfg == nil || input == nil {
		return false
	}
	y := &c.c
	inv := view.CraftStock(c.d.World, c.d.Persona, c.d.Cfg.Travel)
	c.crystalsDue(inv, nil, false)
	y.plan = craftplan.Build(input(inv), c.d.Persona.Crafter.Plan)
	y.chain, y.step, y.done, y.pending, y.replan = 0, 0, 0, false, false
	c.advance(now)
	_, ok := y.current()
	return ok || len(c.crystalTargets()) > 0
}

// OwnNext is the make loop's next decision of the own cycle at now (the clan cycle's rule
// "craft" gates on plays, which the workshop's persona fails). Off, or with no own cycle: no
// match.
func (c *Crafting) OwnNext(now time.Time) (Action, bool) {
	if !c.Own() || c.d.Cfg == nil {
		return Action{}, false
	}
	return c.next(now)
}

// OwnReset ends the own cycle: back to idle, the last book open and cycle end kept. Nothing
// for a cycle that is not the workshop's own.
func (c *Crafting) OwnReset() {
	if c.Own() {
		c.c = cycle{bookAt: c.c.bookAt, ended: c.c.ended}
	}
}

// ClearShopGear ends the note of the shop errand's last purchase of the crystal supply's gear
// (NoteBuy): the workshop's stamp of its products does, as the present stampProducts does, so
// a purchase is marked bought (NoteShopGear) once and no later piece of its template is. Off:
// nothing.
func (c *Crafting) ClearShopGear() {
	if c.on() {
		c.shopGear = shopGearBuy{}
	}
}
