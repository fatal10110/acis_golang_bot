package botclient

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// buyStoreRowsUnknown is the buy store's row limit before ExStorageMaxCount
// names it: the lower of the server's shipped limits, MaxPvtStoreSlotsOther
// (ops/docker/config/players.properties, server repo). A longer list closes
// the store (network/privatestore.go setBuyList).
const buyStoreRowsUnknown = 4

// buySession is the buy store session's part of the store state
// (docs/crafter-market.md section 5.2). It is owned by the brain goroutine.
type buySession struct {
	// candidates are the manage list's candidates of the opening: the
	// only templates a list may name, as the server closes the store over
	// a row the owner holds none of.
	candidates []botwire.BuyStoreItem
	// markup is the session's price in percent of a material's reference
	// price, drawn when the manage list comes.
	markup int
	// rows are the rows the list carried, for the market board and the
	// still-wanted counts; held the object ids the bot carried when the
	// list named gear rows, so what came since is bought (noteBought).
	rows []buyListed
	held map[int32]bool
}

// buyListed is a row the buy store's list carried and how many of its
// template the bot carried at listing: what came since is what the store
// bought. gear marks a row of D-grade gear to crystallize (buyGear).
type buyListed struct {
	row    botwire.BuyListRow
	atList int64
	gear   bool
}

// wanted is how many units row l still buys at carried units of its
// template carried.
func (l buyListed) wanted(carried int64) int32 {
	return l.row.Count - int32(min(int64(l.row.Count), max(carried-l.atList, 0)))
}

// buyWork is the buy kind's has-work predicate for the session selector
// (docs/crafter-market.md section 5, "Which kind"): a shortfall material
// (buyNeeds) the bot holds a unit of is listable (buyListable) and the
// adena past the reserve floor (buyBudget) covers one unit of it at
// BuyMarkupMax; or D-grade gear to crystallize while Crystal D is short
// (gearWork).
func (b *Brain) buyWork() bool {
	p := &b.persona.Workshop
	if p.BuyMarkupMax <= 0 || b.cfg.Travel == nil {
		return false
	}
	budget := b.buyBudget()
	for id, n := range b.buyNeeds() {
		if _, held := b.world.Inventory.ByTemplate(id); held && n > 0 && b.buyListable(id) && budget >= int64(b.buyPrice(id, p.BuyMarkupMax)) {
			return true
		}
	}
	return b.gearWork(budget)
}

