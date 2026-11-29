package botclient

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// workshopCraft is the town spell's craft step (docs/crafter-market.md
// section 1, step 2): it opens the recipe book pages the bot does not know,
// then crystallizes the unwanted gear it carries (workshopCrystal) and
// crafts the chains craftplan.Build finds worth it in its own carried stock,
// the stock request's withdrawal landed. It runs the clan crafter's make
// loop (craftNext) on the brain's crafterCycle, marked own: no craft board,
// no clan, no warehouse step of its own. The step ends, moving the spell on
// to its store sessions, once nothing is left to make, on the weight guard,
// on the breaker (which holds the next spells' crafting for BreakerHold),
// or when the book stays unknown past the step's deadline. It reports
// whether it holds the turn.
//
// It sends RequestRecipeItemMakeSelf and RequestCrystallizeItem through the
// make loop: one per answer or timeout, at least craftGap plus up to
// craftJitter apart (gateCraft keeps craftGap, over the server's silent
// 300 ms ManufactureDelay), and a RequestRecipeBookOpen per unknown page,
// one per recipeReplyTimeout (openBook).
func (b *Brain) workshopCraft(now time.Time) (Action, bool) {
	c, w := &b.craft, &b.ws
	if b.world.Self.Dead {
		b.endWorkshopCraft()
		return Action{}, false
	}
	if !c.own {
		p, book := &b.persona.Crafter, &b.world.Recipes
		// A zero breaker would trip on the first answer: such a persona
		// crafts nothing.
		if p.FailStreak <= 0 || p.TimeoutStreak <= 0 || b.cfg.Travel.recipes == nil || now.Before(w.craftHold) {
			w.step = wsSessions
			return Action{}, false
		}
		if !(book.DwarvenKnown && book.CommonKnown) {
			if !now.Before(w.deadline) {
				w.step = wsSessions
				return Action{}, false
			}
			// A recipe attempt's open waits for its page, and an open of
			// ours would answer it (#652), as in ruleCraft.
			if e := &b.learn; e.scroll != 0 && (e.opening && now.Before(e.waitUntil) || c.bookPending(now)) {
				return Action{}, false
			}
			return b.openBook(now)
		}
		*c = crafterCycle{own: true, phase: craftMake, deadline: now.Add(crafterPhaseTimeout), bookAt: c.bookAt, ended: c.ended}
		c.crystal = b.workshopCrystal()
		b.workshopMakePlan(now)
		if _, ok := c.current(); !ok && len(b.crystalTargets()) == 0 {
			b.endWorkshopCraft()
			return Action{}, false
		}
	}
	a, ok := b.craftNext(now)
	if !c.own {
		return Action{}, false
	}
	return a, ok
}

// workshopMakePlan plans the make from the carried stock alone: the stock
// request already brought what the spell's crafts take, and the crystals
// the crystallizing will give count as carried (crystalsDue). The plan's
// scrolls are rule "recipe"'s (workshopLearn), never withdrawn here.
func (b *Brain) workshopMakePlan(now time.Time) {
	c := &b.craft
	inv := b.craftStock()
	b.crystalsDue(inv, nil, false)
	c.plan = craftplan.Build(b.workshopInput(inv, map[int32]int64{}), b.persona.Crafter.Plan)
	c.chain, c.step, c.done, c.pending, c.replan = 0, 0, 0, false, false
	b.craftAdvance(now)
}

// workshopReplan is the make loop's re-plan for the workshop, after a failed
// roll, a MissingS2S1 or a failed crystallizing: the plan again from what
// the bot carries now, the step's end when nothing is left.
func (b *Brain) workshopReplan(now time.Time) {
	b.workshopMakePlan(now)
	if _, ok := b.craft.current(); !ok && len(b.crystalTargets()) == 0 {
		b.endWorkshopCraft()
	}
}

// tripWorkshopCraft is the make loop's breaker for the workshop: the step
// ends and the next spells craft nothing for BreakerHold from now. The Bot
// keeps the hold, so a new session holds it too.
func (b *Brain) tripWorkshopCraft(now time.Time) {
	hold := now.Add(b.persona.Crafter.BreakerHold)
	b.ws.craftHold = hold
	if l := b.cfg.link; l != nil {
		l.workshopHold = hold
	}
	b.endWorkshopCraft()
}

// endWorkshopCraft ends the craft step: the cycle back to idle, the spell on
// to its store sessions. The products and leftovers stay carried: the
// sessions sell the products (#789), the next stock request deposits the
// materials no craft takes.
func (b *Brain) endWorkshopCraft() {
	c := &b.craft
	if c.own {
		*c = crafterCycle{bookAt: c.bookAt, ended: c.ended}
	}
	if b.ws.step == wsCraft {
		b.ws.step = wsSessions
	}
}

// workshopCrystal is the craft step's crystallizing: every unequipped item
// the bot carries of the templates it does not want (unwantedGear). The
// make loop asks for the +0 unaugmented ones worth it (crystalTargets).
func (b *Brain) workshopCrystal() crystalStep {
	cz := crystalStep{own: make(map[int32]bool), want: make(map[int32]int32)}
	for _, it := range b.world.Inventory.Items {
		if !it.Equipped && b.unwantedGear(it) {
			cz.want[it.TemplateID] += it.Count
		}
	}
	return cz
}

// unwantedGear reports whether the workshop crystallizes gear item it
// (docs/crafter-market.md section 1, step 2): its crystals worth more than
// it at the Crystallize level the bot has (worthCrystallizing: D-grade from
// the Artisan on, C-grade from the Warsmith on), and no target, sale or wear
// wants it: not kept by the keep hook (a learned target's product or
// material, a scroll), not wanted by the market board's demand, not the
// gear errand's next piece to wear (wearsNext).
func (b *Brain) unwantedGear(it Item) bool {
	if _, ok := b.cfg.Travel.worthCrystallizing(it.TemplateID, b.world.Skills[skillCrystallize].Level); !ok {
		return false
	}
	if b.hold(it).Keep || b.wearsNext(it) {
		return false
	}
	return !slices.ContainsFunc(b.board.demand, func(d marketDemand) bool { return d.item == it.TemplateID })
}

// workshopGearRows are the stock request's withdrawal rows of the private
// warehouse's unwanted gear (unwantedGear), for the craft step to
// crystallize: crystallizeWant's pick, at most crystallizePerCycle items and
// no more weight than the weight guard's room.
func (b *Brain) workshopGearRows() []WarehouseRow {
	level, s := b.world.Skills[skillCrystallize].Level, &b.world.Self
	if level <= 0 {
		return nil
	}
	var room int64
	if s.MaxLoad > 0 {
		if room = int64(s.MaxLoad)*crafterWeightPercent/100 - int64(s.Load); room <= 0 {
			return nil
		}
	}
	var contents []WarehouseItem
	for _, it := range b.wh.private.Contents {
		if b.unwantedGear(Item{TemplateID: it.TemplateID, Count: it.Count}) {
			contents = append(contents, it)
		}
	}
	want := b.cfg.Travel.crystallizeWant(contents, nil, level, room)
	rows := make([]WarehouseRow, 0, len(want))
	for _, t := range slices.Sorted(maps.Keys(want)) {
		rows = append(rows, WarehouseRow{TemplateID: t, Count: want[t]})
	}
	return rows
}
