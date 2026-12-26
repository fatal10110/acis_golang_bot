package market

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	// workshopBuysGap is how often a workshop plans its own market buys again
	// (planWorkshopWants): the plan runs the targets and up to workshopCrafts shortfalls,
	// too dear for every tick.
	workshopBuysGap = time.Minute
	// workshopCrafts is how many of the best targets one town spell stocks: a copy of
	// botclient's.
	workshopCrafts = 3
)

// workshopBuys are a workshop's own buys (the workshop tier, D54), planned at
// planWorkshopWants: lacks are its crafts' shortfall the market errand buys, ore its shot
// crafts' shortfall a spawned merchant sells and that of a gear craft which lacks nothing else
// (#1574), which the shop errand buys (WorkshopOre), and carriedAt what it carried of each then;
// scrolls its recipe targets' scrolls. The market owns it where the present brain keeps it in the workshop's state
// (b.ws.buys: the pairs table's "market | workshop workshopCycle.buys"), so the
// workshop, above, reads it through the market's exports. The brain's goroutine owns it.
type workshopBuys struct {
	next      time.Time
	lacks     []datapack.Ingredient
	ore       []datapack.Ingredient
	carriedAt map[int32]int32
	scrolls   []needs.Want
}

// planWorkshopWants plans a workshop's own market buys at now, once per workshopBuysGap
// (docs/crafter-market.md section 4): the base materials the best workshopCrafts learned
// targets (craftplan.Targets on the board's demand, the workshop's gear) lack from what
// it carries and stores, each chain checked against the stock the ones before it leave, the
// chains that lack only what a spawned merchant sells first (readyFirst), those materials the
// shop errand's (ore); beside those, one craft of each learned shot target (view.WorkshopShot)
// whose crystal the stock holds, its ore a spawned merchant sells for the shop errand (ore), so
// no ore is bought for a crystal the workshop lacks and no crystal is bought for a shot; and
// the scroll of each target not learned that it neither carries nor stores and whose
// book page has room, at most at the target's capped value (recipeWorth). Nothing before
// the private warehouse was looked at.
func (m *Market) planWorkshopWants(now time.Time) {
	c := &m.buys
	t := m.travel()
	if t == nil || !view.Workshops(m.d.Persona, t) || now.Before(c.next) {
		return
	}
	*c = workshopBuys{next: now.Add(workshopBuysGap)}
	st := m.d.Warehouse.Private()
	if !st.Known {
		return
	}
	w := m.d.World
	carried := view.CraftStock(w, m.d.Persona, t)
	stock := make(map[int32]int64)
	for _, r := range st.Contents {
		stock[r.TemplateID] += int64(r.Count)
	}
	in := view.WorkshopInput(w, m.d.Persona, t, carried, stock)
	left := in
	left.Inventory, left.Stock = maps.Clone(carried), maps.Clone(stock)
	lacks, ore := make(map[int32]int32), make(map[int32]int32)
	planned := make(map[bool]int) // scrolls planned per book page, by dwarven
	crafts := 0
	for _, tg := range m.readyFirst(in, craftplan.Targets(in, m.workshopGear())) {
		if !tg.Learned {
			if sw := m.scrollWant(tg, stock, planned); sw.Count > 0 && !slices.ContainsFunc(c.scrolls, func(o needs.Want) bool { return o.Item == sw.Item }) {
				c.scrolls = append(c.scrolls, sw)
				planned[t.Recipes()[tg.Recipe].Dwarven]++
			}
			continue
		}
		shot := view.WorkshopShot(t, tg.Product)
		if crafts == workshopCrafts && !shot {
			continue
		}
		need, ok := craftplan.Shortfall(left, craftConfig(), tg.Recipe, 1)
		if !ok || need.Exhausted || view.ShotWithoutCrystal(t, tg.Product, need.Lacks) {
			continue
		}
		if !shot {
			crafts++
		}
		// A shot's merchant-sold ore is the shop errand's at once; a gear target's only when its
		// chain waits for nothing else and the craft step would make it (view.SoldChain), so no
		// Gemstone is bought for a piece whose parts the workshop does not hold or whose craft
		// is never made. Decided before the takes leave the stock.
		toShop := shot || view.SoldChain(t, left, craftConfig(), tg.Recipe, need)
		for _, g := range need.Takes {
			id, n := g.ItemID, int64(g.Count)
			from := min(n, left.Inventory[id])
			left.Inventory[id] -= from
			left.Stock[id] = max(0, left.Stock[id]-(n-from))
		}
		for _, g := range need.Lacks {
			switch {
			case g.ItemID == adenaID:
			case toShop && t.SpawnedSold()[g.ItemID]:
				ore[g.ItemID] += g.Count
			default:
				lacks[g.ItemID] += g.Count
			}
		}
	}
	c.carriedAt = make(map[int32]int32, len(lacks)+len(ore))
	for _, id := range slices.Sorted(maps.Keys(lacks)) {
		c.lacks = append(c.lacks, datapack.Ingredient{ItemID: id, Count: lacks[id]})
		c.carriedAt[id] = m.carried(id)
	}
	for _, id := range slices.Sorted(maps.Keys(ore)) {
		c.ore = append(c.ore, datapack.Ingredient{ItemID: id, Count: ore[id]})
		c.carriedAt[id] = m.carried(id)
	}
}

