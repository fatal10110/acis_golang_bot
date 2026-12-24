package store

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// buyStoreRowsUnknown is the buy store's row limit before ExStorageMaxCount names it: the lower of
// the server's shipped limits, MaxPvtStoreSlotsOther (ops/docker/config/players.properties, server
// repo). A longer list closes the store (network/privatestore.go setBuyList).
const buyStoreRowsUnknown = 4

// buySession is the buy store session's part of the state (docs/crafter-market.md section 5.2).
type buySession struct {
	// candidates are the manage list's candidates of the opening: the only templates a list may
	// name, as the server closes the store over a row the owner holds none of.
	candidates []botwire.BuyStoreItem
	// markup is the session's price in percent of a material's reference price, drawn when the
	// manage list comes.
	markup int
	// rows are the rows the list carried, for the market board and the still-wanted counts; held
	// the object ids the bot carried when the list named gear rows, so what came since is bought
	// (noteBought).
	rows []buyListed
	held map[int32]bool
}

// buyListed is a row the buy store's list carried and how many of its template the bot carried at
// listing: what came since is what the store bought. gear marks a row of D-grade gear to
// crystallize.
type buyListed struct {
	row    botwire.BuyListRow
	atList int64
	gear   bool
}

// wanted is how many units row l still buys at carried units of its template carried.
func (l buyListed) wanted(carried int64) int32 {
	return l.row.Count - int32(min(int64(l.row.Count), max(carried-l.atList, 0)))
}

func (ss *Sessions) carriedLoose(t int32) int64 { return view.CarriedLoose(ss.s.d.World, t) }

func (ss *Sessions) buyPackets() Packets {
	return Packets{
		Manage: botwire.EncodeRequestPrivateStoreManageBuy,
		Quit:   botwire.EncodeRequestPrivateStoreQuitBuy,
		Title: func() []byte {
			if t := ss.s.d.Persona.Workshop.Title; t != "" && TitleFits(t) {
				return botwire.EncodeSetPrivateStoreMsgBuy(t)
			}
			return nil
		},
		List: func() []byte {
			if rows := ss.buyListRows(); len(rows) > 0 {
				return botwire.EncodeSetPrivateStoreListBuy(rows)
			}
			return nil
		},
		Open: []uint8{typeBuy},
	}
}

// BuyWork is the buy kind's has-work predicate for the session selector (docs/crafter-market.md
// section 5, "Which kind"): a shortfall material (BuyNeeds) the bot holds a unit of is listable
// (BuyListable) and the adena past the reserve floor (buyBudget) covers one unit of it at
// BuyMarkupMax; or D-grade gear to crystallize while Crystal D is short (GearWork). Off: false.
func (ss *Sessions) BuyWork() bool {
	if !ss.on() {
		return false
	}
	p, m := &ss.s.d.Persona.Workshop, ss.s.d.Cfg.Travel
	if p.BuyMarkupMax <= 0 || m == nil {
		return false
	}
	budget := ss.buyBudget()
	for id, n := range ss.BuyNeeds() {
		if _, held := ss.s.d.World.Inventory.ByTemplate(id); held && n > 0 && ss.BuyListable(id) && budget >= int64(ss.buyPrice(id, p.BuyMarkupMax)) {
			return true
		}
	}
	f := ss.r.GearWork
	return f != nil && f(budget)
}

// BuyNeeds is the shortfall of the workshop's learned targets, one craft each in target order,
// planned over what the bot carries and its private warehouse holds (each next target against what
// the earlier ones leave): every base material none of it covers, by template, with the units
// lacking. Adena is never a material, and a shot lacking its crystal is no target
// (view.ShotWithoutCrystal): the buy store never lists a crystal for it. Off: none.
func (ss *Sessions) BuyNeeds() map[int32]int64 {
	if !ss.on() || ss.r.Gear == nil {
		return nil
	}
	w, p, m := ss.s.d.World, ss.s.d.Persona, ss.s.d.Cfg.Travel
	if m == nil {
		return nil
	}
	carried := view.CraftStock(w, p, m)
	stock := make(map[int32]int64)
	if f := ss.r.Private; f != nil {
		for _, r := range f().Contents {
			stock[r.TemplateID] += int64(r.Count)
		}
	}
	in := view.WorkshopInput(w, p, m, carried, stock)
	left := in
	left.Inventory, left.Stock = maps.Clone(carried), maps.Clone(stock)
	need := make(map[int32]int64)
	for _, t := range craftplan.Targets(in, ss.r.Gear()) {
		if !t.Learned {
			continue
		}
		n, ok := craftplan.Shortfall(left, craftplan.DefaultConfig(), t.Recipe, 1)
		if !ok || n.Exhausted || view.ShotWithoutCrystal(m, t.Product, n.Lacks) {
			continue
		}
		for _, g := range n.Takes {
			id, k := g.ItemID, int64(g.Count)
			from := min(k, left.Inventory[id])
			left.Inventory[id] -= from
			left.Stock[id] = max(0, left.Stock[id]-(k-from))
		}
		for _, g := range n.Lacks {
			if g.ItemID != adenaID {
				need[g.ItemID] += int64(g.Count)
			}
		}
	}
	return need
}

