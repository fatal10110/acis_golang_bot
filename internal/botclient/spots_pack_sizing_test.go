package botclient

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// packHow is how packPass reads the pack of a spot: none (its own monsters),
// mean (the neighbors among the threats, as shipped), added and sum (the
// opt-in readings of charmodel.Reading, with the neighbors' privates).
var packHows = [...]string{"none", "mean", "added", "sum", "added/0.5", "added/0.25", "added/0.1"}

// packWeight is the weight of a reading's neighbors and their privates: the
// share of them taken to hit the bot at once.
var packWeight = map[string]float64{"added": 1, "sum": 1, "added/0.5": 0.5, "added/0.25": 0.25, "added/0.1": 0.1}

// weighed is ns with every count scaled by w.
func weighed(ns []datapack.Neighbor, w float64) []datapack.Neighbor {
	if w == 1 {
		return ns
	}
	out := slices.Clone(ns)
	for i := range out {
		out[i].Count *= w
	}
	return out
}

// packPass reports whether a bot of c passes spot s by its margin, read as how
// (potions: with a stock that restores twice its HP, an assumption).
func packPass(c budgetChar, attack charmodel.Attack, margin float64, servitor *charmodel.Profile, s *datapack.Spot, how string, potions bool) bool {
	in := charmodel.FightInput{
		Self: c.self, Step: attack, Targets: s.Mobs, Threats: s.Mobs, Minions: s.Minions,
		Margin: margin, Fights: spotPack(s), Servitor: servitor,
	}
	if potions {
		in.PotionHP, in.PotionRate = 2*c.self.MaxHP, c.self.MaxHP/10
	}
	switch how {
	case "none":
		in.Fights -= s.NeighborCount()
	case "mean":
		in.Neighbors, in.OwnShare = s.Neighbors, s.OwnShare()
	default:
		w := packWeight[how]
		in.Neighbors, in.NeighborPrivates, in.OwnShare = weighed(s.Neighbors, w), weighed(s.NeighborPrivates, w), s.OwnShare()
		in.Fights += w * s.NeighborPrivateCount()
		in.Reading = charmodel.ReadAdded
		if how == "sum" {
			in.Reading = charmodel.ReadSum
		}
		// A spot with no aggressive monster of its own: the bot attacks
		// the monsters it spawns, one of which hits back, with the
		// neighbors.
		if len(in.Targets) == 0 {
			in.Targets = s.Monsters
		}
	}
	f, ok := charmodel.PackFight(in)
	return !ok || f.Die >= margin*f.Kill
}

