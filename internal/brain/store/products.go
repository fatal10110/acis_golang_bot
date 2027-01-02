package store

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The sell store's row limits before ExStorageMaxCount names them: the server's shipped
// MaxPvtStoreSlotsDwarf and MaxPvtStoreSlotsOther (ops/docker/config/players.properties, server
// repo). A longer list closes the store (network/privatestore.go setSellStoreList).
const (
	sellStoreRowsDwarf = 5
	sellStoreRowsOther = 4
)

// The sold crystals' templates, in the order of the exchange's Crystals.
var soldCrystals = [2]int32{botclient.CrystalD, botclient.CrystalC}

// soldCrystal reports whether template t is a crystal the workshop sells.
func soldCrystal(t int32) bool { return t == botclient.CrystalD || t == botclient.CrystalC }

func (ss *Sessions) productPackets() Packets {
	return Packets{
		Title: func() []byte {
			if t := ss.s.d.Persona.Workshop.Title; t != "" && TitleFits(t) {
				return botwire.EncodeSetPrivateStoreMsgSell(t)
			}
			return nil
		},
		List: func() []byte {
			if rows := ss.productRows(); len(rows) > 0 {
				return botwire.EncodeSetPrivateStoreListSell(false, rows)
			}
			return nil
		},
	}
}

// ProductWork is the sell kind's has-work predicate for the session selector (docs/crafter-market.md
// section 5, "Which kind"): the workshop carries a product (productItem; a sold crystal or a shot
// only with spare units, spareUnits) whose price at ProductMarkupMax the workshop budget left
// (WorkshopPolicy.Budget) covers a unit of. Between sessions no product is listed. Off: false.
func (ss *Sessions) ProductWork() bool {
	if !ss.on() {
		return false
	}
	p, m := &ss.s.d.Persona.Workshop, ss.s.d.Cfg.Travel
	if p.ProductMarkupMax <= 0 || !ss.workshops() || m.Recipes() == nil {
		return false
	}
	left, markup := p.Budget-ss.s.productsSold, max(p.ProductMarkupMax, p.ProductMarkupMin)
	for _, it := range ss.s.d.World.Inventory.Items {
		if !ss.productItem(it) {
			continue
		}
		if n, cut := ss.spareUnits(it.TemplateID); cut && n < 1 {
			continue
		}
		if price := ss.productPrice(it.TemplateID, markup); price > 0 && left >= int64(price) {
			return true
		}
	}
	return false
}

// startProducts starts a sell store opening of the workshop's products the session selector
// picked: in a town of the store registry with room on its workshop place, ready as a store opening
// is (tradeReady), with products to sell (ProductWork) and no trade request of its own awaiting an
// answer. The carried products are stamped first, which the craft step does too. Its packets are
// the sell kind's, each one frame through the frame pacer, one per step (docs/crafter-market.md
// section 8).
func (ss *Sessions) startProducts(now time.Time) (Action, bool) {
	if f := ss.r.StampProducts; f != nil {
		f(now)
	}
	ss.refresh(now)
	return ss.open(now, Sell, ss.ProductWork)
}

// productItem reports whether the workshop sells carried item it in its sell store of products
// (docs/crafter-market.md section 5.1): a template with a reference price (tradable: the travel
// map's prices hold only those), not worn nor worn next, no quest item nor augmented, that is a
// learned target's product no target's chain takes and not released to crystallize, a recipe
// scroll it cannot register (spareScroll, D57 Q5), or Crystal D or C (cut to spareCrystals). The
// keep hook holds all of them, so the merchant's loot test never lists them. The one weapon the
// bot holds to fall back to (gear's KeepsFallback) is not listed; its other copies are.
func (ss *Sessions) productItem(it Item) bool {
	m := ss.s.d.Cfg.Travel
	if !ss.workshops() || m.Recipes() == nil || m.Prices()[it.TemplateID] <= 0 {
		return false
	}
	if it.Equipped || it.SubCategory == botclient.SubCategoryQuest || it.Augmentation != 0 || ss.wearsNext(it) {
		return false
	}
	switch t := it.TemplateID; {
	case soldCrystal(t):
		return true
	case ss.recipeScroll(t):
		return ss.spareScroll(t)
	default:
		k := ss.keep()
		return k.Products[t] && !k.Materials[t] && !ss.released(it) && !ss.keepsFallback(it)
	}
}

