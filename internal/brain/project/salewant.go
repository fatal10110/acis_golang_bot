package project

import (
	"cmp"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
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
	// saleVisitWait is the most one town visit waits on its sale posts, from the first: one post's
	// longest window. A later post waits what is left of it, and none is made with less than
	// HandoverPostTTL left (#1610).
	saleVisitWait = botclient.SaleRosterTTL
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
		p.passed = append(p.passed, h.Crafter)
		p.d.Trade.DropHandover("refused")
	}
	p.watchPost(now)
	p.refreshWanted(now)
}

// wantedRead is what a reading of the wanted scrolls is made of, beside what never changes (the travel
// map): the version of the board's view, which covers every want, listing and roster entry, the held
// scrolls the bot may sell (by template, sorted), which cover the bag, the private warehouse and what
// SaleScroll and CraftAside read, the bot's object id, which saleOwners leaves out, and the room of
// each page of a recipe book (view.BookRoom), which says whose book is full (bookFull). The same make
// the same set.
type wantedRead struct {
	version         uint64
	self            int32
	dwarven, common int32
	sale            []int32
}

// refreshWanted reads, at most each wantedEvery, which of the recipe scrolls the bot holds, carried or
// stored in its private warehouse, a workshop that does not know them wants on the board and the bot may
// sell: a sale scroll (the market's SaleScroll) some workshop of some town of the board may buy
// (saleOwners) wants. It looks at the scrolls held only, so a bot holding none reads nothing off the
// board; the valuables ask about no other. None with the sale off. A reading made of what the last one
// was made of (wantedRead) is not worked out again (#1613); the board is read all the same, as that takes
// its sell listings into the market's cache.
func (p *Project) refreshWanted(now time.Time) {
	if !p.scrollSaleOn() {
		p.wanted = nil
		return
	}
	if p.wanted != nil && now.Sub(p.wantedAt) < wantedEvery {
		return
	}
	held := p.heldScrolls()
	// The recipe drive counts a scroll held before it sends a group to hunt it (#1552).
	p.d.Market.NoteHeld(held, now)
	if len(held) == 0 {
		p.wanted = nil
		return
	}
	p.wantedAt = now
	board := p.d.Market.Board(now)
	var sale []int32
	for s := range held {
		if p.d.Market.SaleScroll(s) && !p.d.Party.CraftAside(s) {
			sale = append(sale, s)
		}
	}
	slices.Sort(sale)
	// board is the market's copy, which a later read overwrites: its version is taken here.
	read := wantedRead{version: board.Version(), self: p.d.World.Self.ObjectID, sale: sale}
	read.dwarven, read.common = view.BookRoom(p.d.World)
	if last := p.wantedRead; p.wanted != nil && read.version == last.version && read.self == last.self &&
		read.dwarven == last.dwarven && read.common == last.common && slices.Equal(read.sale, last.sale) {
		return
	}
	p.wantedRead = read
	p.wanted = p.wantedOf(board, sale, now)
}

// wantedOf are the scrolls of sale that a workshop of board wants and that may buy them in some town of
// it (saleOwners). The wants are read once, whatever the number of scrolls and of wants, and only the
// workshops that want a scroll are asked about it (ownersAmong): the answer depends on no other's
// listing or roster entry.
func (p *Project) wantedOf(board *botclient.MarketView, sale []int32, now time.Time) map[int32]bool {
	out := make(map[int32]bool)
	if len(sale) == 0 {
		return out
	}
	// The mask passes over most wants without reading sale: the board has thousands, the bot's scrolls
	// are few.
	var mask uint64
	for _, s := range sale {
		mask |= 1 << (s & 63)
	}
	askers := make([][]int32, len(sale))
	wants := board.Wants()
	for j := range wants {
		item := wants[j].Item()
		if mask&(1<<(item&63)) == 0 {
			continue
		}
		if i := slices.Index(sale, item); i >= 0 {
			askers[i] = append(askers[i], wants[j].Owner())
		}
	}
	var towns []int
	for i, s := range sale {
		if len(askers[i]) == 0 {
			continue
		}
		if towns == nil {
			towns = p.towns(board)
		}
		for _, town := range towns {
			if owners, _ := p.ownersAmong(askers[i], s, town, now); len(owners) > 0 {
				out[s] = true
				break
			}
		}
	}
	return out
}

// heldScrolls are the templates of the recipe scrolls the bot carries or stores in its private warehouse
// (once its contents are known).
func (p *Project) heldScrolls() map[int32]bool {
	var out map[int32]bool
	add := func(t int32, n int64) {
		if n <= 0 || p.recipeScrolls()[t] == nil {
			return
		}
		if out == nil {
			out = make(map[int32]bool)
		}
		out[t] = true
	}
	for _, it := range p.d.World.Inventory.Items {
		add(it.TemplateID, int64(it.Count))
	}
	if st := p.d.Warehouse.Private(); st.Known {
		for _, it := range st.Contents {
			add(it.TemplateID, int64(it.Count))
		}
	}
	return out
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
// stored scroll that a workshop of some town of the board wants (offer), not carried and not offered
// this visit; the bot's own town's wants first, then the highest want's price, at most as many as the
// visit may still post (saleVisitPosts). A scroll wanted in another town only comes out to be carried
// there on a supply trip (SaleTown), as one looted is. None once the visit asked (fetched), with the
// sale off, the warehouse's contents unknown or the bot out of a board town.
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
		row    Row
		price  int32
		remote bool
	}
	var picks []pick
	var towns []int
	for _, it := range st.Contents {
		t := it.TemplateID
		if it.Count <= 0 || p.recipeScrolls()[t] == nil || p.carried(t) > 0 || slices.Contains(p.offered, t) ||
			slices.ContainsFunc(picks, func(c pick) bool { return c.row.TemplateID == t }) ||
			!p.d.Market.SaleScroll(t) || p.d.Party.CraftAside(t) {
			continue
		}
		c := pick{row: Row{TemplateID: t, Count: 1, Object: it.ObjectID}}
		if o := p.offer(t, town, now); o.wanted && len(o.owners) > 0 {
			c.price = o.price
		} else {
			if towns == nil {
				towns = p.towns(p.d.Market.Board(now))
			}
			c.remote = true
			for _, other := range towns {
				if o := p.offer(t, other, now); other != town && o.wanted && len(o.owners) > 0 {
					c.price = o.price
					break
				}
			}
			if c.price == 0 {
				continue
			}
		}
		picks = append(picks, c)
	}
	slices.SortFunc(picks, func(a, b pick) int {
		return cmp.Or(boolCmp(a.remote, b.remote), cmp.Compare(b.price, a.price), cmp.Compare(a.row.TemplateID, b.row.TemplateID))
	})
	var rows []Row
	for _, c := range picks[:min(len(picks), max(saleVisitPosts-len(p.offered), 0))] {
		rows = append(rows, c.row)
	}
	return rows
}
