package pvp

import "github.com/fatal10110/acis_golang_bot/internal/brain/view"

// cpGreaterUnits is how many CP Potions (5591, 50 CP) a Greater CP Potion
// (5592, 200 CP) counts for on the CP stock (PvPPolicy.CPStock;
// items/5500-5599.xml).
const cpGreaterUnits = 4

// CPUnits is how many CP Potions template id counts for on the CP stock:
// cpGreaterUnits for a Greater CP Potion, 1 for a CP Potion, 0 for any other
// template. The market errand sizes its purchase by it.
func CPUnits(id int32) int32 {
	switch id {
	case itemGreaterCPPotion:
		return cpGreaterUnits
	case itemCPPotion:
		return 1
	}
	return 0
}

// CPHeld is the CP stock the bot carries, in CP Potions. Off: 0.
func (p *Pvp) CPHeld() int32 {
	if p == nil {
		return 0
	}
	return view.Carried(p.w, itemCPPotion) + cpGreaterUnits*view.Carried(p.w, itemGreaterCPPotion)
}

// CPShort is what the supply list asks for of the CP stock (PvPPolicy.CPStock,
// docs/pvp/cp-potions.md "Stock", D43), in CP Potions: nothing at a CPStock of 0
// or while the bot carries Supply.Refill percent of it or more (the supply
// meter's Refills); else the difference, at most what the weight left under
// BuyLoad once the other supplies are carried takes (CPLack). No spawned merchant
// sells either potion, so only the market errand buys it, cheapest per CP and
// Greater first at an equal price. Off, or with the supply meter off (the
// refill threshold is its own): 0.
func (p *Pvp) CPShort() int32 {
	if p == nil {
		return 0
	}
	stock, have := p.p.PvP.CPStock, p.CPHeld()
	if stock <= 0 || !p.meter.Refills(have, stock) {
		return 0
	}
	return p.CPLack()
}

// CPLack is what the CP stock lacks, in CP Potions, at most what the weight left
// under BuyLoad once the other supplies are carried takes: the amount a purchase
// under way fills up to, CPShort without its refill threshold (the priest stop's
// second row). Off: 0.
func (p *Pvp) CPLack() int32 {
	if p == nil {
		return 0
	}
	n := max(p.p.PvP.CPStock-p.CPHeld(), 0)
	sup := p.meter.Supplies()
	if room, capped := p.meter.WeightCap(sup); capped && p.travel() != nil {
		weights := p.travel().Weights()
		for _, s := range sup {
			room -= int64(s.Count) * int64(weights[s.Item])
		}
		if wt := weights[itemCPPotion]; wt > 0 {
			n = min(n, int32(max(room, 0)/int64(wt)))
		}
	}
	return n
}
