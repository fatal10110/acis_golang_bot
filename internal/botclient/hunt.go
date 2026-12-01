package botclient

import (
	"maps"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// itemDrop is an item an NPC template's DROP categories give and its
// expected count a kill.
type itemDrop struct {
	item int32
	each float64
}

// indexDrops is each NPC template's DROP items with their expected count a
// kill: each category's chance times the item's chance in it and its mean
// quantity, summed over the categories naming it, as indexKillValues weighs
// them (docs/crafter-market.md section 3). SPOIL, HERB and CURRENCY
// categories are left out: a kill alone does not take a spoil, and herbs
// and adena are no wanted item. Templates dropping nothing are left out.
func indexDrops(npcs map[int32]datapack.NPC) map[int32][]itemDrop {
	out := make(map[int32][]itemDrop)
	for id, n := range npcs {
		var ds []itemDrop
		for _, cat := range n.Drops {
			if cat.Kind != datapack.DropKindDrop {
				continue
			}
			for _, d := range cat.Drops {
				each := cat.Chance * d.Chance / 10000 * float64(d.Min+d.Max) / 2
				if each <= 0 {
					continue
				}
				if i := slices.IndexFunc(ds, func(x itemDrop) bool { return x.item == d.ItemID }); i >= 0 {
					ds[i].each += each
				} else {
					ds = append(ds, itemDrop{item: d.ItemID, each: each})
				}
			}
		}
		if len(ds) > 0 {
			out[id] = ds
		}
	}
	return out
}

// huntWants maps each item the bot hunts (docs/crafter-market.md section 3)
// to its worth a unit in adena times its weight: a workshop's targets'
// recipe scrolls it neither carries nor stores, each at its target's value
// (craftplan.Target.Value) up to SpotPolicy.RecipeValueMax, and the base
// materials its learned targets' chains still lack against its inventory and
// private warehouse that no merchant sells (huntShortfall, #826) at their
// reference price, all by HuntWeight; and for any preset the open recipe
// project's drop-only ingredients (projectSession.hunt) at their reference
// price by ProjectHuntWeight. An item wanted twice counts at its higher
// worth. Nil for none.
func (b *Brain) huntWants() map[int32]float64 {
	m, p := b.cfg.Travel, &b.persona.Spots
	if m == nil {
		return nil
	}
	var want map[int32]float64
	add := func(id int32, v float64) {
		if id == 0 || id == adenaID || v <= 0 {
			return
		}
		if want == nil {
			want = make(map[int32]float64)
		}
		want[id] = max(want[id], v)
	}
	if b.workshops() && p.HuntWeight > 0 {
		held := make(map[int32]bool)
		for _, r := range b.wh.private.Contents {
			held[r.TemplateID] = true
		}
		in := b.workshopInput(nil, nil)
		for _, t := range craftplan.Targets(in, b.workshopGear()) {
			if t.Learned || held[t.Scroll] {
				continue
			}
			if _, ok := b.world.Inventory.ByTemplate(t.Scroll); ok {
				continue
			}
			add(t.Scroll, float64(b.recipeWorth(t))*p.HuntWeight)
		}
		for id := range b.huntShortfall() {
			if _, sold := m.cheapest[id]; !sold {
				add(id, float64(m.prices[id])*p.HuntWeight)
			}
		}
	}
	if p.ProjectHuntWeight > 0 {
		for id := range b.proj.hunt {
			add(id, float64(m.prices[id])*p.ProjectHuntWeight)
		}
	}
	return want
}

// huntLacks is the hunt's shortfall cache (huntShortfall): lacks computed
// for the book and craft levels key and the crafting stock carried and
// stored, built once lacks is set.
type huntLacks struct {
	key             workshopKey
	carried, stored map[int32]int64
	lacks           map[int32]bool
}

// huntShortfall is the set of base materials (adena aside) the bot's learned
// targets' chains lack against its crafting stock (craftStock) and its
// private warehouse's craft items: each target's craftplan.Shortfall of one
// craft, planned alone from the whole stock as the keep hook plans it
// (workshopKeep), so a material held in full is not hunted (#826), nor one
// of a shot lacking its crystal (shotWithoutCrystal). It is
// computed again only when the book, a craft level or that stock changed,
// not on every spot pick.
func (b *Brain) huntShortfall() map[int32]bool {
	c, m, book := &b.ws.hunt, b.cfg.Travel, &b.world.Recipes
	key := workshopKey{
		dwarven: len(book.Dwarven), common: len(book.Common),
		dwarvenLevel: b.world.Skills[skillCreateItem].Level, commonLevel: b.world.Skills[skillCommonCraft].Level,
	}
	carried := b.craftStock()
	stored := make(map[int32]int64)
	for _, r := range b.wh.private.Contents {
		if m.craftItems[r.TemplateID] {
			stored[r.TemplateID] += int64(r.Count)
		}
	}
	if c.lacks != nil && c.key == key && maps.Equal(c.carried, carried) && maps.Equal(c.stored, stored) {
		return c.lacks
	}
	lacks := make(map[int32]bool)
	in := b.workshopInput(carried, stored)
	for _, t := range craftplan.Targets(in, b.workshopGear()) {
		if !t.Learned {
			continue
		}
		need, ok := craftplan.Shortfall(in, craftplan.DefaultConfig(), t.Recipe, 1)
		if !ok || b.shotWithoutCrystal(t.Product, need.Lacks) {
			continue
		}
		for _, g := range need.Lacks {
			if g.ItemID != adenaID {
				lacks[g.ItemID] = true
			}
		}
	}
	*c = huntLacks{key: key, carried: carried, stored: stored, lacks: lacks}
	return lacks
}

// huntValues is the hunt value of each of cands, by spot index
// (docs/crafter-market.md section 3): for every monster of the spot and
// every wanted item (huntWants) of its DROP categories (TravelMap.drops),
// its expected count a kill cut by dropShare, times the item's weighted
// worth, averaged over the spot's monsters by their spawn totals, times the
// bot's kills an hour there (killTime, as earnRate). A spot packFight
// cannot judge, or that drops no wanted item, has none and is left out:
// nil when no candidate has one, which leaves claimSpot's order the walk's
// alone. The candidates already fit (spotFitsBand), so the hunt never picks
// a spot the model rejects.
func (b *Brain) huntValues(cands []spotCand) map[int]float64 {
	if len(cands) == 0 {
		return nil
	}
	want := b.huntWants()
	if len(want) == 0 {
		return nil
	}
	var out map[int]float64
	for _, c := range cands {
		if v := b.huntValue(&b.cfg.Spots.spots[c.i], want); v > 0 {
			if out == nil {
				out = make(map[int]float64)
			}
			out[c.i] = v
		}
	}
	return out
}

// huntValue is s's hunt value for want (huntValues).
func (b *Brain) huntValue(s *datapack.Spot, want map[int32]float64) float64 {
	drops, level := b.cfg.Travel.drops, int(b.world.Self.Level)
	var n, v float64
	for _, mob := range s.Monsters {
		c := float64(mob.Count)
		n += c
		share := dropShare(level, mob.Level)
		for _, d := range drops[mob.NPCID] {
			v += c * d.each * share * want[d.item]
		}
	}
	if v <= 0 || n == 0 {
		return 0
	}
	kill, ok := b.killTime(s)
	if !ok {
		return 0
	}
	return v / n * 3600 / kill
}
