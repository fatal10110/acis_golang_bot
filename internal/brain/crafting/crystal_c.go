package crafting

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The workshop's Crystal C supply (#982, docs/crafter-market.md section 4, "Crystal C supply";
// docs/multisell.md "1001 as a crystal source"): no spawned merchant sells Crystal C nor C-grade
// gear, so a Warsmith's workshop (Crystallize 2, the server's CanCrystallize for C) short of
// Crystal C buys a pair of D-grade swords a spawned merchant sells, trades them and Crystal D
// for a C-grade dual sword at a blacksmith's list 1001, and crystallizes the dual at its next
// craft step. The port of crystal_c.go of the present brain, reading the workshop through
// Hooks.Workshop (off: no workshop, no batch).

// crystalCLevel is the Crystallize level the server crystallizes C-grade gear at
// (model/item/crystal.go CanCrystallize: C needs a level over 1).
const crystalCLevel = 2

// crystalCShort reports whether the workshop holds less Crystal C, carried and stored, with what
// the C-grade gear it carries or stores to crystallize gives (crystalCDue), than one craft of
// each learned target's chain takes: a stock floor (#982 owner decision).
func (c *Crafting) crystalCShort() bool {
	need := c.keep().Crystals[crystalC]
	return need > 0 && c.crystalHeld(crystalC)+c.crystalCDue() < need
}

// crystalCDue are the Crystal C the C-grade gear the workshop carries unequipped or stores gives
// crystallized: worth it at its Crystallize level, no customer asking for it, no learned
// target's product or material, and not the weapon gear holds to fall back to (keptBack). It
// reads no keep hook itself, which asks the planned exchange (CrystalExchange) back.
func (c *Crafting) crystalCDue() int64 {
	k, m := c.keep(), c.d.Cfg.Travel
	var n int64
	due := func(it botclient.Item) {
		if y := m.Crystals()[it.TemplateID]; y.Crystal() == crystalC && !it.Equipped && !k.Products[it.TemplateID] && !k.Materials[it.TemplateID] && c.worth(it) && !c.keptBack(it) {
			n += int64(y.Count()) * int64(it.Count)
		}
	}
	for _, it := range c.d.World.Inventory.Items {
		due(it)
	}
	for _, r := range c.private().Contents {
		due(botclient.Item{TemplateID: r.TemplateID, Count: r.Count})
	}
	return n
}

// keptBack reports whether carried item it is the weapon gear holds to fall back to, which
// the craft step never crystallizes and no exchange takes (Deps.KeepsFallback).
func (c *Crafting) keptBack(it botclient.Item) bool {
	return c.d.KeepsFallback != nil && c.d.KeepsFallback(it)
}

// CrystalExchange is the workshop's Crystal C batch (#982; multisell's Hooks.CrystalBatch):
// while Crystal C is short and the bot crystallizes C-grade gear (crystalCLevel), the row of
// list 1001 making the C-grade dual it crystallizes at a gain (WorthCrystallizing) from swords
// spawned merchants sell and Crystal D, no Crystal C, cheapest per crystal C: the swords at the
// merchants' cheapest base price, the row's adena that is no tax ingredient and its Crystal D
// at what the workshop's D-grade gear makes it for (crystalDCost), over the dual's crystals
// (Crimson Sword x Crimson Sword: 2 x 1,063,700 and 54 x 605 for 784, about 2,755 a crystal);
// the fewest Crystal D of equal ones, then the lowest template. A row the server refused is out.
// The offer buys the swords the bot does not carry unworn, the one gear holds to fall back to
// not counted (multisell.Spare, #1704; Buy, at Spend), and is false when the
// adena past the workshop tier's floor does not pay Spend: the workshop's own adena, never the
// clan's (D19), one batch at a time, for the dual carried counts toward the floor
// (crystalCDue). Off: none.
func (c *Crafting) CrystalExchange() (multisell.Offer, bool) {
	if !c.workshops() {
		return multisell.Offer{}, false
	}
	m := c.d.Cfg.Travel
	level := c.d.World.Skills[skillCrystallize].Level
	if m.Recipes() == nil || level < crystalCLevel || len(m.DualGear()) == 0 || !c.crystalCShort() {
		return multisell.Offer{}, false
	}
	var refused map[botclient.MultisellSource]bool
	if c.d.Refused != nil {
		refused = c.d.Refused()
	}
	dp, dc := c.crystalDCost()
	var best multisell.Offer
	var bestCost, bestYield int64 // best's cost, in 1/dc adena, and Crystal C
	found := false
	for _, id := range m.DualGear() {
		y, ok := m.WorthCrystallizing(id, level)
		if !ok || y.Crystal() != crystalC {
			continue
		}
		for _, src := range m.MultisellSources(id) {
			if src.ListName() != botclient.DualList || refused[src] {
				continue
			}
			pieces, crystals, adena, ok := botclient.ExchangeRow(src.ListName(), src.Row(), m.Gear())
			if !ok || crystals[1] > 0 || len(pieces) == 0 {
				continue
			}
			pair := adena
			for _, g := range pieces {
				if p := m.Cheapest()[g]; p > 0 && m.SpawnedSold()[g] {
					pair += int64(p)
				} else {
					pair = -1
					break
				}
			}
			if pair < 0 {
				continue
			}
			cost, cr := pair*dc+crystals[0]*dp, int64(y.Count())
			if found {
				d := cost*bestYield - bestCost*cr
				if d > 0 || d == 0 && (crystals[0] > best.Crystals[0] || crystals[0] == best.Crystals[0] && id > best.Item) {
					continue
				}
			}
			best = multisell.Offer{Item: id, Src: src, Gear: pieces, Crystals: crystals, Spend: adena}
			bestCost, bestYield, found = cost, cr, true
		}
	}
	if !found {
		return multisell.Offer{}, false
	}
	o := best
	held := make(map[int32]int64, 2)
	for _, g := range o.Gear {
		if _, seen := held[g]; !seen {
			held[g] = multisell.Spare(c.d.World, g, c.keptBack)
		}
		if held[g] > 0 {
			held[g]--
			continue
		}
		o.Buy = append(o.Buy, g)
		o.Spend += int64(m.Cheapest()[g])
	}
	if o.Spend > int64(view.Carried(c.d.World, adenaID))-c.floor() {
		return multisell.Offer{}, false
	}
	o.Cost, o.Batch = o.Spend, true
	return o, true
}

// BatchGear reports whether template t is a sword of the planned Crystal C batch
// (CrystalExchange): the gear errand does not wear it (the workshop's keep hook says so),
// but for the one held to fall back to once no weapon is worn (multisell's HeldBare). Off:
// false.
func (c *Crafting) BatchGear(t int32) bool {
	if !c.workshops() || c.d.Planned == nil {
		return false
	}
	if _, ok := c.d.Cfg.Travel.Gear()[t]; !ok {
		return false
	}
	o, ok := c.d.Planned()
	return ok && o.Batch && slices.Contains(o.Gear, t)
}
