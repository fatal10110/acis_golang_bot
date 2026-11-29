package botclient

import (
	"cmp"
	"math"
	"slices"
	"time"
)

// crystalC is the Crystal: C-Grade template (datapack
// items/1400-1499.xml): the workshop sells what its learned targets' chains
// do not take, as customers' chains have no other source of it
// (docs/crafter-market.md section 4).
const crystalC int32 = 1459

// The sell store's row limits before ExStorageMaxCount names them: the
// server's shipped MaxPvtStoreSlotsDwarf and MaxPvtStoreSlotsOther
// (ops/docker/config/players.properties, server repo). A longer list closes
// the store (network/privatestore.go setSellStoreList).
const (
	sellStoreRowsDwarf = 5
	sellStoreRowsOther = 4
)

// productWork is the sell kind's has-work predicate for the session
// selector (docs/crafter-market.md section 5, "Which kind"): the workshop
// carries a product (productItem; Crystal C only past what its targets
// take, spareCrystals) whose price at ProductMarkupMax the workshop budget
// left (WorkshopPolicy.Budget) covers a unit of. Between sessions no
// product is listed.
func (b *Brain) productWork() bool {
	p := &b.persona.Workshop
	if p.ProductMarkupMax <= 0 || !b.workshops() || b.cfg.Travel.recipes == nil {
		return false
	}
	left, markup := p.Budget-b.store.productsSold, max(p.ProductMarkupMax, p.ProductMarkupMin)
	for _, it := range b.world.Inventory.Items {
		if !b.productItem(it) || it.TemplateID == crystalC && b.spareCrystals() < 1 {
			continue
		}
		if price := b.productPrice(it.TemplateID, markup); price > 0 && left >= int64(price) {
			return true
		}
	}
	return false
}

// startProducts starts a sell store opening of the workshop's products the
// session selector picked: in a town of the store registry with room on its
// workshop place, ready as a store opening is (tradeReady), with products
// to sell (productWork) and no trade request of its own awaiting an answer.
// A bot not ready, or with no place, drops the pick; the town spell picks
// again. Its packets are the sell kind's (storeKinds), each one frame
// through the frame pacer, one per step (docs/crafter-market.md section 8).
func (b *Brain) startProducts(now time.Time) (Action, bool) {
	st := &b.store
	if now.Before(st.nextAt) || !b.tradeReady(now) || !b.productWork() || b.ownTradeRequest(now) {
		st.products = false
		b.releaseStore()
		return Action{}, false
	}
	a, ok := b.openStore(now, storeSell)
	if !ok {
		st.products = false
	}
	return a, ok
}

// productItem reports whether the workshop sells carried item it in its
// sell store of products (docs/crafter-market.md section 5.1): a template
// with a reference price (tradable: the travel map's prices hold only
// those), not worn nor worn next, no quest item nor augmented, that is a
// learned target's product no target's chain takes, a recipe scroll it
// cannot register (spareScroll, D57 Q5), or Crystal C (cut to
// spareCrystals). The keep hook holds all of them (workshopHold), so the
// merchant's loot test (storeLoot) never lists them.
func (b *Brain) productItem(it Item) bool {
	m := b.cfg.Travel
	if !b.workshops() || m.recipes == nil || m.prices[it.TemplateID] <= 0 {
		return false
	}
	if it.Equipped || it.SubCategory == subCategoryQuest || it.Augmentation != 0 || b.wearsNext(it) {
		return false
	}
	switch t := it.TemplateID; {
	case t == crystalC:
		return true
	case b.recipeScroll(t):
		return b.spareScroll(t)
	default:
		k := b.workshopKeep()
		return k.products[t] && !k.materials[t]
	}
}

// spareScroll reports whether recipe scroll t is one the workshop cannot
// register: refused for good this session (workshopLearn), or every recipe
// it teaches in the book already. A scroll of a recipe above the craft's
// level is kept for when the craft reaches it.
func (b *Brain) spareScroll(t int32) bool {
	if b.ws.refused[t] {
		return true
	}
	book := &b.world.Recipes
	return !slices.ContainsFunc(b.workshopScrolls()[t], func(id int32) bool { return !book.Has(id) })
}

