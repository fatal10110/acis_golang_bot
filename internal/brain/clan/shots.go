package clan

import (
	"maps"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// clanShots is the clan crafter as a shot source (I2, docs/crafting.md section 7): a shot of a
// grade some crafter of the clan can make now.
type clanShots struct {
	grades []int
	table  map[int32]botclient.ShotItem
}

func (c clanShots) sellsShot(id int32) bool {
	s, ok := c.table[id]
	return ok && !s.Beginner() && slices.Contains(c.grades, int(s.Grade()))
}

// ShotGrades are the crystal grades of the shots a crafter planning with in can make now
// (CrafterEntry.ShotGrades), ascending: a shot recipe in its book within its craft level, with
// the crystals of a craft in its pool (its crafting stock and the clan warehouse as last seen,
// less the board's reservations), the members bringing the ore, or the shots in stock there
// (crafting's Hooks.ShotGrades). It is not gated by the option: the crafter publishes it
// whatever its own persona. Off: none.
func (c *Clan) ShotGrades(in craftplan.Input) []int {
	if c == nil {
		return nil
	}
	pool := maps.Clone(in.Inventory)
	if pool == nil {
		pool = make(map[int32]int64)
	}
	if st := c.clan(); st.Known {
		for _, it := range st.Contents {
			pool[it.TemplateID] += int64(it.Count)
		}
	}
	for item, n := range in.Reserved {
		pool[item] -= n
	}
	table := c.table()
	var out []int
	for _, id := range in.Book {
		r, ok := in.Recipes[id]
		s, shot := table[r.Product.ItemID]
		level := in.CommonLevel
		if r.Dwarven {
			level = in.DwarvenLevel
		}
		if !ok || !shot || s.Beginner() || r.Level > level || slices.Contains(out, int(s.Grade())) {
			continue
		}
		crystals := !slices.ContainsFunc(r.Materials, func(g datapack.Ingredient) bool {
			return botclient.IsCrystal(g.ItemID) && pool[g.ItemID] < int64(g.Count)
		})
		if crystals || pool[r.Product.ItemID] > 0 {
			out = append(out, int(s.Grade()))
		}
	}
	slices.Sort(out)
	return out
}

// shotWants are the shots the member orders from the clan crafter (template to count): each of
// its own shot supplies a clan crafter can make now, up to its trip target less what its open
// orders already ask for. Not capped by the ore it carries: the extra supply hook buys the ore
// for them, and the order is capped by the ore it carries (orders).
func (c *Clan) shotWants() map[int32]int64 {
	st := &c.st
	if st.inShots {
		return nil
	}
	grades := view.MemberShotGrades(c.d.World, c.d.Persona, c.d.Cfg)
	if len(grades) == 0 {
		return nil
	}
	st.inShots = true
	defer func() { st.inShots = false }()
	src := clanShots{grades: grades, table: c.table()}
	open := make(map[int32]int64)
	for _, o := range c.d.Cfg.CraftBoard.Orders(c.d.World.Clan.ID, c.now()) {
		if o.By == botclient.OrderByMember && o.Member == c.d.World.Self.Name {
			open[o.Product] += o.Count
		}
	}
	out := make(map[int32]int64)
	var supplies []supply
	if c.d.Supplies != nil {
		for _, s := range c.d.Supplies() {
			supplies = append(supplies, supply{s.Item, s.Count, s.Extra})
		}
	}
	for _, s := range supplies {
		if s.extra || !src.sellsShot(s.item) {
			continue
		}
		if n := int64(s.count) - open[s.item]; n > 0 {
			out[s.item] = n
		}
	}
	return out
}

type supply struct {
	item, count int32
	extra       bool
}

// ore is the member's extra supply (SupplyPolicy.Extra): the ore its shot orders need
// (botclient.ShotOreSupply).
func (c *Clan) ore(w *botclient.World) map[int32]int32 {
	if !c.MemberActive() {
		return nil
	}
	return botclient.ShotOreSupply(c.d.Cfg.Travel.Recipes(), func(*botclient.World) map[int32]int64 { return c.shotWants() })(w)
}

// orders are the shot orders the member posts at its visit: each wanted shot (shotWants) as many
// as the ore it carries covers, taking each order's ore before sizing the next.
func (c *Clan) orders() map[int32]int64 {
	wants := c.shotWants()
	out := make(map[int32]int64)
	carried := make(map[int32]int64)
	for _, it := range c.d.World.Inventory.Items {
		carried[it.TemplateID] += int64(it.Count)
	}
	for _, shot := range slices.Sorted(maps.Keys(wants)) {
		r, ok := botclient.ShotRecipe(c.d.Cfg.Travel.Recipes(), shot)
		if !ok {
			continue
		}
		n := min(wants[shot], botclient.OreShots(r, carried))
		if n <= 0 {
			continue
		}
		for item, cnt := range botclient.ShotOre(r, n) {
			carried[item] -= cnt
		}
		out[shot] = n
	}
	return out
}
