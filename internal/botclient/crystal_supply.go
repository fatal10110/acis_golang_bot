package botclient

import (
	"slices"
	"time"
)

// The workshop's Crystal D supply past its loot (#948, docs/crafter-market.md
// section 4, "Crystal D"): no spawned merchant sells Crystal D, so beside
// the looted D-grade gear it keeps to crystallize (crystalLoot) the
// workshop crystallizes the D-grade gear products it crafted that stayed
// unsold for WorkshopPolicy.ProductAge (stampProducts), and its buy store
// buys the D-grade gear fighters replace while its chains lack Crystal D
// (gearRows), to crystallize it too.

// dGear reports whether template t is D-grade gear the workshop's
// Crystallize level crystallizes at a gain (worthCrystallizing, Crystal D
// its yield).
func (b *Brain) dGear(t int32) bool {
	y, ok := b.cfg.Travel.worthCrystallizing(t, b.world.Skills[skillCrystallize].Level)
	return ok && y.crystal == crystalD
}

// releasedGear reports whether carried item it is D-grade gear (dGear) the
// workshop's keep hook no longer keeps as a product (workshopHold) but
// keeps to crystallize (crystalLoot: no customer asks for it on the board):
// a product the sell store left unsold for ProductAge (aged), or a piece
// its buy store bought to crystallize (bought). The craft step
// crystallizes it (unwantedGear); the sell store never lists it
// (productItem).
func (b *Brain) releasedGear(it Item) bool {
	w := &b.ws
	if !w.aged[it.ObjectID] && !w.bought[it.ObjectID] {
		return false
	}
	return b.dGear(it.TemplateID) && b.crystalLoot(it)
}

// stampProducts notes at now when the town spell first saw each carried
// D-grade gear product (dGear, a learned target's product), and marks aged
// the ones seen ProductAge or more before now; ProductAge 0 ages none. The
// craft step (workshopCraft) and the sell session's start (startProducts)
// stamp, so a product crafted in a spell's craft step counts from that
// spell's sell session, the first that offers it. An object no longer
// carried leaves the notes, as does a bought piece no longer carried. The
// notes are the brain's and start again on a new game session.
func (b *Brain) stampProducts(now time.Time) {
	w, age := &b.ws, b.persona.Workshop.ProductAge
	if !b.workshops() || b.cfg.Travel.recipes == nil {
		return
	}
	k := b.workshopKeep()
	seen := make(map[int32]time.Time)
	aged := make(map[int32]bool)
	for id, it := range b.world.Inventory.Items {
		if it.Equipped || !k.products[it.TemplateID] || !b.dGear(it.TemplateID) {
			continue
		}
		first, ok := w.productSeen[id]
		if !ok {
			first = now
		}
		seen[id] = first
		if age > 0 && !now.Before(first.Add(age)) {
			aged[id] = true
		}
	}
	w.productSeen, w.aged = seen, aged
	for id := range w.bought {
		if _, ok := b.world.Inventory.Items[id]; !ok {
			delete(w.bought, id)
		}
	}
}

// crystalDShort reports whether the workshop holds less Crystal D, carried
// and in its private warehouse, than one craft of each learned target's
// chain takes (workshopKeep): the buy store then lists D-grade gear to
// crystallize (gearRows). A Soulshot D chain takes one per craft, and one
// crystallized piece gives 18 to several hundred.
func (b *Brain) crystalDShort() bool {
	need := b.workshopKeep().crystals[crystalD]
	if need <= 0 {
		return false
	}
	have := b.carriedLoose(crystalD)
	for _, r := range b.wh.private.Contents {
		if r.TemplateID == crystalD {
			have += int64(r.Count)
		}
	}
	return have < need
}

// buyGear reports whether the buy store lists template t as D-grade gear to
// crystallize while Crystal D is short (crystalDShort): D-grade gear worth
// crystallizing (dGear) the keep hook would keep to crystallize
// (crystalLoot: no customer asks for it), no chain's material, listable
// (buyListable), at a price over the merchant's buy-back (overBuyBack: the
// fighters' sale errand sells their junk to no store paying less) and under
// what its crystals are worth by reference price, so the workshop never
// pays more than it gets. The server lists only a template the owner holds
// (privatestore.ItemsToBuy, worn items included): the workshop's own gear,
// products and kept loot.
func (b *Brain) buyGear(t int32, price int32) bool {
	m := b.cfg.Travel
	if !b.dGear(t) || !b.crystalLoot(Item{TemplateID: t}) || b.workshopKeep().materials[t] || !b.buyListable(t) {
		return false
	}
	y := m.crystals[t]
	return overBuyBack(price, m.prices[t]) && int64(price) < int64(y.count)*int64(m.prices[y.crystal])
}

// gearWork reports whether the buy store has D-grade gear to list while
// Crystal D is short (crystalDShort): a template the bot holds (worn or
// carried) it would buy (buyGear) at BuyMarkupMax, one unit of which budget
// covers. An enchanted piece lists no row (buyListRows: the server's
// CanPassBuy needs the template's first instance at the row's enchant, and
// a row is +0), so it is no work.
func (b *Brain) gearWork(budget int64) bool {
	markup := b.persona.Workshop.BuyMarkupMax
	if !b.crystalDShort() {
		return false
	}
	for _, it := range b.world.Inventory.Items {
		if it.Enchant != 0 {
			continue
		}
		if p := b.buyPrice(it.TemplateID, markup); budget >= int64(p) && b.buyGear(it.TemplateID, p) {
			return true
		}
	}
	return false
}

// noteBought marks bought the carried objects of the open buy store's gear
// rows the bot did not carry when it listed them: what fighters sold it,
// which the craft step crystallizes (releasedGear) even when its template
// is a product.
func (b *Brain) noteBought() {
	st, w := &b.store, &b.ws
	if st.buy.held == nil {
		return
	}
	for id, it := range b.world.Inventory.Items {
		if st.buy.held[id] || !slices.ContainsFunc(st.buy.rows, func(l buyListed) bool { return l.gear && l.row.TemplateID == it.TemplateID }) {
			continue
		}
		if w.bought == nil {
			w.bought = make(map[int32]bool)
		}
		w.bought[id] = true
	}
}
