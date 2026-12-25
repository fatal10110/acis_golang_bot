package botclient

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// ItemDrop is an item an NPC template's DROP categories, or its SPOIL ones
// when spoil is set, give and its expected count a kill (a spoiled kill
// for a spoil).
type ItemDrop struct {
	item  int32
	each  float64
	spoil bool
}

// indexDrops is each NPC template's DROP and SPOIL items with their
// expected count a kill: each category's chance times the item's chance in
// it and its mean quantity, summed over the categories of a kind naming it,
// as indexKillValues weighs them (docs/crafter-market.md section 3). A
// SPOIL category rolls only on a spoiled kill (server item/reward.go
// RollKillReward), so a spoil entry counts for a bot that spoils
// (spoilsKills), by the chance the fight's Spoil casts land (spoilKill,
// applied by huntValue); the rate is RateDropItems' 1 for both kinds. HERB and CURRENCY categories are left out: herbs
// and adena are no wanted item. Templates dropping nothing are left out.
func indexDrops(npcs map[int32]datapack.NPC) map[int32][]ItemDrop {
	out := make(map[int32][]ItemDrop)
	for id, n := range npcs {
		var ds []ItemDrop
		for _, cat := range n.Drops {
			spoil := cat.Kind == datapack.DropKindSpoil
			if cat.Kind != datapack.DropKindDrop && !spoil {
				continue
			}
			for d, chance := range dropChances(cat) {
				each := cat.Chance * chance / 10000 * float64(d.Min+d.Max) / 2
				if each <= 0 {
					continue
				}
				if i := slices.IndexFunc(ds, func(x ItemDrop) bool { return x.item == d.ItemID && x.spoil == spoil }); i >= 0 {
					ds[i].each += each
				} else {
					ds = append(ds, ItemDrop{item: d.ItemID, each: each, spoil: spoil})
				}
			}
		}
		if len(ds) > 0 {
			out[id] = ds
		}
	}
	return out
}

// ScrollSource is a monster a recipe scroll comes from: its template, name
// and level, and the scroll's chance in percent a kill, of a spoiled kill
// when Spoil is set (category chance times drop chance, at RateDropItems 1).
type ScrollSource struct {
	NPC    int32
	Name   string
	Level  int
	Chance float64
	Spoil  bool
}

// indexScrollSources maps each recipe scroll of recipes to the monsters
// whose DROP or SPOIL categories name it, one source per template and
// kind with the chances of its categories summed, the likeliest first, the
// lower level on a tie.
func indexScrollSources(npcs map[int32]datapack.NPC, recipes map[int32]datapack.Recipe) map[int32][]ScrollSource {
	scrolls := make(map[int32]bool)
	for _, r := range recipes {
		if r.ScrollID != 0 {
			scrolls[r.ScrollID] = true
		}
	}
	out := make(map[int32][]ScrollSource)
	for id, n := range npcs {
		for _, cat := range n.Drops {
			spoil := cat.Kind == datapack.DropKindSpoil
			if cat.Kind != datapack.DropKindDrop && !spoil {
				continue
			}
			for d, share := range dropChances(cat) {
				chance := cat.Chance * share / 100
				if !scrolls[d.ItemID] || chance <= 0 {
					continue
				}
				ss := out[d.ItemID]
				if i := slices.IndexFunc(ss, func(x ScrollSource) bool { return x.NPC == id && x.Spoil == spoil }); i >= 0 {
					ss[i].Chance += chance
					continue
				}
				out[d.ItemID] = append(ss, ScrollSource{NPC: id, Name: n.Name, Level: n.Level, Chance: chance, Spoil: spoil})
			}
		}
	}
	kind := func(s ScrollSource) int {
		if s.Spoil {
			return 1
		}
		return 0
	}
	for _, ss := range out {
		slices.SortFunc(ss, func(x, y ScrollSource) int {
			return cmp.Or(cmp.Compare(y.Chance, x.Chance), cmp.Compare(x.Level, y.Level), cmp.Compare(x.NPC, y.NPC), cmp.Compare(kind(x), kind(y)))
		})
	}
	return out
}

// spoilCast is the bot's Spoil skill at its known level (datapack): magic
// its magicLvl, depend its lvlDepend, reuse its reuseDelay; all zero for a
// skill the travel map lacks.
type spoilCast struct {
	magic, depend int
	reuse         time.Duration
}

// spoilsKills reports whether the bot spoils the monsters it fights, and
// its Spoil skill (spoilCast): its kit sweeps (ClassKit.Sweep) and a Spoil
// step of its rotation casts a skill it knows, as the workshop's Dwarven
// Fighter kit does from 10.
func (b *Brain) spoilsKills() (spoilCast, bool) {
	k := b.build().Kit
	if _, known := b.world.Skills[k.Sweep]; k.Sweep == 0 || !known {
		return spoilCast{}, false
	}
	for _, st := range k.Rotation {
		ks, known := b.world.Skills[st.Skill]
		if !st.Spoil || !known {
			continue
		}
		if m := b.cfg.Travel; m != nil {
			sk := m.skills[datapack.SkillRef{ID: st.Skill, Level: ks.Level}]
			return spoilCast{magic: sk.MagicLevel, depend: sk.LevelDepend, reuse: sk.ReuseDelay}, true
		}
		return spoilCast{}, true
	}
	return spoilCast{}, false
}

