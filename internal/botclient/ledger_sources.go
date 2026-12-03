package botclient

import (
	"maps"
	"slices"
)

// The ledger's sources past the gear (DH8, docs/items.md "Ledger
// sources"): the arrows a bow shoots, the enchant scrolls that bring the
// worn gear to its safe level and the crystals a planned multisell exchange
// lacks, each published as units of demand, only where the bots fill it
// among themselves (ledgerIndex.sourced): a craft, a drop or a spoil, or
// another bot's crystallizing. What a spawned NPC sells stays with the shop
// errand and out of the ledger (SourceBought).
//
// Pacing: a customer computes them once per demandGap in publishDemand and
// sends them only when they changed; publishing is board-local (setSources)
// and sends no packet.

// sourced reports whether item id is a ledger source's (DH8): its source
// is a craft, a drop, a spoil or the workshops' crystallizing, none a
// spawned NPC sells.
func (ix *ledgerIndex) sourced(id int32) bool {
	switch ix.source(id) {
	case SourceCrafted, SourceDropped, SourceSpoiled, SourceCrystallized:
		return true
	}
	return false
}

// sourcePieces are a customer's ledger source pieces (DH8), by item: the
// arrows the shop errand would buy (arrowWants), at the supplies tier; the
// plain enchant scrolls its worn gear lacks to its safe level
// (enchantNeeds), and the crystals its planned exchange lacks
// (exchangeOffer.short, not a workshop's Crystal C batch), at the gear
// tier. Only the sourced ones (ledgerIndex.sourced) are published, each at
// its reference price, bounded so its units take at most the adena past
// its tier's floor.
func (b *Brain) sourcePieces() []wantPiece {
	r, m := b.cfg.Market, b.cfg.Travel
	if r == nil || m == nil {
		return nil
	}
	units := make(map[int32]int64)
	price := make(map[int32]int64)
	put := func(id int32, n int64, t tier) {
		if id == 0 || n <= 0 || !r.index.sourced(id) {
			return
		}
		left := max(int64(b.carried(adenaID))-b.floor(t), 0)
		units[id] += n
		price[id] = max(price[id], min(int64(m.prices[id]), left/n))
	}
	for _, w := range b.arrowWants() {
		put(w.Item, int64(w.Count), tierSupplies)
	}
	for id, n := range b.enchantNeeds() {
		put(id, n, tierGear)
	}
	if o, ok := b.plannedExchange(); ok && !o.batch {
		for i, n := range o.short {
			put(exchangeCrystals[i], n, tierGear)
		}
	}
	var out []wantPiece
	for _, id := range slices.Sorted(maps.Keys(units)) {
		out = append(out, wantPiece{item: id, units: int32(min(units[id], int64(1<<31-1))), price: price[id]})
	}
	return out
}

// enchantNeeds are the plain enchant scrolls (normalScrolls) the worn
// enchantable graded pieces take to their safe level, +3, +4 for full-body
// armor, whatever EnchantPolicy.Risk says (past it a scroll may break the
// piece), less the scrolls of each kind and grade carried (plain, blessed
// or crystal: enchantPlan uses any), by scroll template.
func (b *Brain) enchantNeeds() map[int32]int64 {
	need := make(map[enchantScroll]int64)
	for _, it := range b.world.Inventory.Items {
		if !it.Equipped || !enchantable(it.TemplateID) {
			continue
		}
		g, ok := b.gearItem(it.TemplateID)
		if !ok || g.grade <= 0 {
			continue
		}
		safe := enchantSafeMax
		if it.BodySlot == partFullArmor {
			safe = enchantSafeMaxFull
		}
		if n := safe - int(it.Enchant); n > 0 {
			need[enchantScroll{weapon: slotOf(it.BodySlot) == slotWeapon, grade: g.grade}] += int64(n)
		}
	}
	for _, it := range b.world.Inventory.Items {
		if s, ok := enchantScrolls[it.TemplateID]; ok {
			need[enchantScroll{weapon: s.weapon, grade: s.grade}] -= int64(it.Count)
		}
	}
	out := make(map[int32]int64)
	for k, n := range need {
		if id := normalScrolls[k]; id != 0 && n > 0 {
			out[id] = n
		}
	}
	return out
}

// setSources sets customer's ledger source pieces, none removing them
// (DH8). Only the ledger reads them (ledgerInput): no version moves.
func (r *StoreRegistry) setSources(customer int32, pieces []wantPiece) {
	r.mu.Lock()
	defer r.mu.Unlock()
	putPieces(r.board.sources, customer, pieces)
}
