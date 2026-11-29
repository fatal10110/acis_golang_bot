package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// A recipe project's priority (docs/crafter-market.md section 7.4,
// "Priority", D56, D57): the spot choice hunts the project's drop-only
// ingredients (projectSession.hunt, huntWants); once a known workshop
// covers every step of its chain, the shop errand buys the ingredients a
// spawned merchant sells and the market errand the others from sell stores
// at most at their reference price, both in the budget's project tier
// between the supplies and the gear, bounded by ProjectShare; a visit
// saves for no gear piece of the slot the product fills. The purchases go
// through the shop and market errands' existing senders and their pacing:
// nothing here sends.

// projectPlan plans the open project's chain over the bot's stock
// (chainStock) when the project changed, the private warehouse's contents
// became known or every chainReplan: at the
// first known workshop that covers every step (projectWorkshop), else at
// any level (projectInput); its base materials no merchant sells are what
// the spot choice hunts. With no open project the plan is cleared.
func (b *Brain) projectPlan(now time.Time) {
	s, id := &b.proj, b.cfg.projects.open.Recipe
	if id == 0 {
		b.clearProjectPlan()
		return
	}
	if s.planFor == id && now.Before(s.nextPlan) && s.stockKnown == b.wh.private.Known {
		return
	}
	s.planFor, s.nextPlan, s.stockKnown = id, now.Add(chainReplan), b.wh.private.Known
	inv, stock := b.chainStock()
	need, capable := b.projectWorkshop(id, inv, stock, now)
	if !capable {
		var ok bool
		if need, ok = craftplan.Shortfall(b.projectInput(inv, stock), craftplan.DefaultConfig(), id, 1); !ok || need.Exhausted {
			need = craftplan.Need{}
		}
	}
	m := b.cfg.Travel
	s.capable, s.lacks, s.hunt = capable, need.Lacks, nil
	s.carriedAt = make(map[int32]int32, len(need.Lacks))
	for _, g := range need.Lacks {
		s.carriedAt[g.ItemID] = b.carried(g.ItemID)
		if _, sold := m.cheapest[g.ItemID]; sold || g.ItemID == adenaID {
			continue
		}
		if s.hunt == nil {
			s.hunt = make(map[int32]bool)
		}
		s.hunt[g.ItemID] = true
	}
}

// clearProjectPlan forgets the project's plan: nothing is hunted or bought
// for it.
func (b *Brain) clearProjectPlan() {
	s := &b.proj
	s.planFor, s.nextPlan, s.capable, s.lacks, s.carriedAt, s.hunt, s.stockKnown = 0, time.Time{}, false, nil, nil, nil, false
}

// projectWorkshop is recipe's chain planned from inventory inv and private
// warehouse stock at the first known workshop that covers every step
// (section 7.4, "buying waits for a capable workshop"): a board workshop
// listing by its crafter's Create Item and max MP and by listing every step
// but recipe (a board workshop can register the scroll, #797, but only the
// scroll, #831), then a seen player workshop no listing names only by
// listing every step (chainNeed). false when none does.
func (b *Brain) projectWorkshop(recipe int32, inv, stock map[int32]int64, now time.Time) (craftplan.Need, bool) {
	board := make(map[int32]bool)
	for _, l := range b.readBoard(now).listings {
		if l.kind != storeManufacture {
			continue
		}
		board[l.owner] = true
		if need, ok := b.workshopNeed(b.boardWorkshop(l), recipe, inv, stock, recipe); ok {
			return need, true
		}
	}
	for _, w := range b.knownWorkshops(now) {
		if board[w.owner] {
			continue
		}
		if need, ok := b.chainNeed(w, recipe, inv, stock); ok {
			return need, true
		}
	}
	return craftplan.Need{}, false
}

// projectLacks are the project's base materials still to buy, once a
// capable workshop is known (projectPlan): each lack of the plan less what
// the bot carries of it over what it carried then; those a spawned
// merchant sells when sold, the others when not. Adena is never a
// material. None while a reachable private warehouse's contents are
// unknown: the session's first town visit runs the shop and market
// errands ahead of the project's warehouse look (queueProject), and the
// warehouse may hold the lacks.
func (b *Brain) projectLacks(sold bool) []buyRow {
	s := &b.proj
	if !b.projectsOn() || !s.capable || s.planFor == 0 || s.planFor != b.cfg.projects.open.Recipe ||
		!b.wh.private.Known && len(b.cfg.Travel.keepers) > 0 {
		return nil
	}
	var out []buyRow
	for _, g := range s.lacks {
		if g.ItemID == adenaID || b.cfg.Travel.spawnedSold[g.ItemID] != sold {
			continue
		}
		if n := g.Count - max(b.carried(g.ItemID)-s.carriedAt[g.ItemID], 0); n > 0 {
			out = append(out, buyRow{Item: g.ItemID, Count: n})
		}
	}
	return out
}

// projectShare is the most a visit spends on the project tier with left
// adena past its floor: ProjectPolicy.Share percent of it, 0 for none.
func (b *Brain) projectShare(left int64) int64 {
	return max(left, 0) * int64(b.persona.Project.Share) / 100
}

// projectSlot is the slot the open project's product fills, slotNone when
// there is no project or its product is no gear piece: a visit saves for
// no gear goal piece of that slot (unsaved).
func (b *Brain) projectSlot() gearSlot {
	if !b.projectsOn() || b.cfg.projects.open.Recipe == 0 {
		return slotNone
	}
	if g, ok := b.gearItem(b.cfg.projects.open.Product); ok {
		return slotOf(g.part)
	}
	return slotNone
}

// unsaved is gear goal goal less its pieces of the slot the open project's
// product fills (projectSlot), a new slice when it drops any.
func (b *Brain) unsaved(goal []int32) []int32 {
	ps := b.projectSlot()
	if ps == slotNone {
		return goal
	}
	var out []int32
	for _, id := range goal {
		if g, ok := b.gearItem(id); ok && slotOf(g.part) == ps {
			continue
		}
		out = append(out, id)
	}
	return out
}
