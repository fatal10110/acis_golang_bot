package botclient

import (
	"math"
	"slices"
	"time"
)

// The workshop's Crystal D supply past its loot (#948, docs/crafter-market.md
// section 4, "Crystal D"): no spawned merchant sells Crystal D, so beside
// the looted D-grade gear it keeps to crystallize (crystalLoot) the
// workshop crystallizes the D-grade gear products it crafted that stayed
// unsold for WorkshopPolicy.ProductAge (stampProducts), and its buy store
// buys the D-grade gear fighters replace while its chains lack Crystal D
// (gearRows), to crystallize it too; and its shop errand buys D-grade gear
// a spawned merchant sells (crystalGearWants, #981) to crystallize as
// well.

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
	w.shopGear = shopGearBuy{}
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

// crystalHeld is how many units of crystal t the workshop holds: carried
// unequipped and in its private warehouse.
func (b *Brain) crystalHeld(t int32) int64 {
	have := b.carriedLoose(t)
	for _, r := range b.wh.private.Contents {
		if r.TemplateID == t {
			have += int64(r.Count)
		}
	}
	return have
}

// crystalDLack is how many Crystal D the workshop lacks (#981): one craft of
// each learned target's chain (workshopKeep) and the planned exchange's
// (plannedExchange: the Crystal C batch of list 1001, crystalExchange),
// less what it holds (crystalHeld) and what the craft step's crystallizing
// of the D-grade gear it carries or stores to crystallize (unwantedGear)
// gives.
func (b *Brain) crystalDLack() int64 {
	need := b.workshopKeep().crystals[crystalD]
	if o, ok := b.plannedExchange(); ok {
		need += o.crystals[0]
	}
	if need <= 0 {
		return 0
	}
	need -= b.crystalHeld(crystalD)
	due := func(it Item) {
		if y := b.cfg.Travel.crystals[it.TemplateID]; y.crystal == crystalD && !it.Equipped && b.unwantedGear(it) {
			need -= int64(y.count) * int64(it.Count)
		}
	}
	for _, it := range b.world.Inventory.Items {
		due(it)
	}
	for _, r := range b.wh.private.Contents {
		due(Item{TemplateID: r.TemplateID, Count: r.Count})
	}
	return max(need, 0)
}

// crystalGearWants is the shop errand's workshop tier row of D-grade gear a
// spawned merchant sells, for the craft step to crystallize while the
// workshop lacks Crystal D (crystalDLack, #981, docs/crafter-market.md
// section 4): the piece cheapest per crystal at the merchants' cheapest
// base price, the smallest of equal ones (fewest crystals), then the lowest
// template; enough of it for the lack, rounded up to a whole piece, no more
// than the adena past the workshop tier's floor buys (the workshop's own
// adena, never the clan's, D19). Only gear the workshop crystallizes at a
// gain (dGear) that its keep hook would keep to crystallize (crystalLoot:
// no customer asks for it, no planned exchange takes it) and no chain's
// material. It needs the Crystallize skill; the craft step crystallizes
// the bought pieces (noteShopGear marks them bought, releasedGear), which
// the gear errand never wears (wireWorkshop's NoWear).
func (b *Brain) crystalGearWants() []buyRow {
	m := b.cfg.Travel
	if !b.workshops() || m.recipes == nil || b.world.Skills[skillCrystallize].Level < 1 {
		return nil
	}
	lack := b.crystalDLack()
	left := int64(b.carried(adenaID)) - b.floor(tierWorkshop)
	if lack <= 0 || left <= 0 {
		return nil
	}
	k := b.workshopKeep()
	var best int32
	var bp, bc int64 // best's price and crystals
	for t, sold := range m.spawnedSold {
		p := int64(m.cheapest[t])
		if !sold || p <= 0 || p > left || !b.dGear(t) {
			continue
		}
		c := int64(m.crystals[t].count)
		if best != 0 && !cheaperPerCrystal(t, p, c, best, bp, bc) {
			continue
		}
		if k.materials[t] || !b.crystalLoot(Item{TemplateID: t, Count: 1}) {
			continue
		}
		best, bp, bc = t, p, c
	}
	if best == 0 {
		return nil
	}
	n := min((lack+bc-1)/bc, left/bp)
	return []buyRow{{Item: best, Count: int32(min(n, math.MaxInt32))}}
}

// cheaperPerCrystal reports whether D-grade gear t at price p for c
// crystals ranks before best at bp for bc (crystalGearWants): cheaper per
// crystal, then fewer crystals (the smaller piece), then the lower id.
func cheaperPerCrystal(t int32, p, c int64, best int32, bp, bc int64) bool {
	d := p*bc - bp*c
	return d < 0 || d == 0 && (c < bc || c == bc && t < best)
}

// crystalDCost is what a Crystal D costs the workshop as p adena for c
// crystals: the D-grade gear spawned merchants sell cheapest per crystal
// at their cheapest base price (dGear, cheaperPerCrystal), about 605 a
// crystal; without one, Crystal D's reference price.
func (b *Brain) crystalDCost() (p, c int64) {
	m := b.cfg.Travel
	var best int32
	for t, sold := range m.spawnedSold {
		tp, tc := int64(m.cheapest[t]), int64(m.crystals[t].count)
		if sold && tp > 0 && b.dGear(t) && (best == 0 || cheaperPerCrystal(t, tp, tc, best, p, c)) {
			best, p, c = t, tp, tc
		}
	}
	if best == 0 {
		return int64(m.prices[crystalD]), 1
	}
	return p, c
}

// shopGearBuy is the shop errand's last buy of crystalGearWants' gear: its
// templates and the objects the bot carried when it sent the request, so
// the pieces it got are told from the ones it had (noteShopGear). It is
// owned by the brain goroutine.
type shopGearBuy struct {
	items []int32
	held  map[int32]bool
}

// noteShopBuy notes a shop errand's purchase of rows before it goes out:
// when a row is crystalGearWants' gear, the carried objects then.
func (b *Brain) noteShopBuy(rows []buyRow) {
	w := &b.ws
	w.shopGear = shopGearBuy{}
	gear := b.crystalGearWants()
	for _, r := range rows {
		if slices.ContainsFunc(gear, func(g buyRow) bool { return g.Item == r.Item }) {
			w.shopGear.items = append(w.shopGear.items, r.Item)
		}
	}
	if len(w.shopGear.items) == 0 {
		return
	}
	w.shopGear.held = make(map[int32]bool, len(b.world.Inventory.Items))
	for id := range b.world.Inventory.Items {
		w.shopGear.held[id] = true
	}
}

// noteShopGear marks bought, on an ItemList (the server's answer to the
// buy) or an InventoryUpdate, the carried objects of
// the shop errand's crystalGearWants purchase (noteShopBuy) the bot did not
// carry when it sent it: the craft step crystallizes them (releasedGear)
// even when their template is a product, and the gear errand never wears
// them (wireWorkshop's NoWear). The note ends once it marked some, or at
// the next stamp (stampProducts).
func (b *Brain) noteShopGear() {
	w := &b.ws
	g := &w.shopGear
	if len(g.items) == 0 {
		return
	}
	marked := false
	for id, it := range b.world.Inventory.Items {
		if g.held[id] || !slices.Contains(g.items, it.TemplateID) {
			continue
		}
		if w.bought == nil {
			w.bought = make(map[int32]bool)
		}
		w.bought[id], marked = true, true
	}
	if marked {
		*g = shopGearBuy{}
	}
}