// buyNeeds is the shortfall of the workshop's learned targets, one craft
// each in target order, planned over what the bot carries and its private
// warehouse holds (each next target against what the earlier ones leave):
// every base material none of it covers, by template, with the units
// lacking. Adena is never a material, and a shot lacking its crystal is no
// target (shotWithoutCrystal): the buy store never lists a crystal for it.
func (b *Brain) buyNeeds() map[int32]int64 {
	carried := b.craftStock()
	stock := make(map[int32]int64)
	for _, r := range b.wh.private.Contents {
		stock[r.TemplateID] += int64(r.Count)
	}
	in := b.workshopInput(carried, stock)
	left := in
	left.Inventory, left.Stock = maps.Clone(carried), maps.Clone(stock)
	need := make(map[int32]int64)
	for _, t := range craftplan.Targets(in, b.workshopGear()) {
		if !t.Learned {
			continue
		}
		n, ok := craftplan.Shortfall(left, craftplan.DefaultConfig(), t.Recipe, 1)
		if !ok || n.Exhausted || b.shotWithoutCrystal(t.Product, n.Lacks) {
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

// buyListable reports whether the buy store may list template t: tradable
// with a reference price (the travel map's prices hold only those,
// datapack.Datapack.Prices; the manage list's candidates also show
// sellable untradable items, which the server refuses,
// privatestore/lists.go FillBuy), and sold by no merchant with a fixed
// spawn (spawnedSold; Gemstone C: the shop errand buys those, as its chain
// tier does, chainLacks). A buylist of no spawned merchant (the Ivory
// Tower's Sales Cat lists every basic material) sells the bot nothing.
func (b *Brain) buyListable(t int32) bool {
	m := b.cfg.Travel
	return m.prices[t] > 0 && !m.spawnedSold[t]
}

// buyPrice is the buy store's unit price of template t at markup percent
// of its reference price (docs/crafter-market.md section 4): at least 1,
// at most the largest int32.
func (b *Brain) buyPrice(t int32, markup int) int32 {
	p := int64(b.cfg.Travel.prices[t]) * int64(markup) / 100
	return int32(min(max(p, 1), math.MaxInt32))
}

// buyBudget is the adena past the reserve floor (floor), what a buy list's
// total may come to: the server refuses a list whose total is over the
// owner's adena (PurchasePriceHigherThanMoney).
func (b *Brain) buyBudget() int64 {
	var adena int64
	if it, ok := b.world.Inventory.ByTemplate(adenaID); ok {
		adena = int64(it.Count)
	}
	return max(adena-b.floor(tierChain), 0)
}

// buyRowLimit is the buy store's row limit: ExStorageMaxCount's once the
// server sent it, else buyStoreRowsUnknown.
func (b *Brain) buyRowLimit() int {
	if n := b.world.Self.StorageLimits.BuyStore; n > 0 {
		return int(n)
	}
	return buyStoreRowsUnknown
}

// startBuy starts a buy store opening the session selector picked: in a
// town of the store registry with room on an ordinary place, ready as a
// store opening is (tradeReady), with buy work (buyWork) and no trade
// request of its own awaiting an answer. A bot not ready, or with no
// place, drops the pick; the town spell picks again.
func (b *Brain) startBuy(now time.Time) (Action, bool) {
	st := &b.store
	if now.Before(st.nextAt) || !b.tradeReady(now) || !b.buyWork() || b.ownTradeRequest(now) {
		st.kind = storeSell
		b.releaseStore()
		return Action{}, false
	}
	a, ok := b.openStore(now, storeBuy)
	if !ok {
		st.kind = storeSell
	}
	return a, ok
}

// buyManageList takes the buy store manage list the opening asked for: its
// candidates, the only templates the list may name, and the session's
// markup, drawn between BuyMarkupMin and BuyMarkupMax. One arriving after
// the list went out is the server refusing it (a row over int32 or not
// tradable, the total over the adena; network/privatestore.go setBuyList):
// the opening is taken down.
func (b *Brain) buyManageList(e PrivateStoreManageListBuy) {
	st := &b.store
	if e.OwnerID != b.world.Self.ObjectID || st.kind != storeBuy {
		return
	}
	switch st.step {
	case storeAskManage:
		p := &b.persona.Workshop
		lo, hi := max(p.BuyMarkupMin, 1), max(p.BuyMarkupMax, p.BuyMarkupMin, 1)
		st.buy.candidates, st.buy.markup = e.Candidates, lo+b.rng.IntN(hi-lo+1)
		st.step = storeManage
	case storeTitled, storeListed:
		st.step = storeQuit
	}
}

// buyListRows is the buy store's list (docs/crafter-market.md section 5.2):
// the manage list's candidates the shortfall needs (buyNeeds) and the store
// may list (buyListable), the most valuable first (reference price, then
// template), each at the session's markup (buyPrice) for the units lacking
// (one for a template that does not stack, as the server refuses more),
// cut so the list's total stays within the adena past the reserve floor
// (buyBudget): a row it cannot cover in full lists the units it covers.
// The rows left take, while Crystal D is short (crystalDShort), one unit of
// each +0 candidate of D-grade gear to crystallize (buyGear) at the same
// markup, the most valuable first, noting what the bot carries (held). At
// most buyRowLimit rows. It keeps them for the market board.
func (b *Brain) buyListRows() []botwire.BuyListRow {
	m, st := b.cfg.Travel, &b.store
	need := b.buyNeeds()
	var cands []botwire.BuyStoreItem
	for _, c := range st.buy.candidates {
		if c.Count > 0 && need[c.TemplateID] > 0 && b.buyListable(c.TemplateID) {
			cands = append(cands, c)
		}
	}
	slices.SortStableFunc(cands, func(x, y botwire.BuyStoreItem) int {
		return cmp.Or(cmp.Compare(m.prices[y.TemplateID], m.prices[x.TemplateID]), cmp.Compare(x.TemplateID, y.TemplateID))
	})
	left := min(b.buyBudget(), math.MaxInt32)
	limit := b.buyRowLimit()
	var rows []botwire.BuyListRow
	st.buy.rows = st.buy.rows[:0]
	for _, c := range cands {
		if len(rows) == limit {
			break
		}
		price := b.buyPrice(c.TemplateID, st.buy.markup)
		n := min(need[c.TemplateID], left/int64(price))
		if !m.stackable[c.TemplateID] {
			n = min(n, 1)
		}
		if n < 1 {
			continue
		}
		r := botwire.BuyListRow{TemplateID: c.TemplateID, Enchant: c.Enchant, Count: int32(n), Price: price}
		rows = append(rows, r)
		st.buy.rows = append(st.buy.rows, buyListed{row: r, atList: b.carriedLoose(c.TemplateID)})
		left -= n * int64(price)
	}
	st.buy.held = nil
	if len(rows) == limit || !b.crystalDShort() {
		return rows
	}
	var gear []botwire.BuyStoreItem
	for _, c := range st.buy.candidates {
		if c.Count > 0 && c.Enchant == 0 && need[c.TemplateID] == 0 && b.buyGear(c.TemplateID, b.buyPrice(c.TemplateID, st.buy.markup)) {
			gear = append(gear, c)
		}
	}
	slices.SortStableFunc(gear, func(x, y botwire.BuyStoreItem) int {
		return cmp.Or(cmp.Compare(m.prices[y.TemplateID], m.prices[x.TemplateID]), cmp.Compare(x.TemplateID, y.TemplateID))
	})
	for _, c := range gear {
		if len(rows) == limit {
			break
		}
		price := b.buyPrice(c.TemplateID, st.buy.markup)
		if left < int64(price) {
			continue
		}
		r := botwire.BuyListRow{TemplateID: c.TemplateID, Count: 1, Price: price}
		rows = append(rows, r)
		st.buy.rows = append(st.buy.rows, buyListed{row: r, atList: b.carriedLoose(c.TemplateID), gear: true})
		left -= int64(price)
		if st.buy.held == nil {
			st.buy.held = make(map[int32]bool, len(b.world.Inventory.Items))
			for id := range b.world.Inventory.Items {
				st.buy.held[id] = true
			}
		}
	}
	return rows
}

// buyMarketRows are the open buy store's rows for the market board, each
// with the units it still buys.
func (b *Brain) buyMarketRows() []marketBuyRow {
	var out []marketBuyRow
	for _, l := range b.store.buy.rows {
		out = append(out, marketBuyRow{item: l.row.TemplateID, count: l.row.Count, price: l.row.Price, wanted: l.wanted(b.carriedLoose(l.row.TemplateID))})
	}
	return out
}

// buyInventory checks the open buy store's shortfall on each
// InventoryUpdate, after noting the gear it bought (noteBought): once no
// listed template is lacking any more (buyNeeds), nor a gear row still
// wanted while Crystal D is short (crystalDShort), the session ends
// (endSession), its quit standing the bot up.
func (b *Brain) buyInventory() {
	st := &b.store
	if st.kind != storeBuy || st.step != storeOpen || b.world.Self.StoreType == 0 {
		return
	}
	b.noteBought()
	need, short := b.buyNeeds(), b.crystalDShort()
	if !slices.ContainsFunc(st.buy.rows, func(l buyListed) bool {
		if l.gear {
			return short && l.wanted(b.carriedLoose(l.row.TemplateID)) > 0
		}
		return need[l.row.TemplateID] > 0
	}) {
		b.endSession()
	}
}