// TestPackThreatsSizingShipped sizes the readings that sum the attackers
// against the shipped datapack (#1108, #1501), as TestNeighborSizingShipped
// sized the neighbors: per class row, at the first and last level of its
// band, the spots that fit its level and that it passes on their own
// monsters, and how many of those it stops passing when the pack is read as
// the shipped mean, as ReadAdded and as ReadSum, the neighbors' privates in
// the last two. It logs the totals per band (the spots with no aggressive
// monster of their own, none of which has a neighbor, are replayed by
// TestPackThreatsDeathReplay); it skips without BOT_DATAPACK_XML and asserts
// nothing.
func TestPackThreatsSizingShipped(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	d := loadBudgetData(t, dir)
	policy := defaultSpotPolicy()
	type tally struct{ rows, own, lost [len(packHows)]int }
	bands := map[string]*[2]tally{}
	var names []string
	noOwn, withPrivates := 0, 0
	for i := range d.spots {
		if d.spots[i].Aggressive == 0 && len(d.spots[i].Monsters) > 0 {
			noOwn++
		}
		if len(d.spots[i].NeighborPrivates) > 0 {
			withPrivates++
		}
	}
	t.Logf("%d spots, %d with neighbors' privates, %d with no aggressive monster of their own", len(d.spots), withPrivates, noOwn)
	ids := make([]int32, 0, len(d.travel.classes))
	for id := range d.travel.classes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, end := range []bool{false, true} {
		for _, id := range ids {
			start, last, ok := rowSpan(id)
			if !ok || start == 40 && !slices.Contains(secondRows(), id) {
				continue
			}
			level := start
			if end {
				level = last
			}
			for _, r := range budgetBuilds(d.travel.classes, id, level) {
				c := d.budgetCharacter(t, r, false)
				b := c.brain
				margin := b.spotMargin(&r.bd)
				attack, _, priced := b.spotAttack(&r.bd)
				if margin <= 0 || !priced {
					continue
				}
				var servitor *charmodel.Profile
				if sv, ok := b.servitorModel(); ok {
					servitor = &sv
				}
				name := fmt.Sprintf("%d-%d", start, last)
				bd := bands[name]
				if bd == nil {
					bd = &[2]tally{}
					bands[name] = bd
					names = append(names, name)
				}
				for k, potions := range []bool{false, true} {
					for i := range d.spots {
						s := &d.spots[i]
						if s.Event != "" || !policy.Fits(s, int(level)) || !packPass(c, attack, margin, servitor, s, "none", potions) {
							continue
						}
						bd[k].own[0]++
						for h := 1; h < len(packHows); h++ {
							if !packPass(c, attack, margin, servitor, s, packHows[h], potions) {
								bd[k].lost[h]++
							}
						}
					}
					bd[k].rows[0]++
				}
			}
		}
	}
	pct := func(a, b int) float64 { return 100 * float64(a) / float64(max(1, b)) }
	var sum strings.Builder
	for _, n := range names {
		for k, label := range []string{"no potion", "potions"} {
			z := bands[n][k]
			fmt.Fprintf(&sum, "band %s, %s: %d rows, passing on own monsters %d; lost", n, label, z.rows[0], z.own[0])
			for h := 1; h < len(packHows); h++ {
				fmt.Fprintf(&sum, " as %s %d (%.1f %%),", packHows[h], z.lost[h], pct(z.lost[h], z.own[0]))
			}
			sum.WriteString("\n")
		}
	}
	t.Log("\n" + sum.String())
}

// deathRow is a "bot: died" line of a run's log (internal/brain/death/log.go)
// at a spot: a bot of class and level, at z, died to npc (the hardest hitter
// of the death, whose level, whether it is one of the spot's own monsters and
// whether it is aggressive the same line names).
type deathRow struct {
	level, class        int32
	spot                string
	npc, npcLevel, z    int32
	npcOfSpot, npcAggro bool
}

var logField = regexp.MustCompile(`(\w+)=("(?:[^"\\]|\\.)*"|\S+)`)

