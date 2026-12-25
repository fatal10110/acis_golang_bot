package market

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// marketWants are what a store visit looks for, in budget order: the supplies tier, each
// trip target of the use meter (supplies) carried under SupplyPolicy.Refill percent, up
// to the target, wherever it is sold, then the CP stock's difference (cpShort) as one
// want of CP Potions a Greater one counts pvp.CPUnits of (storeUnits), then the cubic
// summons' Crystal: D no spawned merchant sells (cubicWants); then the workshop tier (a
// workshop's own buys, workshopWants), the project tier (the open recipe project's base
// materials no spawned merchant sells, projectLacks, at most at their reference price),
// the gear tier, the gear goal's pieces (the gear's Goal), of a piece made at an
// exchange list its store-bought ingredients (exchangeStoreWants); then the chain tier,
// the workshop chain's base materials no spawned merchant sells (chainLacks), bought at
// most at their reference price (offers).
func (m *Market) marketWants() []needs.Want {
	var out []needs.Want
	for _, s := range m.d.Meter.Supplies() {
		if have := m.carried(s.Item); m.d.Meter.Refills(have, s.Count) {
			out = append(out, needs.Want{Row: needs.Row{Item: s.Item, Count: s.Count - have}, Tier: needs.TierSupplies})
		}
	}
	if n := m.d.Pvp.CPShort(); n > 0 {
		out = append(out, needs.Want{Row: needs.Row{Item: itemCPPotion, Count: n}, Tier: needs.TierSupplies})
	}
	for _, r := range m.d.Shop.CubicWants() {
		out = append(out, needs.Want{Row: r, Tier: needs.TierSupplies})
	}
	out = append(out, m.workshopWants()...)
	for _, r := range m.projectLacks(false) {
		out = append(out, needs.Want{Row: r, Tier: needs.TierProject})
	}
	goal, _ := m.d.Gear.Goal()
	for _, id := range goal {
		if m.d.Multisell.Via(id) {
			// Made at an exchange list: its gear no spawned merchant sells and its missing
			// crystals from a store, once the adena past the gear floor pays the rest too
			// (the exchange's wants buy the merchants' gear after).
			o, _ := m.d.Multisell.OfferFor(id)
			if o.FromStores() && o.Spend <= int64(m.carried(adenaID))-m.d.Shop.Floor(needs.TierGear) {
				out = append(out, exchangeStoreWants(&o)...)
			}
			continue
		}
		out = append(out, needs.Want{Row: needs.Row{Item: id, Count: 1}, Tier: needs.TierGear})
	}
	for _, r := range m.chainLacks(false) {
		out = append(out, needs.Want{Row: r, Tier: needs.TierChain})
	}
	return out
}

// exchangeStoreWants are the gear tier's store wants of offer o: its gear no spawned
// merchant sells, a want a template, and its missing crystals (the present
// exchangeStoreWants, which the exchange's port did not take: the market is its only
// caller).
func exchangeStoreWants(o *multisell.Offer) []needs.Want {
	var out []needs.Want
	for _, g := range o.Store {
		if i := slices.IndexFunc(out, func(w needs.Want) bool { return w.Item == g }); i >= 0 {
			out[i].Count++
			continue
		}
		out = append(out, needs.Want{Row: needs.Row{Item: g, Count: 1}, Tier: needs.TierGear})
	}
	crystals := [2]int32{botclient.CrystalD, botclient.CrystalC}
	for i, n := range o.Short {
		if n > 0 {
			out = append(out, needs.Want{Row: needs.Row{Item: crystals[i], Count: int32(min(n, math.MaxInt32))}, Tier: needs.TierGear})
		}
	}
	return out
}

// marketCap is the most the bot pays for one of item, listed at reference price ref
// (else the travel map's): MaxOverReference percent of the reference price, and never
// more than a spawned merchant's base price for it. ok is false when neither price is
// known.
func (m *Market) marketCap(item, ref int32) (int64, bool) {
	t := m.travel()
	if ref <= 0 {
		ref = t.Prices()[item]
	}
	limit, ok := int64(-1), false
	if ref > 0 {
		limit, ok = int64(ref)*int64(m.policy().MaxOverReference)/100, true
	}
	if p, sold := t.Cheapest()[item]; sold && t.SpawnedSold()[item] && (!ok || int64(p) < limit) {
		limit, ok = int64(p), true
	}
	return limit, ok
}

// offerCap is the most want w pays for one of template id, listed at reference price
// ref (else the travel map's): its own most when set (a workshop recipe scroll); for the
// chain, workshop and project tiers the price cap (marketCap) and at most the reference
// price, never MaxOverReference past it (D57 Q3); else the price cap. ok is false when
// no cap is known.
func (m *Market) offerCap(w needs.Want, id, ref int32) (int64, bool) {
	switch {
	case w.Most > 0:
		return w.Most, true
	case w.Tier == needs.TierChain || w.Tier == needs.TierWorkshop || w.Tier == needs.TierProject:
		limit, ok := m.marketCap(id, ref)
		if ref <= 0 {
			ref = m.travel().Prices()[id]
		}
		return min(limit, int64(ref)), ok && ref > 0
	}
	return m.marketCap(id, ref)
}

