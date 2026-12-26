package workshop

import (
	"time"
)

// maxAgain bounds how many make loops one town spell starts again (craftAgain): a spell of an
// hour sees a handful of purchases and hand-overs, never this many. A re-run whose plan finds
// nothing starts no loop and is not counted: the burst of arrivals before a purchase (a GM's
// gifts, the warehouse's withdrawal) cannot spend the bound.
const maxAgain = 8

// craftAgain runs the craft step again in the town spell's sessions step (#1581): when a material
// of a learned target's chain (keepSets) arrives in the carried stock, after the step ended, from
// a shop errand's purchase, a hand-over or a store's buy, the step is armed again, so the craft
// the arrival makes buildable does not wait for the next town spell. It reports whether it armed
// the step: the caller runs craftStep then.
//
// The trigger is a rise of a carried material over the baseline: the first tick at the sessions
// step takes the baseline, a fall lowers it (a sale, a craft), and an arming takes it, so a rise
// arms the step once. A step that finds nothing to make ends on the sessions step at the next
// tick's baseline, and no loop follows; the spell is capped at maxAgain re-runs that start a loop. craftStep keeps
// its own gates (the breaker's hold and streaks, the book, the plan): the re-run sends no packet
// of its own, only the make loop's, bound by the same CraftGap as the spell's first run. A rise
// while a store stands or opens, or a hand-over is claimed, waits, unaltered, until it does not
// (the server's craft returns nothing for an open manufacture store and refuses a busy trade);
// a rise while the step could not run (a hold, a zero streak, an unknown book, dead, the cap) is
// taken into the baseline, so the hold's end does not fire it.
func (w *Workshop) craftAgain(now time.Time) bool {
	cur := w.carriedMaterials(now)
	if !w.againSeen {
		w.againBase, w.againSeen = cur, true
		return false
	}
	rose := false
	for t, n := range cur {
		if n > w.againBase[t] {
			rose = true
			break
		}
	}
	if !rose {
		for t, n := range w.againBase {
			w.againBase[t] = min(n, cur[t])
		}
		return false
	}
	if w.storeStands(now) {
		return false
	}
	w.againBase = cur
	if !w.canCraft(now) || w.agains >= maxAgain {
		return false
	}
	w.step, w.deadline = stepCraft, now.Add(stepTimeout)
	w.info("workshop craft step again", "started", w.agains)
	return true
}

// carriedMaterials counts the carried units of each material of a learned target's chain.
func (w *Workshop) carriedMaterials(now time.Time) map[int32]int64 {
	materials := w.keepSets(now).materials
	cur := make(map[int32]int64)
	for _, it := range w.d.World.Inventory.Items {
		if it.Count > 0 && materials[it.TemplateID] {
			cur[it.TemplateID] += int64(it.Count)
		}
	}
	return cur
}

// storeStands reports whether a private store is opening or open, or a hand-over is claimed: the
// craft waits for the session to end (a manufacture store crafts for its customers only, a trade
// refuses the craft).
func (w *Workshop) storeStands(now time.Time) bool {
	h := &w.hooks
	return h.Active != nil && h.Active() || w.d.World.Self.StoreType != 0 ||
		w.d.Trade.HandoverHolds(now) || w.d.Trade.ClaimLive(now)
}

// canCraft reports whether craftStep would start its make loop at now: the persona's breaker is
// not zero, the hold is over, the recipes are known, the book's pages are known and the bot is
// alive.
func (w *Workshop) canCraft(now time.Time) bool {
	p, book := &w.d.Persona.Crafter, &w.d.World.Recipes
	return !w.d.World.Self.Dead && p.FailStreak > 0 && p.TimeoutStreak > 0 && w.d.Cfg.Travel.Recipes() != nil &&
		!now.Before(w.craftHold) && book.DwarvenKnown && book.CommonKnown
}
