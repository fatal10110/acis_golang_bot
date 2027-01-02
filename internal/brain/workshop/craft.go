package workshop

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// craftStep is the town spell's craft step (docs/crafter-market.md section 1, step 2): it opens
// the recipe book pages the bot does not know, then crystallizes the unwanted gear it carries
// (unwantedGear) and crafts the chains craftplan.Build finds worth it in its own carried stock,
// the stock request's withdrawal landed. It runs the clan crafter's make loop on crafting's own
// cycle: no craft board, no clan, no warehouse step of its own. The step ends, moving the spell
// on to its store sessions, once nothing is left to make, on the weight guard, on the breaker
// (which holds the next spells' crafting for BreakerHold), or when the book stays unknown past
// the step's deadline. It reports whether it holds the turn.
//
// It sends RequestRecipeItemMakeSelf and RequestCrystallizeItem through the make loop: one per
// answer or timeout, at least CraftGap plus up to the jitter apart (the craft gate keeps CraftGap,
// over the server's silent 300 ms ManufactureDelay), and a RequestRecipeBookOpen per unknown page,
// one per recipeReplyTimeout.
func (w *Workshop) craftStep(now time.Time) (Action, bool) {
	cr := w.d.Crafting
	if w.d.World.Self.Dead {
		w.endCraft()
		return Action{}, false
	}
	if !cr.Own() {
		p, book := &w.d.Persona.Crafter, &w.d.World.Recipes
		// A zero breaker would trip on the first answer: such a persona crafts nothing.
		if p.FailStreak <= 0 || p.TimeoutStreak <= 0 || w.d.Cfg.Travel.Recipes() == nil || now.Before(w.craftHold) {
			w.step = stepSessions
			return Action{}, false
		}
		if !(book.DwarvenKnown && book.CommonKnown) {
			if !now.Before(w.deadline) {
				w.step = stepSessions
				return Action{}, false
			}
			return cr.OwnBook(now)
		}
		w.StampProducts(now)
		if !cr.OwnStart(now, w.ownInput) {
			w.endCraft()
			return Action{}, false
		}
	}
	a, ok := cr.OwnNext(now)
	if !cr.Own() {
		return Action{}, false
	}
	return a, ok
}

// ownInput is the planner's input of the craft step: the carried stock alone, the stock request
// already brought what the spell's crafts take. The book is without the recipes of the shots the
// bag holds enough of (shotsFull), so no chain adds to them.
func (w *Workshop) ownInput(inventory map[int32]int64) craftplan.Input {
	in := w.input(inventory, map[int32]int64{})
	in.Book = slices.DeleteFunc(in.Book, func(id int32) bool { return w.shotsFull(in.Recipes[id].Product.ItemID) })
	return in
}

// Replan is the make loop's re-plan for the workshop, after a failed roll, a MissingS2S1 or a
// failed crystallizing: the plan again from what the bot carries now, the step's end when nothing
// is left (crafting's Hooks.OwnReplan). Off: nothing.
func (w *Workshop) Replan(now time.Time) {
	if !w.workshops() {
		return
	}
	if !w.d.Crafting.OwnPlan(now, w.ownInput) {
		w.endCraft()
	}
}

// Trip is the make loop's breaker for the workshop: the step ends and the next spells craft
// nothing for BreakerHold from now. The Bot keeps the hold, so a new session holds it too
// (crafting's Hooks.OwnTrip). Off: nothing.
func (w *Workshop) Trip(now time.Time) {
	if !w.on() {
		return
	}
	hold := now.Add(w.d.Persona.Crafter.BreakerHold)
	w.craftHold = hold
	if l := w.d.Cfg.Link(); l != nil {
		l.SetWorkshopHold(hold)
	}
	w.endCraft()
}

// End ends the craft step (crafting's Hooks.OwnEnd). Off: nothing.
func (w *Workshop) End() { w.endCraft() }