// spoilKill is the chance a kill of a monster of level mob by a bot of
// level killer ends spoiled when the fight lasts kill seconds: a Spoil step
// casts at the fight's start and, while resisted, again at the skill's
// reuse as long as the monster lives (spoilResisted), so 1 + kill / reuse
// (rounded down) casts each land at spoilLands. One cast for a skill whose
// reuse the travel map lacks.
func spoilKill(c spoilCast, killer, mob int, kill float64) float64 {
	p := spoilLands(c.magic, c.depend, killer, mob)
	casts := 1.0
	if r := c.reuse.Seconds(); r > 0 && kill > 0 {
		casts += math.Floor(kill / r)
	}
	return 1 - math.Pow(1-p, casts)
}

// spoilLands is the chance a Spoil cast of magicLvl magic and lvlDepend
// depend by a bot of level killer lands on a monster of level mob (server
// skill/formulas/rate.go MagicSuccessRate, skill/effect/hooks_status.go):
// the resist is 1 % up to the cast's level (magic, the bot's level for
// none, plus depend) and grows 16.6 % a level past it, to 99 % at most.
func spoilLands(magic, depend, killer, mob int) float64 {
	if magic <= 0 {
		magic = killer
	}
	resist := 100.0
	if d := mob - (magic + depend); d > 0 {
		resist = math.Pow(1.166, float64(d)) * 100
	}
	return 1 - min(resist, 9900)/10000
}

// huntWants maps each item the bot hunts (docs/crafter-market.md section 3)
// to its worth a unit in adena times its weight: a workshop's targets'
// recipe scrolls it neither carries nor stores, each at its target's value
// (craftplan.Target.Value) up to SpotPolicy.RecipeValueMax, and the base
// materials its learned targets' chains still lack against its inventory and
// private warehouse that no merchant sells (huntShortfall, #826) at their
// reference price, all by HuntWeight; and for any preset the open recipe
// project's drop-only ingredients (projectSession.hunt) at their reference
// price by ProjectHuntWeight; and for a bot with a scroll sale route the
// workshops' scroll wants it may hunt (demandWants, DH1: its sale route,
// claims and finds) at their hunt worth on the ledger, the price a buyer
// posted while units are outstanding (Ledger.huntWorth, DH4), by
// DemandSettings.Weight: none before the ledger's first build. An item
// wanted twice counts at its higher worth. Nil for none.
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
		for _, t := range b.huntScrolls() {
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
	if wants := b.demandWants(b.clock.Now()); len(wants) > 0 {
		l, w := b.cfg.Market.Ledger(), b.demandSettings().Weight
		for id := range wants {
			add(id, float64(l.HuntWorth(id))*w)
		}
	}
	return want
}

// huntScrolls are a workshop's targets whose recipe scroll it hunts: not
// learned, the scroll neither carried nor in its private warehouse.
func (b *Brain) huntScrolls() []craftplan.Target {
	held := make(map[int32]bool)
	for _, r := range b.wh.private.Contents {
		held[r.TemplateID] = true
	}
	var out []craftplan.Target
	for _, t := range craftplan.Targets(b.workshopInput(nil, nil), b.workshopGear()) {
		if t.Learned || held[t.Scroll] {
			continue
		}
		if _, ok := b.world.Inventory.ByTemplate(t.Scroll); ok {
			continue
		}
		out = append(out, t)
	}
	return out
}

// huntTargetsEvery is how often the published hunt targets are computed
// again (huntTargets): huntWants plans the workshop's targets, too heavy for
// every status publish, and the organizer reads them only to seat the
// workshop.
const huntTargetsEvery = 30 * time.Second

// huntTargets is the published hunt targets' cache (huntTargets): ids
// computed at at, at zero before the first.
type huntTargets struct {
	at  time.Time
	ids []int32
}

// huntTargets are a workshop's hunt targets (Status.HuntTargets, #1019): the
// templates huntWants holds, sorted, computed again once huntTargetsEvery
// passed since the last; and whether it spoils the monsters it fights
// (spoilsKills). Nil and false for a bot that plays no workshop.
func (b *Brain) huntTargets(now time.Time) ([]int32, bool) {
	if !b.workshops() {
		return nil, false
	}
	c := &b.ws.targets
	if c.at.IsZero() || now.Sub(c.at) >= huntTargetsEvery {
		// A new slice: the snapshot holding the old one is immutable.
		c.at, c.ids = now, slices.Sorted(maps.Keys(b.huntWants()))
	}
	_, spoils := b.spoilsKills()
	return c.ids, spoils
}

