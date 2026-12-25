package project

import (
	"cmp"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The scroll sale of what a workshop wants (#1551, docs/new-brain/project.md "The scroll sale of the
// wanted"): the want's workshop does not know the scroll's recipe (saleOwners), so the scroll goes to
// it before any other, wherever it lies: carried, it is offered first (PostScrollSale); stored in the
// private warehouse, the visit's request takes it out (saleRows); in either place it is no valuable
// (Wanted), so a valuables round neither deposits nor advertises it.
const (
	// saleVisitPosts is the most scroll sales a town visit posts, one a scroll: a post waits its
	// window (HandoverPostTTL, SaleRosterTTL) unclaimed and holds the customer in town, so a visit's
	// posts are bounded the way its one was. It is also the most scrolls the visit withdraws.
	saleVisitPosts = 3
	// wantedEvery is how often the wanted scrolls are read off the board.
	wantedEvery = time.Second
)

// saleTick is the sale's part of a decision, before the project's own: it ends a withdrawal's wait
// (the next post is due, the scroll now carried), frees the customer's slot of a scroll sale whose
// trade request was refused or unanswered (the trade holds it until the board's entry expires, an
// expired and a sold one it drops itself), and reads the wanted scrolls off the board. Off: nothing.
func (p *Project) saleTick(now time.Time) {
	if !p.on() {
		return
	}
	if p.fetching && !p.d.Warehouse.Running() {
		p.fetching, p.again = false, true
	}
	if h := p.d.Trade.Hand(); h.Failed && h.ID != 0 && h.Sale != 0 && !h.Sells && h.Rows == nil && !p.d.World.Trade.Open() {
		p.d.Trade.DropHandover("refused")
	}
	p.refreshWanted(now)
}

// refreshWanted reads, at most each wantedEvery, the scrolls a workshop that does not know them wants
// on the board and the bot may sell: a sale scroll (the market's SaleScroll) some workshop of some town
// of the board may buy (saleOwners) wants. None with the sale off.
func (p *Project) refreshWanted(now time.Time) {
	if !p.scrollSaleOn() {
		p.wanted = nil
		return
	}
	if p.wanted != nil && now.Sub(p.wantedAt) < wantedEvery {
		return
	}
	p.wantedAt = now
	out := make(map[int32]bool)
	board := p.d.Market.Board(now)
	var towns []int
	for _, w := range board.Wants() {
		s := w.Item()
		if out[s] || p.recipeScrolls()[s] == nil || !p.d.Market.SaleScroll(s) || p.d.Party.CraftAside(s) {
			continue
		}
		if towns == nil {
			towns = p.towns(board)
		}
		for _, town := range towns {
			owners, _ := p.saleOwners(s, town, now)
			if len(p.wants(s, owners, now)) > 0 {
				out[s] = true
				break
			}
		}
	}
	p.wanted = out
}

// towns are the towns of the board's listings and roster, sorted.
func (p *Project) towns(board *botclient.MarketView) []int {
	var out []int
	for _, l := range board.Listings() {
		out = append(out, l.Town())
	}
	for _, e := range board.Roster() {
		out = append(out, e.Town())
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Wanted reports whether scroll template id is one a workshop that does not know it wants on the board
// and the bot sells (the valuables' Hooks.SaleWanted): no valuable, so no round deposits or advertises
// it. Off, or the sale off: false.
func (p *Project) Wanted(id int32) bool { return p != nil && p.wanted[id] }

// saleRows are the rows the visit withdraws from the private warehouse for a sale: one unit of each
// stored scroll that a workshop of the bot's town wants (offer), not carried and not offered this visit,
// the highest want's price first, at most as many as the visit may still post (saleVisitPosts). None
// once the visit asked (fetched), with the sale off, the warehouse's contents unknown or the bot out of
// a board town.
func (p *Project) saleRows(now time.Time) []Row {
	if p.fetched || !p.scrollSaleOn() {
		return nil
	}
	st := p.d.Warehouse.Private()
	town, ok := p.d.Trade.BoardTown(now)
	if !st.Known || !ok {
		return nil
	}
	type pick struct {
		row   Row
		price int32
	}
	var picks []pick
	for _, it := range st.Contents {
		t := it.TemplateID
		if it.Count <= 0 || p.recipeScrolls()[t] == nil || p.carried(t) > 0 || slices.Contains(p.offered, t) ||
			slices.ContainsFunc(picks, func(c pick) bool { return c.row.TemplateID == t }) ||
			!p.d.Market.SaleScroll(t) || p.d.Party.CraftAside(t) {
			continue
		}
		if o := p.offer(t, town, now); o.wanted && len(o.owners) > 0 {
			picks = append(picks, pick{Row{TemplateID: t, Count: 1, Object: it.ObjectID}, o.price})
		}
	}
	slices.SortFunc(picks, func(a, b pick) int {
		return cmp.Or(cmp.Compare(b.price, a.price), cmp.Compare(a.row.TemplateID, b.row.TemplateID))
	})
	var rows []Row
	for _, c := range picks[:min(len(picks), max(saleVisitPosts-len(p.offered), 0))] {
		rows = append(rows, c.row)
	}
	return rows
}
