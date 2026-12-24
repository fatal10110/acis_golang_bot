package project

import (
	"cmp"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Keeps reports whether the open project keeps item template id (the keep hook, section 7.4
// "Warehouse"): its scroll and every material of its chain's steps, intermediates included. It wins
// over a valuable (D57 Q9): the valuables' ProjectKeeps asks it, and the valuable test leaves out what
// the project keeps. Off: false.
func (p *Project) Keeps(id int32) bool {
	if !p.On() || p.d.Book.Open().Recipe == 0 {
		return false
	}
	return p.keepSet()[id]
}

// KeepSet is the templates the open project keeps (market's Hooks.ProjectKeepSet): the scroll and
// every material of its chain's steps. None without an open project. Off: none.
func (p *Project) KeepSet() map[int32]bool {
	if !p.On() || p.d.Book.Open().Recipe == 0 {
		return nil
	}
	return p.keepSet()
}

// keepSet is the templates the open project keeps, built once per recipe from its chain planned from
// nothing.
func (p *Project) keepSet() map[int32]bool {
	id := p.d.Book.Open().Recipe
	if p.keepFor == id && p.keep != nil {
		return p.keep
	}
	recipes := p.travel().Recipes()
	keep := map[int32]bool{recipes[id].ScrollID: true}
	if need, ok := craftplan.Shortfall(p.input(nil, nil), craftplan.DefaultConfig(), id, 1); ok {
		for _, st := range need.Steps {
			for _, g := range recipes[st.Recipe].Materials {
				keep[g.ItemID] = true
			}
		}
	}
	delete(keep, 0)
	delete(keep, adenaID)
	p.keep, p.keepFor = keep, id
	return keep
}

// lost reports whether the open project's scroll is neither carried nor stored: the private warehouse
// is known (the session's first look, or the project's own) and no request is running, whose moves the
// known contents could still lack. A scroll a clan deposit moved (clanMoved) or a hand-over gave a
// workshop is not lost.
func (p *Project) lost() bool {
	w, scroll := p.d.Warehouse, p.Scroll()
	private := w.Private()
	if scroll == 0 || !private.Known || w.Running() || p.carried(scroll) > 0 || p.clanMoved[scroll] > 0 || p.d.Trade.HandoverHanded() {
		return false
	}
	return !slices.ContainsFunc(private.Contents, func(it botclient.WarehouseItem) bool { return it.TemplateID == scroll && it.Count > 0 })
}

// carriedStock is the project's movable carried stock: unequipped, unaugmented, non-quest stacks of the
// templates it keeps that the bot does not keep for its own use (the shop's uses), by object.
func (p *Project) carriedStock() []Row {
	keep := p.keepSet()
	var rows []Row
	for _, it := range p.d.World.Inventory.Items {
		if it.Equipped || it.Augmentation != 0 || it.SubCategory == botclient.SubCategoryQuest || !keep[it.TemplateID] || p.d.Shop.Uses(it.TemplateID) {
			continue
		}
		rows = append(rows, Row{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
	}
	slices.SortFunc(rows, func(a, c Row) int { return cmp.Compare(a.Object, c.Object) })
	return rows
}

// stored is the project's stock in the private warehouse as the bot knows it, by warehouse object.
func (p *Project) stored() []Row { return p.d.Market.StoredOf(p.keepSet()) }

// Complete reports whether the project's stock (carried, plus stored) covers its chain (trade's
// Hooks.ProjectComplete). Off: false.
func (p *Project) Complete() bool {
	if !p.On() || p.Scroll() == 0 {
		return false
	}
	return p.covers(rowCounts(p.carriedStock()), rowCounts(p.stored()))
}

// covers reports whether inventory inv plus private warehouse stock cover the open project's chain:
// its scroll is in them and the chain planned from them lacks nothing.
func (p *Project) covers(inv, stock map[int32]int64) bool {
	_, ok := p.need(inv, stock)
	return ok
}

// need is the open project's chain planned from inventory inv and private warehouse stock; false when
// there is no project, its scroll is in neither, or the chain lacks something.
func (p *Project) need(inv, stock map[int32]int64) (craftplan.Need, bool) {
	scroll := p.Scroll()
	if scroll == 0 || inv[scroll]+stock[scroll] <= 0 {
		return craftplan.Need{}, false
	}
	need, ok := craftplan.Shortfall(p.input(inv, stock), craftplan.DefaultConfig(), p.d.Book.Open().Recipe, 1)
	return need, ok && !need.Exhausted && len(need.Lacks) == 0
}

// rowCounts sums rows' counts by template.
func rowCounts(rows []Row) map[int32]int64 {
	out := make(map[int32]int64)
	for _, r := range rows {
		out[r.TemplateID] += int64(r.Count)
	}
	return out
}

// covered reports whether lacks hold nothing but adena, which no craft takes from the stock (D19).
func covered(lacks []datapack.Ingredient) bool {
	for _, g := range lacks {
		if g.ItemID != adenaID && g.Count > 0 {
			return false
		}
	}
	return true
}

// held is the project's carried stock by template with what the member's clan deposits moved of it
// (clanMoved): the stock a withdrawal by steps needs no more of.
func (p *Project) held() map[int32]int64 {
	inv := rowCounts(p.carriedStock())
	for id, n := range p.clanMoved {
		inv[id] += n
	}
	return inv
}