// marketRows is the purchase from store window l, the budget spent tier by tier above
// each tier's floor (docs/items.md section 5): per wanted item, its rows at or under the
// price cap, cheapest per unit first (offers), each at its listed price exactly (the
// server refuses the whole purchase otherwise), as many as the row lists, the want
// needs (a row worth more units than the want still needs is passed over: the CP stock
// is never overfilled) and the adena allows, the project tier's rows together at most
// its share of the adena past its floor when it starts (projectShare); of the gear, one
// piece per slot, and a piece of the planned set (the gear's Goal) only with the rest of
// the set still paid at its price (PieceSpend), but for a piece of the slot the open
// project's product fills (unsaved). A package store sells only its whole list: nothing
// is bought from one.
func (m *Market) marketRows(l botclient.PrivateStoreListSell) []botwire.StoreRow {
	if l.Packaged {
		return nil
	}
	_, set := m.d.Gear.Goal()
	saved := m.unsaved(set) // the set's pieces the rest reserve holds
	var spent int64
	share := int64(-1) // the project tier's adena left, set at its first row
	var rows []botwire.StoreRow
	var got []int32 // the templates rows buy
	var bought [botclient.SlotCount]bool
	for _, w := range m.marketWants() {
		t, slot := w.Tier, botclient.SlotNone
		if g, ok := m.travel().Gear()[w.Item]; ok {
			if slot = botclient.SlotOf(g.Part()); bought[slot] {
				continue
			}
			t = max(t, needs.TierGear)
		}
		var rest int64 // the planned set's pieces still to buy after this one
		if slices.Contains(set, w.Item) {
			for _, id := range saved {
				if id != w.Item && !slices.Contains(got, id) {
					p, _ := m.d.Gear.PieceSpend(id)
					rest += p
				}
			}
		}
		need := int64(w.Count)
		for _, it := range m.offers(l, w) {
			u := int64(storeUnits(w.Item, it.TemplateID))
			n := min(need/u, int64(it.Count))
			if it.Price > 0 {
				n = min(n, (int64(l.BuyerAdena)-spent-m.d.Shop.Floor(t)-rest)/int64(it.Price))
				if w.Tier == needs.TierProject {
					if share < 0 {
						share = m.projectShare(int64(l.BuyerAdena) - spent - m.d.Shop.Floor(needs.TierProject))
					}
					n = min(n, share/int64(it.Price))
				}
			}
			if n < 1 {
				// A later row may still fit: a CP Potion where a Greater one is worth more
				// than the want needs or costs more than the adena left.
				continue
			}
			if w.Tier == needs.TierProject {
				share -= n * int64(it.Price)
			}
			bought[slot] = true
			spent += n * int64(it.Price)
			need -= n * u
			rows = append(rows, botwire.StoreRow{Object: it.ObjectID, Count: int32(n), Price: it.Price})
			got = append(got, w.Item)
			if len(rows) == maxRows {
				return rows
			}
			if need == 0 {
				break
			}
		}
	}
	return rows
}

// offers are the rows of window l listing a template that counts toward want w's item
// (storeUnits) at or under the want's price cap for it (offerCap), cheapest per unit
// first, and of an equal price per unit the one worth more units first: for the CP want,
// cheapest per CP, Greater first.
func (m *Market) offers(l botclient.PrivateStoreListSell, w needs.Want) []botclient.StoreItem {
	item := w.Item
	var out []botclient.StoreItem
	for _, it := range l.Items {
		if storeUnits(item, it.TemplateID) == 0 || it.Count < 1 || it.Price < 0 {
			continue
		}
		if limit, ok := m.offerCap(w, it.TemplateID, it.ReferencePrice); ok && int64(it.Price) <= limit {
			out = append(out, it)
		}
	}
	slices.SortStableFunc(out, func(x, y botclient.StoreItem) int {
		ux, uy := int64(storeUnits(item, x.TemplateID)), int64(storeUnits(item, y.TemplateID))
		return cmp.Or(cmp.Compare(int64(x.Price)*uy, int64(y.Price)*ux), cmp.Compare(uy, ux))
	})
	return out
}

// storeUnits is how many of want item one of template id counts for: 1 for item itself;
// for the CP want (itemCPPotion) a Greater CP Potion counts pvp.CPUnits; 0 for any
// other template.
func storeUnits(item, id int32) int32 {
	if id == item {
		return 1
	}
	if item == itemCPPotion {
		return pvp.CPUnits(id)
	}
	return 0
}

// refreshLootWants rebuilds the set the loot reads (LootWants) at now: the board's wants the
// bot hunts (DemandWants) and, for a workshop, the wants it last published (wantPieces), which
// the demand tick calls once per demandCheck. Nothing wanted leaves no set.
func (m *Market) refreshLootWants(now time.Time) {
	d := &m.hunt
	d.lootWants = nil
	add := func(item int32) {
		if item == 0 || item == adenaID {
			return
		}
		if d.lootWants == nil {
			d.lootWants = make(map[int32]bool)
		}
		d.lootWants[item] = true
	}
	for item := range m.DemandWants(now) {
		add(item)
	}
	if m.workshops() {
		for _, w := range d.pubSent {
			add(w.Item())
		}
	}
}

// LootWants reports whether the loot takes template id before the rest of a corpse: an item
// the board asks for that the bot hunts, or one a workshop asks for (the loot's
// Hooks.DemandWants, #1555). It reads the set the demand tick refreshed, at most demandCheck
// old: one map lookup, as the loot asks it for every queued item. Off, or with no market board:
// false.
func (m *Market) LootWants(id int32) bool {
	return m.on() && m.registry() != nil && m.hunt.lootWants[id]
}