// readyFirst is targets with the learned gear targets whose chain waits for a purchase and
// nothing else (view.SoldChain) from the stock in, ahead of the rest, each group in its order:
// the best workshopCrafts learned targets plan buys, and a chain that waits for nothing but a
// purchase must not stand behind dearer ones whose parts the workshop does not hold (Mithril
// Boots at the 14th of the 23 C-grade armor recipes, #1574). A chain that lacks nothing needs
// no purchase and keeps its place by value. A shot's target stays where it is: its ore is
// bought past the count.
func (m *Market) readyFirst(in craftplan.Input, targets []craftplan.Target) []craftplan.Target {
	t := m.travel()
	ready := func(tg craftplan.Target) bool {
		if !tg.Learned || view.WorkshopShot(t, tg.Product) {
			return false
		}
		need, ok := craftplan.Shortfall(in, craftConfig(), tg.Recipe, 1)
		return ok && !need.Exhausted && view.SoldChain(t, in, craftConfig(), tg.Recipe, need)
	}
	var first, rest []craftplan.Target
	for _, tg := range targets {
		if ready(tg) {
			first = append(first, tg)
		} else {
			rest = append(rest, tg)
		}
	}
	return append(first, rest...)
}

// scrollWant is the market want of recipe target t's scroll, its count 0 when the
// workshop carries or stores it, its book page has no room left past the recipes on it
// and the scrolls already planned for it (planned, by dwarven page), or the target's
// capped value is none.
func (m *Market) scrollWant(t craftplan.Target, stock map[int32]int64, planned map[bool]int) needs.Want {
	most := m.recipeWorth(t)
	if most <= 0 || t.Scroll == 0 || stock[t.Scroll] > 0 {
		return needs.Want{}
	}
	if _, ok := m.d.World.Inventory.ByTemplate(t.Scroll); ok {
		return needs.Want{}
	}
	dwarven, common := view.BookRoom(m.d.World)
	book := &m.d.World.Recipes
	if r := m.travel().Recipes()[t.Recipe]; r.Dwarven && len(book.Dwarven)+planned[true] >= int(dwarven) || !r.Dwarven && len(book.Common)+planned[false] >= int(common) {
		return needs.Want{}
	}
	return needs.Want{Row: needs.Row{Item: t.Scroll, Count: 1}, Tier: needs.TierWorkshop, Most: most}
}

// recipeWorth is the planner's capped value of recipe target t's scroll: the target's
// value (craftplan.Target.Value) up to SpotPolicy.RecipeValueMax.
func (m *Market) recipeWorth(t craftplan.Target) int64 {
	return min(t.Value, m.d.Persona.Spots.RecipeValueMax)
}

// WorkshopOre are the shop errand's workshop tier rows (planWorkshopWants): the shot
// crafts' ore and the last materials of a gear craft that a spawned merchant sells, each less
// what the bot carries of it over what it carried then. The merchant's base price bounds what a row costs; the workshop's own
// adena above the tier's floor pays, never the clan's (D19). Off: none.
func (m *Market) WorkshopOre() []needs.Row {
	if !m.on() {
		return nil
	}
	c := &m.buys
	var out []needs.Row
	for _, g := range c.ore {
		if n := g.Count - max(m.carried(g.ItemID)-c.carriedAt[g.ItemID], 0); n > 0 {
			out = append(out, needs.Row{Item: g.ItemID, Count: n})
		}
	}
	return out
}

// workshopWants are the workshop tier's wants (planWorkshopWants): each lack less what
// the bot carries of it over what it carried then, and the recipe scrolls it still does
// not carry.
func (m *Market) workshopWants() []needs.Want {
	c := &m.buys
	var out []needs.Want
	for _, g := range c.lacks {
		if n := g.Count - max(m.carried(g.ItemID)-c.carriedAt[g.ItemID], 0); n > 0 {
			out = append(out, needs.Want{Row: needs.Row{Item: g.ItemID, Count: n}, Tier: needs.TierWorkshop})
		}
	}
	for _, w := range c.scrolls {
		if _, ok := m.d.World.Inventory.ByTemplate(w.Item); !ok {
			out = append(out, w)
		}
	}
	return out
}

// WorkshopWants are the workshop tier's wants the market errand buys: the workshop's
// lacks and its recipe scrolls, as the visit counts them. Off: none.
func (m *Market) WorkshopWants() []needs.Want {
	if !m.on() {
		return nil
	}
	return m.workshopWants()
}

// recipeBook is every recipe id of the datapack, ascending, built once.
func (m *Market) recipeBook() []int32 {
	if m.recipes == nil {
		m.recipes = slices.Sorted(maps.Keys(m.travel().Recipes()))
	}
	return m.recipes
}
