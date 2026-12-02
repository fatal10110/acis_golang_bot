package botclient

import "slices"

// The workshop's Crystal C supply (#982, docs/crafter-market.md section 4,
// "Crystal C supply"; docs/multisell.md "1001 as a crystal source"): no
// spawned merchant sells Crystal C nor C-grade gear, so a Warsmith's
// workshop (Crystallize 2, the server's CanCrystallize for C) short of
// Crystal C buys a pair of D-grade swords a spawned merchant sells, trades
// them and Crystal D for a C-grade dual sword at a blacksmith's list 1001,
// and crystallizes the dual at its next craft step. The batch is a planned
// exchange (plannedExchange) like a gear plan's: the gear tier buys the
// swords (exchangeWants), the keep set holds them and the crystals
// (exchangeKeeps), the stock request carries the crystals (workshopStock),
// the rule 9 errand "exchange" trades them in (ruleExchange), and the
// Crystal D comes from the workshop's own sources (crystalDLack).

// crystalCLevel is the Crystallize level the server crystallizes C-grade
// gear at (model/item/crystal.go CanCrystallize: C needs a level over 1).
const crystalCLevel = 2

// crystalCShort reports whether the workshop holds less Crystal C, carried
// and stored (crystalHeld), with what the C-grade gear it carries or stores
// to crystallize gives (crystalCDue), than one craft of each learned
// target's chain takes (workshopKeep): a stock floor (#982 owner decision).
func (b *Brain) crystalCShort() bool {
	need := b.workshopKeep().crystals[crystalC]
	return need > 0 && b.crystalHeld(crystalC)+b.crystalCDue() < need
}

// crystalCDue are the Crystal C the C-grade gear the workshop carries
// unequipped or stores gives crystallized: worth it at its Crystallize
// level, no customer asking for it (crystalWorth), and no learned target's
// product or material. It reads no keep hook, which asks the planned
// exchange (crystalExchange) back.
func (b *Brain) crystalCDue() int64 {
	k, m := b.workshopKeep(), b.cfg.Travel
	var n int64
	due := func(it Item) {
		if y := m.crystals[it.TemplateID]; y.crystal == crystalC && !it.Equipped && !k.products[it.TemplateID] && !k.materials[it.TemplateID] && b.crystalWorth(it) {
			n += int64(y.count) * int64(it.Count)
		}
	}
	for _, it := range b.world.Inventory.Items {
		due(it)
	}
	for _, r := range b.wh.private.Contents {
		due(Item{TemplateID: r.TemplateID, Count: r.Count})
	}
	return n
}

// crystalExchange is the workshop's Crystal C batch (#982): while Crystal C
// is short (crystalCShort) and the bot crystallizes C-grade gear
// (crystalCLevel), the row of list 1001 making the C-grade dual it
// crystallizes at a gain (worthCrystallizing) from swords spawned merchants
// sell and Crystal D, no Crystal C, cheapest per crystal C: the swords at
// the merchants' cheapest base price, the row's adena that is no tax
// ingredient and its Crystal D at what the workshop's D-grade gear makes
// it for (crystalDCost), over the dual's crystals (Crimson Sword ×
// Crimson Sword: 2 × 1,063,700 and 54 × 605 for 784, about 2,755 a
// crystal); the fewest Crystal D of equal ones, then the lowest template. A row the server refused
// (exchangeErrand.refused) is out. The offer buys the swords the bot does
// not carry unworn (buy, at spend), and is false when the adena past the
// workshop tier's floor does not pay spend: the workshop's own adena,
// never the clan's (D19), one batch at a time, for the dual carried counts
// toward the floor (crystalCDue).
func (b *Brain) crystalExchange() (exchangeOffer, bool) {
	m := b.cfg.Travel
	level := b.world.Skills[skillCrystallize].Level
	if !b.workshops() || m.recipes == nil || level < crystalCLevel || len(m.dualGear) == 0 || !b.crystalCShort() {
		return exchangeOffer{}, false
	}
	dp, dc := b.crystalDCost()
	var best exchangeOffer
	var bestCost, bestYield int64 // best's cost, in 1/dc adena, and Crystal C
	found := false
	for _, id := range m.dualGear {
		y, ok := m.worthCrystallizing(id, level)
		if !ok || y.crystal != crystalC {
			continue
		}
		for _, src := range m.multisellSources(id) {
			if src.list.name != dualList || b.exchange.refused[src] {
				continue
			}
			pieces, crystals, adena, ok := exchangeRow(src.list.name, src.list.rows[src.entry], m.gear)
			if !ok || crystals[1] > 0 || len(pieces) == 0 {
				continue
			}
			pair := adena
			for _, g := range pieces {
				if p := m.cheapest[g]; p > 0 && m.spawnedSold[g] {
					pair += int64(p)
				} else {
					pair = -1
					break
				}
			}
			if pair < 0 {
				continue
			}
			cost, c := pair*dc+crystals[0]*dp, int64(y.count)
			if found {
				d := cost*bestYield - bestCost*c
				if d > 0 || d == 0 && (crystals[0] > best.crystals[0] || crystals[0] == best.crystals[0] && id > best.item) {
					continue
				}
			}
			best = exchangeOffer{item: id, src: src, gear: pieces, crystals: crystals, spend: adena}
			bestCost, bestYield, found = cost, c, true
		}
	}
	if !found {
		return exchangeOffer{}, false
	}
	o := best
	held := make(map[int32]int64, 2)
	for _, g := range o.gear {
		if _, seen := held[g]; !seen {
			held[g] = b.carriedLoose(g)
		}
		if held[g] > 0 {
			held[g]--
			continue
		}
		o.buy = append(o.buy, g)
		o.spend += int64(m.cheapest[g])
	}
	if o.spend > int64(b.carried(adenaID))-b.floor(tierWorkshop) {
		return exchangeOffer{}, false
	}
	o.cost, o.batch = o.spend, true
	return o, true
}

// batchGear reports whether template t is a sword of the planned Crystal C
// batch (crystalExchange): the gear errand never wears it.
func (b *Brain) batchGear(t int32) bool {
	if _, ok := b.gearItem(t); !ok || !b.workshops() {
		return false
	}
	o, ok := b.plannedExchange()
	return ok && o.batch && slices.Contains(o.gear, t)
}