// spotItems are the templates the monsters of spot i drop and those they
// yield to a spoil (TravelMap.drops), each sorted, in new slices
// (Status.SpotDrops, #1019); nil without a travel map.
func (b *Brain) spotItems(i int) (drops, spoils []int32) {
	m := b.cfg.Travel
	if m == nil {
		return nil, nil
	}
	for _, mob := range b.cfg.Spots.spots[i].Monsters {
		for _, d := range m.drops[mob.NPCID] {
			if d.spoil {
				spoils = append(spoils, d.item)
			} else {
				drops = append(drops, d.item)
			}
		}
	}
	slices.Sort(drops)
	slices.Sort(spoils)
	return slices.Compact(drops), slices.Compact(spoils)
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

// huntValues is the spot value of each of cands, by spot index
// (docs/strategy.md Design section 11, docs/crafter-market.md section 3):
// the adena an hour the bot earns there, by HuntWeight (#980), plus the
// worth an hour of the items it hunts there (#788). The adena are each
// monster's worth a kill (spotWorth: its DROP and CURRENCY categories,
// killValues, and for a bot that spoils, spoilsKills, its SPOIL ones,
// spoilValues, by the chance the fight's Spoil casts land, spoilKill), cut
// by dropShare (the server's level penalty cuts both), averaged over the
// spot's monsters by their spawn totals, times the bot's kills an hour
// there (killTime, as earnRate). A wanted item (huntWants) of the DROP
// categories, and of the SPOIL ones for a bot that spoils
// (TravelMap.drops), adds its expected count a kill times what its worth
// is above its sell price by HuntWeight, so it counts at the higher of the
// two, never at both. A spot packFight cannot judge, or worth nothing, has
// no value and is left out: nil when no candidate has one, which leaves
// claimSpot's order the walk's alone. The candidates already fit
// (spotFitsBand), so the value never picks a spot the model rejects.
func (b *Brain) huntValues(cands []spotCand) map[int]float64 {
	return b.huntValuesBy(cands, b.killTime)
}

// huntValuesBy is huntValues with kill the kill time of a spot (killTime
// alone, crewKill for a workshop leading its party, claimHunt).
func (b *Brain) huntValuesBy(cands []spotCand, kill func(*datapack.Spot) (float64, bool)) map[int]float64 {
	if len(cands) == 0 || b.cfg.Travel == nil {
		return nil
	}
	want := b.huntWants()
	if len(want) == 0 && b.persona.Spots.HuntWeight <= 0 {
		return nil
	}
	var out map[int]float64
	share := b.shareLevel()
	for _, c := range cands {
		if v := b.huntValueBy(c.i, want, kill, share); v > 0 {
			if out == nil {
				out = make(map[int]float64)
			}
			out[c.i] = v
		}
	}
	return out
}

// huntValue is spot i's value for want (huntValues). A spoil's worth waits
// for the kill time (spoilKill), which is judged only for a spot worth
// anything a kill.
func (b *Brain) huntValue(i int, want map[int32]float64) float64 {
	return b.huntValueBy(i, want, b.killTime, b.shareLevel())
}

// huntValueBy is huntValue with kill the kill time of a spot and share the
// drop share's level (shareLevel), judged once a pick (huntValuesBy).
func (b *Brain) huntValueBy(i int, want map[int32]float64, kill func(*datapack.Spot) (float64, bool), share int) float64 {
	s, m := &b.cfg.Spots.spots[i], b.cfg.Travel
	level, hw := int(b.world.Self.Level), max(b.persona.Spots.HuntWeight, 0)
	cast, spoils := b.spoilsKills()
	w := b.spotWorthAt(i, share)
	if w.n == 0 {
		return 0
	}
	v := hw * w.drop
	var sp []mobWorth
	if spoils && hw > 0 {
		for _, x := range w.spoil {
			sp = append(sp, mobWorth{level: x.level, v: hw * x.v})
		}
	}
	if len(want) > 0 {
		for _, mob := range s.Monsters {
			c := float64(mob.Count) / w.n * dropShare(share, mob.Level)
			for _, d := range m.drops[mob.NPCID] {
				x := want[d.item] - hw*sellValue(d.item, m.prices)
				switch {
				case x <= 0:
				case !d.spoil:
					v += c * d.each * x
				case spoils:
					sp = append(sp, mobWorth{level: mob.Level, v: c * d.each * x})
				}
			}
		}
	}
	if v <= 0 && len(sp) == 0 {
		return 0
	}
	t, ok := kill(s)
	if !ok {
		return 0
	}
	for _, x := range sp {
		v += x.v * spoilKill(cast, level, x.level, t)
	}
	if v <= 0 {
		return 0
	}
	return v * 3600 / t
}