func (ss *Sessions) keepsFallback(it Item) bool {
	f := ss.s.d.KeepsFallback
	return f != nil && f(it)
}

func (ss *Sessions) wearsNext(it Item) bool {
	f := ss.s.d.WearsNext
	return f != nil && f(it)
}

func (ss *Sessions) released(it Item) bool {
	f := ss.r.Released
	return f != nil && f(it)
}

func (ss *Sessions) recipeScroll(t int32) bool {
	if f := ss.r.Scroll; f != nil {
		_, ok := f(t)
		return ok
	}
	return false
}

// spareScroll reports whether recipe scroll t is one the workshop cannot register: refused for good
// this session, every recipe it teaches in the book already, or each in the book or known by enough
// others on a full page (SpareScroll, #1614). Else a scroll of a recipe above the craft's level is
// kept for when the craft reaches it.
func (ss *Sessions) spareScroll(t int32) bool {
	if f := ss.r.ScrollRefused; f != nil && f(t) {
		return true
	}
	if f := ss.r.SpareScroll; f != nil && f(t) {
		return true
	}
	var recipes []int32
	if f := ss.r.Scroll; f != nil {
		recipes, _ = f(t)
	}
	book := &ss.s.d.World.Recipes
	return !slices.ContainsFunc(recipes, func(id int32) bool { return !book.Has(id) })
}

// spareCrystals are the carried units of sold crystal t the sell store lists: past what the learned
// targets' chains take of it (FreeCrystals) and what the planned exchange takes of it, so the store
// never sells the crystals the market errand would buy back.
func (ss *Sessions) spareCrystals(t int32) int64 {
	spare := ss.FreeCrystals(t)
	if i := slices.Index(soldCrystals[:], t); i >= 0 && ss.r.PlannedCrystals != nil {
		if c, ok := ss.r.PlannedCrystals(); ok {
			spare -= c[i]
		}
	}
	return max(spare, 0)
}

// FreeCrystals are the carried units of crystal t past what a workshop's learned targets' chains
// take of it, one craft each, less what the private warehouse holds of it: the units an exchange may
// take or the sell store list (multisell's Hooks.FreeCrystals). A bot not playing the workshop
// frees every carried unit.
func (ss *Sessions) FreeCrystals(t int32) int64 {
	if !ss.on() {
		return 0
	}
	if !ss.workshops() || ss.s.d.Cfg.Travel.Recipes() == nil {
		return ss.carriedLoose(t)
	}
	need := ss.keep().Crystals[t]
	if f := ss.r.Private; f != nil {
		for _, r := range f().Contents {
			if r.TemplateID == t {
				need -= int64(r.Count)
			}
		}
	}
	return max(ss.carriedLoose(t)-max(need, 0), 0)
}

// spareUnits are the carried units of template t the sell store may list, cut false for one it
// lists whole: a sold crystal's spareCrystals, and of a shot the workshop keeps to hunt with the
// units past that (SessionReads.ShotBound, #1777), so the store never sells under it.
func (ss *Sessions) spareUnits(t int32) (n int64, cut bool) {
	if soldCrystal(t) {
		return ss.spareCrystals(t), true
	}
	if f := ss.r.ShotBound; f != nil {
		if kept, ok := f(t); ok {
			return ss.carriedLoose(t) - int64(kept), true
		}
	}
	return 0, false
}

// productPrice is the sell store's unit price of product template t at markup percent of its
// reference price (docs/crafter-market.md section 4), under the base price of a merchant selling it
// when a spawned one does: a list of an NPC with no spawn, the Sales Cat's selling Crystal D and C,
// caps nothing (#908); 0 lists it not.
func (ss *Sessions) productPrice(t int32, markup int) int32 {
	m := ss.s.d.Cfg.Travel
	p := int64(m.Prices()[t]) * int64(markup) / 100
	if c, ok := m.Cheapest()[t]; ok && m.SpawnedSold()[t] && p >= int64(c) {
		p = int64(c) - 1
	}
	if p < 1 {
		return 0
	}
	return int32(min(p, math.MaxInt32))
}

