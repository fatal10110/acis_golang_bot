package dyes

import (
	"cmp"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// plan is what the bot does with its symbols: remove, the worn symbols its class cannot
// use (HennaInfo active id 0) that the datapack holds, in slot order; draw, as many
// symbols as the slots free after the removals hold. With the gear model and no persona
// table, draw are the symbols of the highest value gain (draws); else the symbols of the
// table (DyePolicy.Symbols, else the build's) the bot does not wear. Both are empty
// without a travel map and before the first HennaInfo; draw is empty for a class with no
// slot.
func (d *Dyes) plan() (remove, draw []datapack.Henna) {
	m, sy := d.travel(), &d.d.World.Symbols
	if m == nil || !sy.Known {
		return nil, nil
	}
	hennas := m.Hennas()
	var kept []int32
	free := sy.MaxSlots
	for _, w := range sy.Worn {
		if h, ok := hennas[w.SymbolID]; ok && w.Active == 0 {
			remove = append(remove, h)
			continue
		}
		free--
		kept = append(kept, w.SymbolID)
	}
	if free <= 0 {
		return remove, nil
	}
	if d.d.Persona.Dyes.Symbols == nil {
		if cur, ok := d.d.Gear.ModelDyes(); ok {
			return remove, d.draws(m, cur, int(free), remove)
		}
	}
	class := d.d.World.Self.ClassID
	var want []datapack.Henna
	for _, id := range d.kit().Dyes {
		if h, ok := hennas[id]; ok && h.UsableByClass(int(class)) {
			want = append(want, h)
		}
	}
	for _, id := range kept {
		if i := slices.IndexFunc(want, func(h datapack.Henna) bool { return int32(h.SymbolID) == id }); i >= 0 {
			want = slices.Delete(want, i, i+1)
		}
	}
	return remove, want[:min(int(free), len(want))]
}

// kit is the build's kit: its dye table and the stats it values.
func (d *Dyes) kit() botclient.ClassKit {
	if d.d.Build == nil {
		return botclient.ClassKit{}
	}
	return d.d.Build().Kit
}

// draws are the symbols to draw into free slots by the gear model (docs/strategy.md,
// Design section 5), cur the dyes the model values the bot with: slot by slot, of the
// symbols hennas.xml lets the bot's class draw that raise one of its kit's dye stats
// (Kit.DyeStats; any symbol with none), the one whose stat changes, added to the active
// symbols' and those drawn before it, add the most value (the model holds each stat's dye
// bonus to +5, as the server does), ties to the cheaper then the lower symbol id; only a
// symbol whose draw price and the dyes it lacks, at a merchant's base price, the adena past
// the gear tier's floor still pays after the removals' fees and the symbols before it. The
// kit's dye stats are the row's direction, drawn whatever the model makes of the stat they
// pay with; with none, a symbol is drawn only while it adds value.
func (d *Dyes) draws(m *botclient.TravelMap, cur charmodel.Attrs, free int, remove []datapack.Henna) []datapack.Henna {
	class := d.d.World.Self.ClassID
	stats := d.kit().DyeStats
	var cands []datapack.Henna
	for _, h := range m.Hennas() {
		if h.UsableByClass(int(class)) && (len(stats) == 0 || slices.ContainsFunc(stats, func(s string) bool { return stat(h, s) > 0 })) {
			cands = append(cands, h)
		}
	}
	slices.SortFunc(cands, func(x, y datapack.Henna) int { return cmp.Compare(x.SymbolID, y.SymbolID) })
	left := int64(d.carried(adenaID)) - d.d.Shop.Floor(needs.TierGear)
	for _, h := range remove {
		left -= int64(h.RemovePrice())
	}
	cheapest := m.Cheapest()
	need := make(map[int32]int32)
	var draw []datapack.Henna
	for range free {
		var best datapack.Henna
		var bestGain float64
		var bestCost int64
		for _, h := range cands {
			price, ok := cheapest[h.DyeID]
			if !ok {
				continue
			}
			have := d.carried(h.DyeID)
			buy := max(need[h.DyeID]+drawDyes-have, 0) - max(need[h.DyeID]-have, 0)
			cost := int64(buy)*int64(price) + int64(h.DrawPrice)
			if cost > left {
				continue
			}
			gain, _ := d.d.Gear.DyeGain(cur, h)
			if gain <= 0 && len(stats) == 0 {
				continue
			}
			if best.SymbolID == 0 || cmp.Or(cmp.Compare(gain, bestGain), cmp.Compare(best.DrawPrice, h.DrawPrice)) > 0 {
				best, bestGain, bestCost = h, gain, cost
			}
		}
		if best.SymbolID == 0 {
			break
		}
		draw = append(draw, best)
		cur, left = addDye(cur, best), left-bestCost
		need[best.DyeID] += drawDyes
	}
	return draw
}

// addDye is the dyes a with symbol h's bonuses and maluses added (the gear model's own,
// which the package does not export: a second copy).
func addDye(a charmodel.Attrs, h datapack.Henna) charmodel.Attrs {
	a.STR += h.STR
	a.CON += h.CON
	a.DEX += h.DEX
	a.INT += h.INT
	a.WIT += h.WIT
	a.MEN += h.MEN
	return a
}

// stat is how much symbol h changes the base stat named name (STR, CON, DEX, INT, WIT or
// MEN).
func stat(h datapack.Henna, name string) int {
	switch name {
	case "STR":
		return h.STR
	case "CON":
		return h.CON
	case "DEX":
		return h.DEX
	case "INT":
		return h.INT
	case "WIT":
		return h.WIT
	case "MEN":
		return h.MEN
	}
	return 0
}

// Wants are the dyes the shop errand buys for the symbols the bot draws next (plan) and how
// many (drawDyes per symbol, less what it carries), each a want of the gear tier bought
// whole, with the adena the purchase leaves for the Symbol Maker as its Keep: the draw
// prices of those symbols and the removals ahead of them. A symbol is planned, in table
// order, only while the adena past the gear tier's floor pays its fee and its dyes at a
// merchant's base price, so a symbol the bot cannot pay in full is not bought for; nor one
// whose dye no merchant sells. Off: none.
func (d *Dyes) Wants() []needs.Want {
	if !d.on() {
		return nil
	}
	m := d.travel()
	if m == nil {
		return nil
	}
	remove, draw := d.plan()
	var fee int64
	for _, h := range remove {
		fee += int64(h.RemovePrice())
	}
	left := int64(d.carried(adenaID)) - d.d.Shop.Floor(needs.TierGear) - fee
	cheapest := m.Cheapest()
	need := make(map[int32]int32)
	var order []int32
	for _, h := range draw {
		price, ok := cheapest[h.DyeID]
		if !ok {
			continue
		}
		have := d.carried(h.DyeID)
		buy := max(need[h.DyeID]+drawDyes-have, 0) - max(need[h.DyeID]-have, 0)
		cost := int64(buy)*int64(price) + int64(h.DrawPrice)
		if cost > left {
			break
		}
		left -= cost
		fee += int64(h.DrawPrice)
		if need[h.DyeID] == 0 {
			order = append(order, h.DyeID)
		}
		need[h.DyeID] += drawDyes
	}
	var out []needs.Want
	for _, id := range order {
		if n := need[id] - d.carried(id); n > 0 {
			out = append(out, needs.Want{Row: needs.Row{Item: id, Count: n}, Tier: needs.TierGear, Whole: true, Keep: fee})
		}
	}
	return out
}

// PlannedDye reports whether template id is the dye of a symbol the bot draws next (plan):
// the shop's keep set holds it until it is drawn (shop.Hooks.PlannedDye). A template that
// is no dye never is, and asks no plan: the plan's budget reads the gear floor, whose
// valuables deposit fees ask the keep set of every carried item, so asking the plan for
// each of them recursed without end and overflowed the stack (a merchant with valuables
// and a free dye slot; a dye is never a valuable). Off: false.
func (d *Dyes) PlannedDye(id int32) bool {
	if !d.on() {
		return false
	}
	if m := d.travel(); m == nil || !m.Dyes()[id] {
		return false
	}
	_, draw := d.plan()
	return slices.ContainsFunc(draw, func(h datapack.Henna) bool { return h.DyeID == id })
}
