package spots

import (
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// spoilCast is the bot's Spoil skill at its known level (datapack): magic its
// magicLvl, depend its lvlDepend, reuse its reuseDelay; all zero for a skill
// the travel map lacks.
type spoilCast struct {
	magic, depend int
	reuse         time.Duration
}

// spoilsKills reports whether the bot spoils the monsters it fights, and its
// Spoil skill (spoilCast): its kit sweeps (ClassKit.Sweep) and a Spoil step of
// its rotation casts a skill it knows, as the workshop's Dwarven Fighter kit
// does from 10.
func (s *Spots) spoilsKills() (spoilCast, bool) {
	k := s.built().Kit
	if _, known := s.w.Skills[k.Sweep]; k.Sweep == 0 || !known {
		return spoilCast{}, false
	}
	for _, st := range k.Rotation {
		ks, known := s.w.Skills[st.Skill]
		if !st.Spoil || !known {
			continue
		}
		if m := s.travel(); m != nil {
			sk := m.Skills()[datapack.SkillRef{ID: st.Skill, Level: ks.Level}]
			return spoilCast{magic: sk.MagicLevel, depend: sk.LevelDepend, reuse: sk.ReuseDelay}, true
		}
		return spoilCast{}, true
	}
	return spoilCast{}, false
}

// spoilKill is the chance a kill of a monster of level mob by a bot of level
// killer ends spoiled when the fight lasts kill seconds: a Spoil step casts at
// the fight's start and, while resisted, again at the skill's reuse as long as
// the monster lives (spoilResisted), so 1 + kill / reuse (rounded down) casts
// each land at spoilLands. One cast for a skill whose reuse the travel map
// lacks.
func spoilKill(c spoilCast, killer, mob int, kill float64) float64 {
	p := spoilLands(c.magic, c.depend, killer, mob)
	casts := 1.0
	if r := c.reuse.Seconds(); r > 0 && kill > 0 {
		casts += math.Floor(kill / r)
	}
	return 1 - math.Pow(1-p, casts)
}

// spoilLands is the chance a Spoil cast of magicLvl magic and lvlDepend depend
// by a bot of level killer lands on a monster of level mob (server
// skill/formulas/rate.go MagicSuccessRate, skill/effect/hooks_status.go): the
// resist is 1 % up to the cast's level (magic, the bot's level for none, plus
// depend) and grows 16.6 % a level past it, to 99 % at most.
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

// workshops reports whether the brain plays the workshop (view.Workshops).
func (s *Spots) workshops() bool { return view.Workshops(s.p, s.travel()) }

// workshopGear is the workshop's candidate products, none without the hook.
func (s *Spots) workshopGear() map[int32]int64 {
	if s.hooks.WorkshopGear == nil {
		return nil
	}
	return s.hooks.WorkshopGear()
}

// stored is the private warehouse's contents, none without the hook.
func (s *Spots) stored() []botclient.WarehouseRow {
	if s.hooks.Stored == nil {
		return nil
	}
	return s.hooks.Stored()
}

// HuntWants maps each item the bot hunts (docs/crafter-market.md section 3) to
// its worth a unit in adena times its weight: a workshop's targets' recipe
// scrolls it neither carries nor stores, each at its target's value
// (craftplan.Target.Value) up to SpotPolicy.RecipeValueMax, and the base
// materials its learned targets' chains still lack against its inventory and
// private warehouse (huntShortfall, #826) that it cannot buy (view.Finds.Hunted:
// no list names one, or only the unspawned Sales Cat's, #1640) at their
// reference price, and the recipe scrolls of the intermediates those chains
// lack (huntChainScrolls, #1593) at their capped value, all by HuntWeight; and for any preset the open recipe
// project's ingredients of the same kind (Hooks.ProjectHunt) at their reference price
// by ProjectHuntWeight; and for a bot with a scroll sale route the workshops'
// scroll wants it may hunt (Hooks.DemandWants, DH1: its sale route, claims and
// finds) at their hunt worth on the ledger, the price a buyer posted while
// units are outstanding (Ledger.HuntWorth, DH4), by DemandSettings.Weight:
// none before the ledger's first build. An item wanted twice counts at its
// higher worth. Nil for none.
//
// A material's want bounds itself: a spot's value takes the units a kill it
// expects times what the worth is above the sell price (HuntValues), so a rare
// drop adds next to nothing, and it admits no spot: a claim of the bot's level
// ranks only the spots that fit it (spotFitsBand).
func (s *Spots) HuntWants(now time.Time) map[int32]float64 {
	if !s.active() {
		return nil
	}
	return s.huntWants(now)
}

func (s *Spots) huntWants(now time.Time) map[int32]float64 {
	m, p := s.travel(), &s.p.Spots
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
	if s.workshops() && p.HuntWeight > 0 {
		for _, t := range slices.Concat(s.huntScrolls(), s.huntChainScrolls()) {
			add(t.Scroll, float64(view.RecipeWorth(s.p, t))*p.HuntWeight)
		}
		for id := range s.huntShortfall() {
			if s.finds.Hunted(m, id) {
				add(id, float64(m.Prices()[id])*p.HuntWeight)
			}
		}
	}
	if p.ProjectHuntWeight > 0 && s.hooks.ProjectHunt != nil {
		for id := range s.hooks.ProjectHunt() {
			add(id, float64(m.Prices()[id])*p.ProjectHuntWeight)
		}
	}
	if s.hooks.DemandWants != nil {
		if wants := s.hooks.DemandWants(now); len(wants) > 0 {
			l, w := s.cfg.Market.Ledger(), view.DemandSettings(s.cfg).Weight
			for id := range wants {
				add(id, float64(l.HuntWorth(id))*w)
			}
		}
	}
	return want
}

// huntScrolls are a workshop's targets whose recipe scroll it hunts: not
// learned, the scroll neither carried nor in its private warehouse.
func (s *Spots) huntScrolls() []craftplan.Target {
	var out []craftplan.Target
	for _, t := range craftplan.Targets(view.WorkshopInput(s.w, s.p, s.travel(), nil, nil), s.workshopGear()) {
		if !t.Learned {
			out = append(out, t)
		}
	}
	return s.unheld(out)
}

// huntTargetsEvery is how often the published hunt targets are computed again
// (HuntTargets): huntWants plans the workshop's targets, too heavy for every
// status publish, and the organizer reads them only to seat the workshop.
const huntTargetsEvery = 30 * time.Second

// targetsCache is the published hunt targets' cache: ids computed at at, at
// zero before the first. The present brain keeps it in the workshop's cycle,
// the only other place it was written; here it is the feature's own state.
type targetsCache struct {
	at  time.Time
	ids []int32
}

// HuntTargets are a workshop's hunt targets (Status.HuntTargets, #1019): the
// templates huntWants holds, sorted, computed again once huntTargetsEvery
// passed since the last; and whether it spoils the monsters it fights
// (spoilsKills). Nil and false for a bot that plays no workshop.
func (s *Spots) HuntTargets(now time.Time) ([]int32, bool) {
	if !s.active() || !s.workshops() {
		return nil, false
	}
	c := &s.targets
	if c.at.IsZero() || now.Sub(c.at) >= huntTargetsEvery {
		// A new slice: the snapshot holding the old one is immutable.
		c.at, c.ids = now, slices.Sorted(maps.Keys(s.huntWants(now)))
	}
	_, spoils := s.spoilsKills()
	return c.ids, spoils
}

// SpotItems are the templates the monsters of spot i drop and those they yield
// to a spoil (TravelMap.Drops), each sorted, in new slices (Status.SpotDrops,
// #1019); nil without a travel map.
func (s *Spots) SpotItems(i int) (drops, spoils []int32) {
	if !s.active() || s.travel() == nil || s.Spot(i) == nil {
		return nil, nil
	}
	for _, mob := range s.spotAt(i).Monsters {
		for _, d := range s.travel().Drops()[mob.NPCID] {
			if d.Spoil() {
				spoils = append(spoils, d.Item())
			} else {
				drops = append(drops, d.Item())
			}
		}
	}
	slices.Sort(drops)
	slices.Sort(spoils)
	return slices.Compact(drops), slices.Compact(spoils)
}

// huntKey is what the shortfall is computed from: the book's pages and the
// craft levels (the workshop's workshopKey).
type huntKey struct {
	book                      uint64
	dwarvenLevel, commonLevel int32
}

// huntLacks is the hunt's shortfall cache (huntShortfall): lacks and chain (the
// intermediates' scroll targets, view.ChainScrolls, held scrolls included)
// computed for the book and craft levels key and the crafting stock carried and
// stored, built once lacks is set.
type huntLacks struct {
	key             huntKey
	carried, stored map[int32]int64
	lacks           map[int32]bool
	chain           []craftplan.Target
}

// huntShortfall is the set of base materials (adena aside) the bot's learned
// targets' chains lack against its crafting stock (view.CraftStock) and its
// private warehouse's craft items: each target's craftplan.Shortfall of one
// craft, planned alone from the whole stock as the keep hook plans it
// (workshopKeep), so a material held in full is not hunted (#826), nor one of
// a shot lacking its crystal (view.ShotWithoutCrystal). It is computed again
// only when the book, a craft level or that stock changed, not on every spot
// pick.
func (s *Spots) huntShortfall() map[int32]bool {
	c, m, book := &s.lacks, s.travel(), &s.w.Recipes
	key := huntKey{
		book:         view.BookSum(book),
		dwarvenLevel: view.CraftLevel(s.w, true), commonLevel: view.CraftLevel(s.w, false),
	}
	carried := view.CraftStock(s.w, s.p, m)
	stored := make(map[int32]int64)
	for _, r := range s.stored() {
		if m.CraftItems()[r.TemplateID] {
			stored[r.TemplateID] += int64(r.Count)
		}
	}
	if c.lacks != nil && c.key == key && maps.Equal(c.carried, carried) && maps.Equal(c.stored, stored) {
		return c.lacks
	}
	lacks := make(map[int32]bool)
	var chain []craftplan.Target
	in := view.WorkshopInput(s.w, s.p, m, carried, stored)
	for _, t := range craftplan.Targets(in, s.workshopGear()) {
		if !t.Learned {
			continue
		}
		need, ok := craftplan.Shortfall(in, craftplan.DefaultConfig(), t.Recipe, 1)
		if !ok || view.ShotWithoutCrystal(m, t.Product, need.Lacks) {
			continue
		}
		chain = append(chain, view.ChainScrolls(in, craftplan.DefaultConfig(), t.Recipe, need)...)
		for _, g := range need.Lacks {
			if g.ItemID != adenaID {
				lacks[g.ItemID] = true
			}
		}
	}
	*c = huntLacks{key: key, carried: carried, stored: stored, lacks: lacks, chain: chain}
	return lacks
}

// HuntValues is the spot value of each of cands, by spot index
// (docs/strategy.md Design section 11, docs/crafter-market.md section 3): the
// adena an hour the bot earns there, by HuntWeight (#980), plus the worth an
// hour of the items it hunts there (#788). The adena are each monster's worth a
// kill (spotWorth: its DROP and CURRENCY categories, KillValues, and for a bot
// that spoils, spoilsKills, its SPOIL ones, SpoilValues, by the chance the
// fight's Spoil casts land, spoilKill), cut by dropShare (the server's level
// penalty cuts both), averaged over the spot's monsters by their spawn totals,
// times the bot's kills an hour there (KillTime, as EarnRate, and the time between kills, killGap),
// less what its deaths there cost it (payShare, #1572). A wanted item
// (HuntWants) of the DROP categories, and of the SPOIL ones for a bot that
// spoils (TravelMap.Drops), adds its expected count a kill times what its worth
// is above its sell price by HuntWeight, so it counts at the higher of the two,
// never at both. A spot packFight cannot judge, or worth nothing, has no value
// and is left out: nil when no candidate has one, which leaves the claim's
// order the walk's alone. The candidates already fit (spotFitsBand), so the
// value never picks a spot the model rejects.
func (s *Spots) HuntValues(cands []Cand, now time.Time) map[int]float64 {
	if !s.active() {
		return nil
	}
	return s.huntValuesBy(cands, s.killTime, now)
}

// HuntValuesBy is HuntValues with kill the kill time of a spot (KillTime alone,
// the crew's for a workshop leading its party).
func (s *Spots) HuntValuesBy(cands []Cand, kill func(*datapack.Spot) (float64, bool), now time.Time) map[int]float64 {
	if !s.active() {
		return nil
	}
	return s.huntValuesBy(cands, kill, now)
}

func (s *Spots) huntValuesBy(cands []Cand, kill func(*datapack.Spot) (float64, bool), now time.Time) map[int]float64 {
	if len(cands) == 0 || s.travel() == nil {
		return nil
	}
	want := s.huntWants(now)
	if len(want) == 0 && s.p.Spots.HuntWeight <= 0 {
		return nil
	}
	var out map[int]float64
	share, rates := s.shareLevel(), s.dropRates()
	for _, c := range cands {
		if v := s.huntValueBy(c.I, want, kill, share, rates, s.price.gap, now); v > 0 {
			if out == nil {
				out = make(map[int]float64)
			}
			out[c.I] = v
		}
	}
	return out
}

// HuntValue is spot i's value for want (HuntValues). A spoil's worth waits for
// the kill time (spoilKill), which is judged only for a spot worth anything a
// kill.
func (s *Spots) HuntValue(i int, want map[int32]float64) float64 {
	if !s.active() || s.travel() == nil || s.Spot(i) == nil {
		return 0
	}
	return s.huntValueBy(i, want, s.killTime, s.shareLevel(), s.dropRates(), s.price.gap, s.now())
}

// HuntValueStock is HuntValue at the stock drop rates (botclient.DefaultDropRates),
// the unit of the hunt orders (Ledger.Orders, #1549), which the organizer
// weighs a demand party's earnings against: an hour of kills with no time
// between them (the orders' kills an hour are the fight model's, OrderKill),
// so the unit stays the orders' (#1172, #1177). The share of the deaths is
// taken here too: one rule for all the worths (#1572). It lowers what a bot at a
// thin spot gives up (earnHour, market/demandparty.go), which the organizer sums
// against a party's worth, so a bot at a spot where it lasts under 3.5 kills
// counts for nothing there and is drawn into a demand party more easily than
// before; the orders' side has no share.
func (s *Spots) HuntValueStock(i int, want map[int32]float64) float64 {
	if !s.active() || s.travel() == nil || s.Spot(i) == nil {
		return 0
	}
	return s.huntValueBy(i, want, s.killTime, s.shareLevel(), botclient.DefaultDropRates(), 0, s.now())
}

// huntValueBy is HuntValue with kill the kill time of a spot and share the drop
// share's level (shareLevel) and rates the drop rates (dropRates), both judged
// once a pick (huntValuesBy). The kills an hour take gap seconds more between two kills, and the value
// is cut by what the bot's deaths there cost it (payShare, #1572, pay.go), at its pack odds at now.
func (s *Spots) huntValueBy(i int, want map[int32]float64, kill func(*datapack.Spot) (float64, bool), share int, rates botclient.DropRates, gap float64, now time.Time) float64 {
	sp, m := s.spotAt(i), s.travel()
	level, hw := int(s.w.Self.Level), max(s.p.Spots.HuntWeight, 0)
	cast, spoils := s.spoilsKills()
	w := s.spotWorthAt(i, share, rates)
	if w.n == 0 {
		return 0
	}
	v := hw * w.drop
	var sw []mobWorth
	if spoils && hw > 0 {
		for _, x := range w.spoil {
			sw = append(sw, mobWorth{level: x.level, v: hw * x.v})
		}
	}
	if len(want) > 0 {
		for _, mob := range sp.Monsters {
			c := float64(mob.Count) / w.n * dropShare(share, mob.Level)
			for _, d := range m.Drops()[mob.NPCID] {
				x := want[d.Item()] - hw*sellValue(d.Item(), m.Prices())
				switch {
				case x <= 0:
				case !d.Spoil():
					v += c * d.RatedEach(rates) * x
				case spoils:
					sw = append(sw, mobWorth{level: mob.Level, v: c * d.RatedEach(rates) * x})
				}
			}
		}
	}
	if v <= 0 && len(sw) == 0 {
		return 0
	}
	t, ok := kill(sp)
	if !ok {
		return 0
	}
	for _, x := range sw {
		v += x.v * spoilKill(cast, level, x.level, t)
	}
	if v <= 0 {
		return 0
	}
	return v * killsAnHour(t, gap) * s.payShare(sp, now)
}