// loadDeaths reads the "bot: died" lines of the run log at path that have a
// spot (spot="" is a death away from every spot).
func loadDeaths(t *testing.T, path string) []deathRow {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []deathRow
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if !strings.Contains(line, `msg="bot: died"`) {
			continue
		}
		v := map[string]string{}
		for _, m := range logField.FindAllStringSubmatch(line, -1) {
			val := m[2]
			if u, err := strconv.Unquote(val); err == nil {
				val = u
			}
			v[m[1]] = val
		}
		if v["spot"] == "" {
			continue
		}
		num := func(k string) int32 { n, _ := strconv.Atoi(v[k]); return int32(n) }
		out = append(out, deathRow{
			level: num("char_level"), class: num("class"), spot: v["spot"], z: num("z"),
			npc: num("npc"), npcLevel: num("npc_level"), npcOfSpot: v["npc_of_spot"] == "true", npcAggro: v["npc_aggro"] == "true",
		})
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// replaySet is a set of deaths TestPackThreatsDeathReplay replays.
type replaySet struct {
	name   string
	deaths func(deathRow, *datapack.Spot) bool
}

// TestPackThreatsDeathReplay replays the deaths of a run (BOT_DEATHS_LOG: the
// run 54a3822's ui.log.final, 12-23T19:10 to 12-24T19:14; its "bot: died"
// lines with a spot, fields char_level, class, spot, z, npc, npc_level,
// npc_of_spot, npc_aggro, of the hardest hitter, whose label npc_of_spot says
// "of the spot's own maker" only: a minion of it reads false) against the
// readings. For each death: the bot's class row at its level, in the budget's
// reference gear (its expertise grade's) and in D-grade gear, which 938 of the
// run's 1000 bots wore (#1501), and whether it passes the spot it died at as
// the shipped mean, ReadAdded and ReadSum read it. A reading that refuses a
// spot the bot died at prevents that death; it is worth something only
// against what it refuses of all the spots that fit the bot, which is the
// share logged beside it ("evenly" is the deaths a reading would refuse if
// they were spread evenly over the spots the row fits and the mean passes; it
// is compared with the deaths of the rows that have such a spot only, a row
// with none adds a share of 0 to it). Skips without BOT_DATAPACK_XML
// and BOT_DEATHS_LOG; asserts nothing.
func TestPackThreatsDeathReplay(t *testing.T) {
	dir, path := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_DEATHS_LOG")
	if dir == "" || path == "" {
		t.Skip("BOT_DATAPACK_XML or BOT_DEATHS_LOG not set")
	}
	d := loadBudgetData(t, dir)
	deaths := loadDeaths(t, path)
	policy := defaultSpotPolicy()
	byMaker := map[string]*datapack.Spot{}
	for i := range d.spots {
		byMaker[d.spots[i].Maker] = &d.spots[i]
	}
	sets := []replaySet{
		{"every death to an aggressive monster that is not the spot's own", func(dr deathRow, _ *datapack.Spot) bool { return !dr.npcOfSpot && dr.npcAggro }},
		{"deaths to a monster 15 or more levels below the bot that is not the spot's own", func(dr deathRow, _ *datapack.Spot) bool {
			return !dr.npcOfSpot && dr.npc != 0 && dr.level-dr.npcLevel >= 15
		}},
		{"deaths to the own monster of a spot with no aggressive monster of its own", func(dr deathRow, s *datapack.Spot) bool { return dr.npcOfSpot && s.Aggressive == 0 }},
	}
	for _, grade := range []int32{0, 1} {
		dd := d
		gear := "reference gear"
		if grade > 0 {
			dd.gradeCap, gear = grade, "D-grade gear"
		}
		for _, set := range sets {
			replayDeaths(t, dd, policy, deaths, byMaker, set, gear)
		}
	}
	// The deaths at the spots with no aggressive monster of their own that
	// are not to their own monsters: where they are.
	var zs []int32
	makers := map[string]int{}
	for _, dr := range deaths {
		if s := byMaker[dr.spot]; s != nil && s.Aggressive == 0 && !dr.npcOfSpot {
			zs = append(zs, dr.z)
			makers[dr.spot]++
		}
	}
	slices.Sort(zs)
	if len(zs) > 0 {
		t.Logf("deaths at a spot with no aggressive monster of its own to a monster not its own: %d at %d spots, median z %d", len(zs), len(makers), zs[len(zs)/2])
	}
}

// replayDeaths replays the deaths of set (see TestPackThreatsDeathReplay) with
// gear's row and logs what the readings refuse.
func replayDeaths(t *testing.T, d budgetData, policy SpotPolicy, deaths []deathRow, byMaker map[string]*datapack.Spot, set replaySet, gear string) {
	t.Helper()
	type key struct{ class, level int32 }
	type ref struct {
		c       budgetChar
		attack  charmodel.Attack
		margin  float64
		servant *charmodel.Profile
		// pool is, per potions, the spots that fit the level and pass as the
		// mean reads them; share the part of them each reading stops passing.
		pool  [2]int
		share [2][len(packHows)]float64
		ok    bool
	}
	refs := map[key]*ref{}
	get := func(k key) *ref {
		if r, ok := refs[k]; ok {
			return r
		}
		r := &ref{}
		refs[k] = r
		rows := budgetBuilds(d.travel.classes, k.class, k.level)
		if len(rows) == 0 {
			return r
		}
		r.c = d.budgetCharacter(t, rows[0], false)
		b := r.c.brain
		r.margin = b.spotMargin(&rows[0].bd)
		var priced bool
		r.attack, _, priced = b.spotAttack(&rows[0].bd)
		if r.margin <= 0 || !priced {
			return r
		}
		if sv, ok := b.servitorModel(); ok {
			r.servant = &sv
		}
		r.ok = true
		for p, potions := range []bool{false, true} {
			var lost [len(packHows)]int
			for i := range d.spots {
				s := &d.spots[i]
				if s.Event != "" || !policy.Fits(s, int(k.level)) || !packPass(r.c, r.attack, r.margin, r.servant, s, "mean", potions) {
					continue
				}
				r.pool[p]++
				for h := 2; h < len(packHows); h++ {
					if !packPass(r.c, r.attack, r.margin, r.servant, s, packHows[h], potions) {
						lost[h]++
					}
				}
			}
			for h := range lost {
				r.share[p][h] = float64(lost[h]) / float64(max(1, r.pool[p]))
			}
		}
		return r
	}
	var inSet, noSpot, noRow, meanRefused, evaluated int
	var based [2]int
	var refused, refusedBased [2][len(packHows)]int
	var expected [2][len(packHows)]float64
	killers := map[string]int{}
	killerRefused := map[string]*[2][len(packHows)]int{}
	for _, dr := range deaths {
		s := byMaker[dr.spot]
		if s == nil {
			noSpot++
			continue
		}
		if !set.deaths(dr, s) {
			continue
		}
		inSet++
		r := get(key{dr.class, dr.level})
		if !r.ok {
			noRow++
			continue
		}
		if !packPass(r.c, r.attack, r.margin, r.servant, s, "mean", false) {
			meanRefused++
			continue
		}
		evaluated++
		kind := "other"
		switch {
		case s.Aggressive == 0 && !dr.npcOfSpot:
			// The five azit spots: the death is on another floor (#1539).
			kind = "at a spot with no aggressive monster of its own"
		case slices.ContainsFunc(s.Minions, func(m datapack.Mob) bool { return m.NPCID == dr.npc }):
			kind = "minion of the spot's own maker"
		case slices.ContainsFunc(s.Neighbors, func(n datapack.Neighbor) bool { return n.NPCID == dr.npc }):
			kind = "neighbor"
		case slices.ContainsFunc(s.NeighborPrivates, func(n datapack.Neighbor) bool { return n.NPCID == dr.npc }):
			kind = "private of a neighbor"
		case slices.ContainsFunc(s.Monsters, func(m datapack.Mob) bool { return m.NPCID == dr.npc }):
			kind = "monster of the spot's own"
		case len(s.Neighbors) == 0:
			kind = "other, the spot has no neighbor"
		}
		killers[kind]++
		kr := killerRefused[kind]
		if kr == nil {
			kr = &[2][len(packHows)]int{}
			killerRefused[kind] = kr
		}
		for p, potions := range []bool{false, true} {
			if r.pool[p] > 0 {
				based[p]++
			}
			for h := 2; h < len(packHows); h++ {
				if r.pool[p] > 0 {
					expected[p][h] += r.share[p][h]
				}
				if !packPass(r.c, r.attack, r.margin, r.servant, s, packHows[h], potions) {
					refused[p][h]++
					if r.pool[p] > 0 {
						refusedBased[p][h]++
					}
					kr[p][h]++
				}
			}
		}
	}
	t.Logf("%s, %s: %d at a spot of the datapack (%d not); the bare mean already refuses the spot of %d (left out), class row not priced %d; replayed %d", set.name, gear, inSet, noSpot, meanRefused, noRow, evaluated)
	for p, label := range []string{"no potion", "potions"} {
		for h := 2; h < len(packHows); h++ {
			t.Logf("  %s, %s: refuses %d of the %d deaths' spots (%.1f %%); of the %d deaths of rows with a spot to pick from: refuses %d (%.1f %%), evenly it would be %.0f (%.1f %%)",
				label, packHows[h], refused[p][h], evaluated, 100*float64(refused[p][h])/float64(max(1, evaluated)),
				based[p], refusedBased[p][h], 100*float64(refusedBased[p][h])/float64(max(1, based[p])), expected[p][h], 100*expected[p][h]/float64(max(1, based[p])))
		}
	}
	kinds := make([]string, 0, len(killers))
	for k := range killers {
		kinds = append(kinds, k)
	}
	slices.Sort(kinds)
	for _, k := range kinds {
		kr := killerRefused[k]
		t.Logf("  killer %q: %d deaths; refused no potion added/sum %d/%d, potions %d/%d", k, killers[k], kr[0][2], kr[0][3], kr[1][2], kr[1][3])
	}
}