// sellRowLimit is the sell store's row limit: ExStorageMaxCount's once the server sent it, else the
// shipped limit of the bot's race.
func (ss *Sessions) sellRowLimit() int {
	s := &ss.s.d.World.Self
	if n := s.StorageLimits.SellStore; n > 0 {
		return int(n)
	}
	if s.Race == botclient.RaceDwarf {
		return sellStoreRowsDwarf
	}
	return sellStoreRowsOther
}

// productRows is the sell store's list of the workshop's products (docs/crafter-market.md section
// 5.1): the manage list's candidates that are products (productItem), the shots customers ask for
// on the board first (askedShot, #948, #1777), then the most valuable (reference price, then
// template), each at the session's markup (productPrice, drawn between
// ProductMarkupMin and ProductMarkupMax at the session's first list), each sold crystal and shot
// cut to its spare units (spareUnits), one with none taking no row. A row lists the units the workshop budget left covers (WorkshopPolicy.Budget), the
// list cut so the adena carried plus every row's total stays within the largest int32
// (privatestore/lists.go FillSell, which refuses the list past it); at most sellRowLimit rows. It
// keeps them for the market board.
func (ss *Sessions) productRows() []Row {
	s := ss.s
	m, p := s.d.Cfg.Travel, &s.d.Persona.Workshop
	if ss.productMarkup == 0 {
		lo, hi := max(p.ProductMarkupMin, 1), max(p.ProductMarkupMax, p.ProductMarkupMin, 1)
		ss.productMarkup = lo
		if s.d.Rand != nil {
			ss.productMarkup += s.d.Rand.IntN(hi - lo + 1)
		}
	}
	var cands []botclient.StoreItem
	for _, c := range s.candidates {
		if it, ok := s.d.World.Inventory.Items[c.ObjectID]; ok && c.Count > 0 && ss.productItem(it) {
			cands = append(cands, c)
		}
	}
	asked, spare := map[int32]int{}, map[int32]int64{}
	for _, c := range cands {
		if ss.askedShot(c.TemplateID) {
			asked[c.TemplateID] = 1
		}
		if n, cut := ss.spareUnits(c.TemplateID); cut {
			spare[c.TemplateID] = n
		}
	}
	slices.SortStableFunc(cands, func(x, y botclient.StoreItem) int {
		return cmp.Or(cmp.Compare(asked[y.TemplateID], asked[x.TemplateID]),
			cmp.Compare(m.Prices()[y.TemplateID], m.Prices()[x.TemplateID]), cmp.Compare(x.TemplateID, y.TemplateID))
	})
	left, room := p.Budget-s.productsSold, math.MaxInt32-ss.adena()
	limit := ss.sellRowLimit()
	var rows []Row
	for _, c := range cands {
		if len(rows) == limit {
			break
		}
		price := int64(ss.productPrice(c.TemplateID, ss.productMarkup))
		if price <= 0 {
			continue
		}
		n := min(int64(c.Count), left/price, room/price)
		if sp, ok := spare[c.TemplateID]; ok {
			n = min(n, sp)
		}
		if n < 1 {
			continue
		}
		rows = append(rows, Row{Object: c.ObjectID, Count: int32(n), Price: int32(price)})
		left -= n * price
		room -= n * price
		if _, ok := spare[c.TemplateID]; ok {
			spare[c.TemplateID] -= n
		}
	}
	s.setListed(rows)
	return rows
}

// askedShot reports whether template t is a workshop shot (view.WorkshopShot) a customer asks for on
// the market board: the sell list gives each such shot a row ahead of the price ranking
// (productRows), as a shot's reference price ranks it under most products.
func (ss *Sessions) askedShot(t int32) bool {
	return view.WorkshopShot(ss.s.d.Cfg.Travel, t) && slices.ContainsFunc(ss.boardView().Demand(), func(d botclient.MarketDemand) bool { return d.Item() == t })
}
