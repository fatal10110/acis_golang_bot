package project

import (
	"maps"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// forClan reports whether the project goes to the clan warehouse (section 7.4, "Warehouse"): the bot
// is a clan member with a clan crafter on the board and its stock, with what its clan deposits moved
// so far (clanMoved), covers the chain.
func (p *Project) forClan() bool {
	if p.Scroll() == 0 || !p.d.Clan.MemberActive() {
		return false
	}
	return p.covers(p.held(), rowCounts(p.stored()))
}

// ClanRows are the rows the member's clan warehouse visit deposits for the project (clan's
// Hooks.ProjectRows): its carried stock, once the bot is a clan member with a clan crafter on the board
// and the carried stock with what earlier deposits moved (clanMoved) covers the chain, or a withdrawal
// by steps is under way (more, clanMoved), whatever surplus is left in the private warehouse; none
// otherwise. Off: none.
func (p *Project) ClanRows() []Row {
	if p.Scroll() == 0 || !p.d.Clan.MemberActive() {
		return nil
	}
	rows := p.carriedStock()
	stepping := p.more || len(p.clanMoved) > 0
	if len(rows) == 0 || !stepping && !p.covers(rowCounts(rows), p.clanMoved) {
		return nil
	}
	return rows
}

// Queue queues and starts the project's private request after a supply trip's arrival (due), under
// rule "warehouse", once the shop visit and the preparation gate are over, no request runs or is
// queued ahead of the project's and an open is due. While collecting, it deposits the carried stock
// (carriedStock), with a look first while the private warehouse is unknown, as many rows as the adena
// past the valuables' fees pays warehouseFee for, at most warehouseMaxRows. Once the stock covers the
// chain it withdraws it by steps (withdraw) when the project goes to the clan (forClan; the member's
// clan visit then deposits it, ClanRows), or when a known workshop lists every step (Orderable) or a
// board workshop of the town could register the scroll (the hand-over); else the project waits
// complete in the warehouse and the carried stock goes back there (section 7.4, "Completion"). Back at
// a spot (arrived at it, not only claimed), with no project or no keeper, nothing runs. It is the
// warehouse's Hooks.QueueProject.
//
// Before it a wanted scroll stored in the private warehouse is withdrawn for its sale (saleRows, #1551),
// once a visit, in a request of its own.
//
// Pacing: the errand's own (rule "warehouse"): opens MinOpenGap apart, one request per open, links
// through the bypass gate; a visit's requests are one, one more for the sale's withdrawal, and one more
// per step a withdrawal by steps left (more). Off: nothing.
func (p *Project) Queue(now time.Time) {
	if !p.on() {
		return
	}
	w := p.d.Warehouse
	if !p.due || w.Running() || w.Ahead(warehouse.SourceProject) || p.d.Shop.Active() || p.d.SupplyTrip.Preparing() ||
		!w.OpenDue(now) || now.Before(w.RetryAt()) {
		return
	}
	req := warehouse.Request{Anchor: p.d.World.Self.Position(now), Reach: p.d.Persona.Warehouse.Reach}
	if rows := p.saleRows(now); len(rows) > 0 && !p.atSpot() && len(p.travel().Keepers()) > 0 {
		// A wanted scroll stored in the private warehouse comes out for its sale first, a request of
		// its own (a request is a withdrawal or a deposit); the open project's request keeps the
		// visit's due for the next open.
		// Spent whether it starts or not: a start that fails (no keeper reachable) is the project's own
		// request's too, which must not wait behind a sale's retry.
		p.fetched, p.saleReq = true, true
		req.Withdraw = rows
		p.fetching = w.StartPrivate(warehouse.SourceProject, req, now)
		p.due = p.Scroll() != 0
		return
	}
	p.due, p.saleReq = false, false
	if p.Scroll() == 0 || p.atSpot() || len(p.travel().Keepers()) == 0 {
		return
	}
	switch {
	case p.forClan():
		req.Withdraw = p.withdraw()
		p.clanStep = len(req.Withdraw) > 0
	case p.workable(now):
		// A chain the bot carries whole withdraws nothing: the warehouse starts no empty request.
		req.Withdraw = p.withdraw()
	default:
		p.more = false
		req.Look = !w.Private().Known
		rows := p.carriedStock()
		n := max((int64(p.carried(adenaID))-p.d.Valuables.Fees())/warehouseFee, 0)
		req.Deposit = rows[:min(int64(len(rows)), n, warehouseMaxRows)]
	}
	w.StartPrivate(warehouse.SourceProject, req, now)
}

// Unlinked is the way back after a keeper whose pages link no private warehouse (a freightman) ended
// the project's request: the visit goes to the next unmarked keeper at once (the derived
// ProjectUnlinked, the present warehouse step). When the request that ended was the sale's withdrawal
// (saleReq) it is asked again there: the visit's ask for it is not spent. Off: nothing.
func (p *Project) Unlinked(now time.Time) {
	if p == nil {
		return
	}
	if p.saleReq {
		p.fetched, p.fetching = false, false
	}
	p.due = true
	p.Queue(now)
}

// workable reports whether a complete project, outside the clan path, goes to a workshop now: one
// known listing every step of its chain (Orderable), else a board workshop of the bot's town that could
// register its scroll and lists every other step (the trade's HandoverTarget).
func (p *Project) workable(now time.Time) bool {
	if p.d.Clan.MemberActive() || !p.Complete() {
		return false
	}
	inv, stock := p.d.Market.ChainStock()
	if p.Orderable(inv, stock, now) {
		return true
	}
	town, ok := p.d.Trade.BoardTown(now)
	return ok && len(p.d.Trade.HandoverTarget(town, inv, stock, now)) > 0
}

// Orderable reports whether a known workshop lists every step of the open project's chain planned from
// inventory inv and private warehouse stock, and they cover it (section 7.4, "Completion", step 1): the
// customer orders it there (trade's Hooks.ProjectOrderable). Off: false.
func (p *Project) Orderable(inv, stock map[int32]int64, now time.Time) bool {
	if !p.On() {
		return false
	}
	return p.WorkshopOrder(p.d.Market.KnownWorkshops(now), inv, stock)
}

// WorkshopOrder reports whether one of ws lists every step of the open project's chain over inv and
// stock, which cover it (market's Hooks.ProjectWorkshopOrder). Off: false.
func (p *Project) WorkshopOrder(ws []market.Workshop, inv, stock map[int32]int64) bool {
	if !p.On() {
		return false
	}
	id := p.d.Book.Open().Recipe
	for _, w := range ws {
		if need, ok := p.d.Market.WorkshopNeed(w, id, inv, stock, 0); ok && covered(need.Lacks) {
			return true
		}
	}
	return false
}

// withdraw is what the chain takes from the private warehouse (need's Takes less what the inventory
// covers), plus the scroll when it is not carried, a stack's count split where the chain needs less,
// so a surplus stays stored, in object order, at most warehouseMaxRows rows. When the whole chain would
// put the bot in the half-speed band it goes by steps (section 7.4, "Completion"): the longest run of
// the chain's steps, bottom-up, whose materials keep the bot out of the band, which sets more; a first
// step too heavy alone goes as far as its rows keep the bot out of it.
func (p *Project) withdraw() []Row {
	p.more = false
	stored := p.stored()
	inv := p.held()
	need, ok := p.need(inv, rowCounts(stored))
	if !ok {
		return nil
	}
	want := make(map[int32]int64)
	if scroll := p.Scroll(); inv[scroll] <= 0 {
		want[scroll] = 1
	}
	rows, _ := view.WithdrawRows(p.d.World, p.travel(), stored, want, false)
	for i, sh := range p.d.Market.StepShares(need, inv) {
		next := maps.Clone(want)
		for id, n := range sh.Take {
			next[id] += n
		}
		got, fits := view.WithdrawRows(p.d.World, p.travel(), stored, next, false)
		if !fits {
			p.more = true
			if i == 0 {
				rows, _ = view.WithdrawRows(p.d.World, p.travel(), stored, next, true)
			}
			break
		}
		want, rows = next, got
	}
	return rows
}

// ClanTo settles the member's clan deposit that carried the project's stock (clan's Hooks.ProjectTo):
// what it moved adds to what earlier deposits moved (clanMoved), and once that covers the chain (the
// scroll in it) it posts the M9 order for the product, its materials in, and ends the project, handed
// to the clan crafter (docs/crafting.md sections 3 and 7). Short of the chain with steps left in the
// private warehouse (more), the next withdrawal is due (Queue) in the same visit; short with none left
// posts nothing: lost ends the project once the scroll is neither carried, stored nor moved. A deposit
// that carried no project's stock (the member's visit asked for none) or one of another recipe changes
// nothing. Off: nothing.
func (p *Project) ClanTo(moved map[int32]int64) {
	if !p.on() {
		return
	}
	st := p.d.Clan.DepositProject()
	if st == 0 || p.d.Book.Open().Recipe != st {
		return
	}
	r := p.travel().Recipes()[st]
	keep := p.keepSet()
	for id, n := range moved {
		if n > 0 && keep[id] {
			if p.clanMoved == nil {
				p.clanMoved = make(map[int32]int64)
			}
			p.clanMoved[id] += n
		}
	}
	if p.clanMoved[r.ScrollID] <= 0 && !p.more {
		return
	}
	if !p.covers(map[int32]int64{}, p.clanMoved) {
		if p.more {
			p.due = true
			return
		}
		p.log().Info("recipe project deposit short of its chain: no order", "recipe", st, "product", r.Product.ItemID)
		return
	}
	board, clan := p.d.Cfg.CraftBoard, p.d.World.Clan.ID
	if id, ok := board.Post(clan, p.d.World.Self.Name, r.Product.ItemID, int64(max(r.Product.Count, 1))); ok {
		board.MaterialsIn(clan, id)
	}
	p.end("handed to the clan crafter", false)
}