// BuyListable reports whether the buy store may list template t: tradable with a reference price
// (the travel map's prices hold only those; the manage list's candidates also show sellable
// untradable items, which the server refuses, privatestore/lists.go FillBuy), and sold by no
// merchant with a fixed spawn (Gemstone C: the shop errand buys those, as its chain tier does). A
// buylist of no spawned merchant (the Ivory Tower's Sales Cat lists every basic material) sells
// the bot nothing. Off: false.
func (ss *Sessions) BuyListable(t int32) bool {
	if !ss.on() {
		return false
	}
	m := ss.s.d.Cfg.Travel
	return m != nil && m.Prices()[t] > 0 && !m.SpawnedSold()[t]
}

// buyPrice is the buy store's unit price of template t at markup percent of its reference price
// (docs/crafter-market.md section 4): at least 1, at most the largest int32.
func (ss *Sessions) buyPrice(t int32, markup int) int32 {
	p := int64(ss.s.d.Cfg.Travel.Prices()[t]) * int64(markup) / 100
	return int32(min(max(p, 1), math.MaxInt32))
}

// buyBudget is the adena past the reserve floor of the chain tier, what a buy list's total may
// come to: the server refuses a list whose total is over the owner's adena
// (PurchasePriceHigherThanMoney).
func (ss *Sessions) buyBudget() int64 {
	var floor int64
	if f := ss.r.Floor; f != nil {
		floor = f()
	}
	return max(ss.adena()-floor, 0)
}

// buyRowLimit is the buy store's row limit: ExStorageMaxCount's once the server sent it, else
// buyStoreRowsUnknown.
func (ss *Sessions) buyRowLimit() int {
	if n := ss.s.d.World.Self.StorageLimits.BuyStore; n > 0 {
		return int(n)
	}
	return buyStoreRowsUnknown
}

// startBuy starts a buy store opening the session selector picked: in a town of the store registry
// with room on an ordinary place, ready as a store opening is (tradeReady), with buy work and no
// trade request of its own awaiting an answer.
func (ss *Sessions) startBuy(now time.Time) (Action, bool) { return ss.open(now, Buy, ss.BuyWork) }

// BuyManageList takes the buy store manage list the opening asked for: its candidates, the only
// templates the list may name, and the session's markup, drawn between BuyMarkupMin and
// BuyMarkupMax. One arriving after the list went out is the server refusing it (a row over int32
// or not tradable, the total over the adena; network/privatestore.go setBuyList): the opening is
// taken down. It is the handler "buyManageList". Off: nothing.
func (ss *Sessions) BuyManageList(e botclient.PrivateStoreManageListBuy) {
	if !ss.on() || e.OwnerID != ss.s.d.World.Self.ObjectID || ss.s.kind != Buy {
		return
	}
	switch ss.s.step {
	case askManage:
		p := &ss.s.d.Persona.Workshop
		lo, hi := max(p.BuyMarkupMin, 1), max(p.BuyMarkupMax, p.BuyMarkupMin, 1)
		ss.buy.candidates, ss.buy.markup = e.Candidates, lo
		if ss.s.d.Rand != nil {
			ss.buy.markup += ss.s.d.Rand.IntN(hi - lo + 1)
		}
		ss.s.setStep(manage)
	case titled, listed:
		ss.s.setStep(quit)
	}
}