// spareCrystals are the carried units of Crystal C past what the learned
// targets' chains take, one craft each (workshopKeep), less what the
// private warehouse holds of it.
func (b *Brain) spareCrystals() int64 {
	need := b.workshopKeep().crystals
	for _, r := range b.wh.private.Contents {
		if r.TemplateID == crystalC {
			need -= int64(r.Count)
		}
	}
	return max(b.carriedLoose(crystalC)-max(need, 0), 0)
}

// productPrice is the sell store's unit price of product template t at
// markup percent of its reference price (docs/crafter-market.md section
// 4), under the base price of a merchant selling it (TravelMap.cheapest);
// 0 lists it not.
func (b *Brain) productPrice(t int32, markup int) int32 {
	m := b.cfg.Travel
	p := int64(m.prices[t]) * int64(markup) / 100
	if c, ok := m.cheapest[t]; ok && p >= int64(c) {
		p = int64(c) - 1
	}
	if p < 1 {
		return 0
	}
	return int32(min(p, math.MaxInt32))
}

// sellRowLimit is the sell store's row limit: ExStorageMaxCount's once the
// server sent it, else the shipped limit of the bot's race.
func (b *Brain) sellRowLimit() int {
	s := &b.world.Self
	if n := s.StorageLimits.SellStore; n > 0 {
		return int(n)
	}
	if s.Race == RaceDwarf {
		return sellStoreRowsDwarf
	}
	return sellStoreRowsOther
}

// productRows is the sell store's list of the workshop's products
// (docs/crafter-market.md section 5.1): the manage list's candidates that
// are products (productItem), the most valuable first (reference price,
// then template), each at the session's markup (productPrice, drawn
// between ProductMarkupMin and ProductMarkupMax at the session's first
// list), Crystal C cut to spareCrystals. A row lists the units the
// workshop budget left covers (WorkshopPolicy.Budget), the list cut so the
// adena carried plus every row's total stays within the largest int32
// (privatestore/lists.go FillSell, which refuses the list past it); at
// most sellRowLimit rows. It keeps them for the market board.
func (b *Brain) productRows() []storeRow {
	st, m, p := &b.store, b.cfg.Travel, &b.persona.Workshop
	if st.productMarkup == 0 {
		lo, hi := max(p.ProductMarkupMin, 1), max(p.ProductMarkupMax, p.ProductMarkupMin, 1)
		st.productMarkup = lo + b.rng.IntN(hi-lo+1)
	}
	var cands []StoreItem
	for _, c := range st.candidates {
		if it, ok := b.world.Inventory.Items[c.ObjectID]; ok && c.Count > 0 && b.productItem(it) {
			cands = append(cands, c)
		}
	}
	slices.SortStableFunc(cands, func(x, y StoreItem) int {
		return cmp.Or(cmp.Compare(m.prices[y.TemplateID], m.prices[x.TemplateID]), cmp.Compare(x.TemplateID, y.TemplateID))
	})
	var adena int64
	if it, ok := b.world.Inventory.ByTemplate(adenaID); ok {
		adena = int64(it.Count)
	}
	left, room, spare := p.Budget-st.productsSold, math.MaxInt32-adena, b.spareCrystals()
	limit := b.sellRowLimit()
	var rows []storeRow
	for _, c := range cands {
		if len(rows) == limit {
			break
		}
		price := int64(b.productPrice(c.TemplateID, st.productMarkup))
		if price <= 0 {
			continue
		}
		n := min(int64(c.Count), left/price, room/price)
		if c.TemplateID == crystalC {
			n = min(n, spare)
		}
		if n < 1 {
			continue
		}
		rows = append(rows, storeRow{Object: c.ObjectID, Count: int32(n), Price: int32(price)})
		left -= n * price
		room -= n * price
		if c.TemplateID == crystalC {
			spare -= n
		}
	}
	b.setListed(rows)
	return rows
}
