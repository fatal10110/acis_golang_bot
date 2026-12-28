package project

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// A recipe project's priority (docs/crafter-market.md section 7.4, "Priority", D56, D57): the spot
// choice hunts the project's drop-only ingredients (Hunt); once a known workshop covers every step of
// its chain, the shop errand buys the ingredients a spawned merchant sells and the market errand the
// others from sell stores at most at their reference price, both in the budget's project tier between
// the supplies and the gear, bounded by ProjectShare; a visit saves for no gear piece of the slot the
// product fills. The purchases go through the shop and market errands' existing senders and their
// pacing: nothing here sends.

// plan plans the open project's chain over the bot's stock (the market's ChainStock) when the project
// changed, the private warehouse's contents became known or every replan: at the first known workshop
// that covers every step (workshopPlan), else at any level (input); its base materials it cannot
// buy (view.Finds.Hunted) are what the spot choice hunts. With no open project the plan is cleared.
func (p *Project) plan(now time.Time) {
	id := p.d.Book.Open().Recipe
	if id == 0 {
		p.clearPlan()
		return
	}
	known := p.d.Warehouse.Private().Known
	if p.planFor == id && now.Before(p.nextPlan) && p.stockKnown == known {
		return
	}
	p.planFor, p.nextPlan, p.stockKnown = id, now.Add(replan), known
	inv, stock := p.d.Market.ChainStock()
	need, capable := p.workshopPlan(id, inv, stock, now)
	if !capable {
		var ok bool
		if need, ok = craftplan.Shortfall(p.input(inv, stock), craftplan.DefaultConfig(), id, 1); !ok || need.Exhausted {
			need = craftplan.Need{}
		}
	}
	m := p.travel()
	p.capable, p.lacks, p.hunt = capable, need.Lacks, nil
	p.carriedAt = make(map[int32]int32, len(need.Lacks))
	for _, g := range need.Lacks {
		p.carriedAt[g.ItemID] = p.carried(g.ItemID)
		if g.ItemID == adenaID || !p.finds.Hunted(m, g.ItemID) {
			continue
		}
		if p.hunt == nil {
			p.hunt = make(map[int32]bool)
		}
		p.hunt[g.ItemID] = true
	}
}

// clearPlan forgets the project's plan: nothing is hunted or bought for it.
func (p *Project) clearPlan() {
	p.planFor, p.nextPlan, p.capable, p.lacks, p.carriedAt, p.hunt, p.stockKnown = 0, time.Time{}, false, nil, nil, nil, false
}

// workshopPlan is recipe's chain planned from inventory inv and private warehouse stock at the first
// known workshop that covers every step (section 7.4, "buying waits for a capable workshop"): a board
// workshop listing by its crafter's Create Item and max MP and by listing every step but recipe (a
// board workshop can register the scroll, #797, but only the scroll, #831), then a seen player workshop
// no listing names only by listing every step. false when none does.
func (p *Project) workshopPlan(recipe int32, inv, stock map[int32]int64, now time.Time) (craftplan.Need, bool) {
	mk := p.d.Market
	board := make(map[int32]bool)
	for _, l := range mk.Board(now).Listings() {
		if l.Kind() != botclient.StoreKindManufacture {
			continue
		}
		board[l.Owner()] = true
		if need, ok := mk.WorkshopNeed(mk.BoardWorkshop(l), recipe, inv, stock, recipe); ok {
			return need, true
		}
	}
	for _, w := range mk.KnownWorkshops(now) {
		if board[w.Owner] {
			continue
		}
		if need, ok := mk.WorkshopNeed(w, recipe, inv, stock, 0); ok {
			return need, true
		}
	}
	return craftplan.Need{}, false
}

// Lacks are the project's base materials still to buy, once a capable workshop is known (plan): each
// lack of the plan less what the bot carries of it over what it carried then; those a spawned merchant
// sells when sold, the others when not. Adena is never a material. None while a reachable private
// warehouse's contents are unknown: the session's first town visit runs the shop and market errands
// ahead of the project's warehouse look (Queue), and the warehouse may hold the lacks. It is market's
// Hooks.ProjectLacks. Off: none.
func (p *Project) Lacks(sold bool) []needs.Row {
	if !p.On() || !p.capable || p.planFor == 0 || p.planFor != p.d.Book.Open().Recipe ||
		!p.d.Warehouse.Private().Known && len(p.travel().Keepers()) > 0 {
		return nil
	}
	var out []needs.Row
	for _, g := range p.lacks {
		if g.ItemID == adenaID || p.travel().SpawnedSold()[g.ItemID] != sold {
			continue
		}
		if n := g.Count - max(p.carried(g.ItemID)-p.carriedAt[g.ItemID], 0); n > 0 {
			out = append(out, needs.Row{Item: g.ItemID, Count: n})
		}
	}
	return out
}

// Wants are the project's wants on the kernel's list of needs: the lacks a spawned merchant sells, in
// the project tier. Off: none.
func (p *Project) Wants() []needs.Want {
	var out []needs.Want
	for _, r := range p.Lacks(true) {
		out = append(out, needs.Want{Row: r, Tier: needs.TierProject})
	}
	return out
}

// Share is the most a visit spends on the project tier with left adena past its floor:
// ProjectPolicy.Share percent of it, 0 for none (market's Hooks.ProjectShare). Off: 0.
func (p *Project) Share(left int64) int64 {
	if !p.on() {
		return 0
	}
	return view.ProjectShare(p.d.Persona, left)
}

// Hunt are the open project's drop-only ingredients the spot choice hunts (spots' Hooks.ProjectHunt):
// none without a plan. Off: none.
func (p *Project) Hunt() map[int32]bool {
	if !p.on() {
		return nil
	}
	return p.hunt
}

// Units are the open project's drop-only ingredients still to come, by item: the units the plan lacks
// less those that came since (market's Hooks.ProjectUnits, as projectPieces reads them). Off: none.
func (p *Project) Units() map[int32]int32 {
	if !p.on() || len(p.hunt) == 0 {
		return nil
	}
	units := make(map[int32]int32)
	for _, g := range p.lacks {
		if p.hunt[g.ItemID] {
			units[g.ItemID] += g.Count
		}
	}
	for id := range units {
		if n := units[id] - max(p.carried(id)-p.carriedAt[id], 0); n > 0 {
			units[id] = n
		} else {
			delete(units, id)
		}
	}
	return units
}

// slot is the slot the open project's product fills, SlotNone when there is no project or its product
// is no gear piece: a visit saves for no gear goal piece of that slot (Unsaved).
func (p *Project) slot() botclient.GearSlot {
	if !p.On() {
		return botclient.SlotNone
	}
	o := p.d.Book.Open()
	if o.Recipe == 0 {
		return botclient.SlotNone
	}
	if s, ok := p.d.Gear.SlotOfTemplate(o.Product); ok {
		return s
	}
	return botclient.SlotNone
}

// Unsaved is gear goal goal less its pieces of the slot the open project's product fills (slot), a new
// slice when it drops any (shop's and market's Hooks.Unsaved). Off: the goal as it is.
func (p *Project) Unsaved(goal []int32) []int32 {
	ps := p.slot()
	if ps == botclient.SlotNone {
		return goal
	}
	var out []int32
	for _, id := range goal {
		if s, ok := p.d.Gear.SlotOfTemplate(id); ok && s == ps {
			continue
		}
		out = append(out, id)
	}
	return out
}