// buyListRows is the buy store's list (docs/crafter-market.md section 5.2): the manage list's
// candidates the shortfall needs (BuyNeeds) and the store may list (BuyListable), the most valuable
// first (reference price, then template), each at the session's markup (buyPrice) for the units
// lacking (one for a template that does not stack, as the server refuses more), cut so the list's
// total stays within the adena past the reserve floor (buyBudget): a row it cannot cover in full
// lists the units it covers. The rows left take, while Crystal D is short, one unit of each +0
// candidate of D-grade gear to crystallize (BuyGear) at the same markup, the most valuable first,
// noting what the bot carries (held). At most buyRowLimit rows. It keeps them for the market board.
func (ss *Sessions) buyListRows() []botwire.BuyListRow {
	m, b := ss.s.d.Cfg.Travel, &ss.buy
	need := ss.BuyNeeds()
	var cands []botwire.BuyStoreItem
	for _, c := range b.candidates {
		if c.Count > 0 && need[c.TemplateID] > 0 && ss.BuyListable(c.TemplateID) {
			cands = append(cands, c)
		}
	}
	byValue := func(x, y botwire.BuyStoreItem) int {
		return cmp.Or(cmp.Compare(m.Prices()[y.TemplateID], m.Prices()[x.TemplateID]), cmp.Compare(x.TemplateID, y.TemplateID))
	}
	slices.SortStableFunc(cands, byValue)
	left := min(ss.buyBudget(), math.MaxInt32)
	limit := ss.buyRowLimit()
	var rows []botwire.BuyListRow
	b.rows = b.rows[:0]
	for _, c := range cands {
		if len(rows) == limit {
			break
		}
		price := ss.buyPrice(c.TemplateID, b.markup)
		n := min(need[c.TemplateID], left/int64(price))
		if !m.Stackable()[c.TemplateID] {
			n = min(n, 1)
		}
		if n < 1 {
			continue
		}
		r := botwire.BuyListRow{TemplateID: c.TemplateID, Enchant: c.Enchant, Count: int32(n), Price: price}
		rows = append(rows, r)
		b.rows = append(b.rows, buyListed{row: r, atList: ss.carriedLoose(c.TemplateID)})
		left -= n * int64(price)
	}
	b.held = nil
	if short := ss.r.CrystalDShort; len(rows) == limit || short == nil || !short() {
		return rows
	}
	var gear []botwire.BuyStoreItem
	for _, c := range b.candidates {
		if c.Count > 0 && c.Enchant == 0 && need[c.TemplateID] == 0 && ss.buyGear(c.TemplateID, ss.buyPrice(c.TemplateID, b.markup)) {
			gear = append(gear, c)
		}
	}
	slices.SortStableFunc(gear, byValue)
	for _, c := range gear {
		if len(rows) == limit {
			break
		}
		price := ss.buyPrice(c.TemplateID, b.markup)
		if left < int64(price) {
			continue
		}
		r := botwire.BuyListRow{TemplateID: c.TemplateID, Count: 1, Price: price}
		rows = append(rows, r)
		b.rows = append(b.rows, buyListed{row: r, atList: ss.carriedLoose(c.TemplateID), gear: true})
		left -= int64(price)
		if b.held == nil {
			b.held = make(map[int32]bool, len(ss.s.d.World.Inventory.Items))
			for id := range ss.s.d.World.Inventory.Items {
				b.held[id] = true
			}
		}
	}
	return rows
}

func (ss *Sessions) buyGear(t, price int32) bool {
	f := ss.r.BuyGear
	return f != nil && f(t, price)
}

// buyMarketRows are the open buy store's rows for the market board, each with the units it still
// buys.
func (ss *Sessions) buyMarketRows() []botclient.MarketBuyRow {
	var out []botclient.MarketBuyRow
	for _, l := range ss.buy.rows {
		var r botclient.MarketBuyRow
		r.SetItem(l.row.TemplateID)
		r.SetCount(l.row.Count)
		r.SetPrice(l.row.Price)
		r.SetWanted(l.wanted(ss.carriedLoose(l.row.TemplateID)))
		out = append(out, r)
	}
	return out
}

// countBought adds the units an open or listed buy store took in to the life's buys: each listed
// row's template carried over the units carried when the list went out, at most the row's count,
// at the row's price. It counts the session once: its rows are spent.
func (ss *Sessions) countBought() {
	if ss.s.Counting() {
		for _, l := range ss.buy.rows {
			n := int64(l.row.Count - l.wanted(ss.carriedLoose(l.row.TemplateID)))
			ss.s.bought += n
			ss.s.spent += n * int64(l.row.Price)
		}
	}
	ss.buy.rows = nil
}

// noteBought marks bought the carried objects of the open buy store's gear rows the bot did not
// carry when it listed them: what fighters sold it, which the craft step crystallizes even when its
// template is a product.
func (ss *Sessions) noteBought() {
	b, mark := &ss.buy, ss.r.MarkBought
	if b.held == nil || mark == nil {
		return
	}
	for id, it := range ss.s.d.World.Inventory.Items {
		if b.held[id] || !slices.ContainsFunc(b.rows, func(l buyListed) bool { return l.gear && l.row.TemplateID == it.TemplateID }) {
			continue
		}
		mark(id)
	}
}

// BuyInventory checks the open buy store's shortfall on each InventoryUpdate, after noting the gear
// it bought: once no listed template is lacking any more, nor a gear row still wanted while Crystal
// D is short, the session ends (EndSession), its quit standing the bot up. It is the handler
// "buyInventory". Off: nothing.
func (ss *Sessions) BuyInventory() {
	if !ss.on() || ss.s.kind != Buy || ss.s.step != open || ss.s.d.World.Self.StoreType == 0 {
		return
	}
	ss.noteBought()
	need, short := ss.BuyNeeds(), ss.r.CrystalDShort != nil && ss.r.CrystalDShort()
	if !slices.ContainsFunc(ss.buy.rows, func(l buyListed) bool {
		if l.gear {
			return short && l.wanted(ss.carriedLoose(l.row.TemplateID)) > 0
		}
		return need[l.row.TemplateID] > 0
	}) {
		ss.s.EndSession()
	}
}
