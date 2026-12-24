package botclient

import (
	"bufio"
	"fmt"
	"os"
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
		// A spot with no aggressive monster of its own: the bot kills the
		// ones it spawns, which hit it with the neighbors.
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
// the last two. It logs the totals per band and the spots with no aggressive
// monster of their own apart; it skips without BOT_DATAPACK_XML and asserts
// nothing.
func TestPackThreatsSizingShipped(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	d := loadBudgetData(t, dir)
	policy := defaultSpotPolicy()
	type tally struct{ rows, own, lost [len(packHows)]int }
	noOwnPairs := map[string]*[len(packHows)]int{}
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
				// The spots with no aggressive monster of their own, which
				// the level bound alone selects for a bot that could farm
				// them (the levels of their monsters, up to two above).
				for i := range d.spots {
					s := &d.spots[i]
					if s.Aggressive != 0 || s.Event != "" || int(level) < s.MinLevel || int(level) > s.MaxLevel+2 {
						continue
					}
					z := noOwnPairs[s.Maker]
					if z == nil {
						z = &[len(packHows)]int{}
						noOwnPairs[s.Maker] = z
					}
					z[0]++
					for h := 2; h < len(packHows); h++ {
						if !packPass(c, attack, margin, servitor, s, packHows[h], false) {
							z[h]++
						}
					}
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
	// The mean says not ok for these, which a fit reads as fitting.
	for i := range d.spots {
		s := &d.spots[i]
		if s.Aggressive == 0 && s.Event == "" {
			z := noOwnPairs[s.Maker]
			if z == nil {
				z = &[len(packHows)]int{}
			}
			t.Logf("no aggressive monster of its own: %s levels %d-%d, %d monsters, %.2f neighbors, %.2f privates: of %d row pairs (no potion) added refuses %d, sum %d, added/0.25 %d",
				s.Maker, s.MinLevel, s.MaxLevel, len(s.Monsters), s.NeighborCount(), s.NeighborPrivateCount(), z[0], z[2], z[3], z[5])
		}
	}
}

// deathRow is one line of the deaths file: a bot of class and level that died
// at spot to killer.
type deathRow struct {
	level, class int32
	spot         string
	killer       int32
}

// loadDeaths reads the deaths TestPackThreatsDeathReplay replays: the tab
// separated file of the lane (columns time, level, class, spot, killer, npc,
// of_spot, aggro, earning), keeping the deaths at a spot, to an aggressive
// monster that is not one of the spot's own (of_spot false, aggro true).
func loadDeaths(t *testing.T, path string) []deathRow {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []deathRow
	sc := bufio.NewScanner(f)
	sc.Scan()
	for sc.Scan() {
		c := strings.Split(sc.Text(), "\t")
		if len(c) < 9 || c[3] == "" || c[6] != "false" || c[7] != "true" {
			continue
		}
		lv, _ := strconv.Atoi(c[1])
		cl, _ := strconv.Atoi(c[2])
		k, _ := strconv.Atoi(c[4])
		out = append(out, deathRow{level: int32(lv), class: int32(cl), spot: c[3], killer: int32(k)})
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestPackThreatsDeathReplay replays the deaths of a run to aggressive
// monsters that are not the spot's own (BOT_DEATHS_TSV: the file loadDeaths
// reads; the run 54a3822's, 12-23T19:10 to 12-24T19:14): for each, the bot's
// class row at its level with the budget's reference gear, and whether it
// passes the spot it died at as the shipped mean, ReadAdded and ReadSum read
// it. A reading that refuses a spot the bot died at prevents that death;
// it is worth something only against what it refuses of all the spots that
// fit the bot, which is the share logged beside it ("expected" is the deaths a
// reading would refuse if they were spread evenly over the spots the row fits
// and passes on their own monsters). Skips without BOT_DATAPACK_XML and
// BOT_DEATHS_TSV; asserts nothing.
func TestPackThreatsDeathReplay(t *testing.T) {
	dir, path := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_DEATHS_TSV")
	if dir == "" || path == "" {
		t.Skip("BOT_DATAPACK_XML or BOT_DEATHS_TSV not set")
	}
	d := loadBudgetData(t, dir)
	deaths := loadDeaths(t, path)
	policy := defaultSpotPolicy()
	byMaker := map[string]*datapack.Spot{}
	for i := range d.spots {
		byMaker[d.spots[i].Maker] = &d.spots[i]
	}
	type key struct{ class, level int32 }
	type ref struct {
		c       budgetChar
		attack  charmodel.Attack
		margin  float64
		servant *charmodel.Profile
		// share is, per potions and reading, the share of the spots that
		// fit the level and pass on their own monsters that the reading
		// stops passing.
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
		// The spots a bot of the row could pick under the shipped model: the
		// ones that fit its level and pass as the mean reads them.
		for p, potions := range []bool{false, true} {
			pool := 0
			var lost [len(packHows)]int
			for i := range d.spots {
				s := &d.spots[i]
				if s.Event != "" || !policy.Fits(s, int(k.level)) || !packPass(r.c, r.attack, r.margin, r.servant, s, "mean", potions) {
					continue
				}
				pool++
				for h := 2; h < len(packHows); h++ {
					if !packPass(r.c, r.attack, r.margin, r.servant, s, packHows[h], potions) {
						lost[h]++
					}
				}
			}
			for h := range lost {
				r.share[p][h] = float64(lost[h]) / float64(max(1, pool))
			}
		}
		return r
	}
	var evaluated, noSpot, noRow, meanRefused int
	var refused [2][len(packHows)]int
	var expected [2][len(packHows)]float64
	killers := map[string]int{}
	killerRefused := map[string]*[2][len(packHows)]int{}
	for _, dr := range deaths {
		s := byMaker[dr.spot]
		if s == nil {
			noSpot++
			continue
		}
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
		case slices.ContainsFunc(s.Minions, func(m datapack.Mob) bool { return m.NPCID == dr.killer }):
			kind = "minion of the spot's own maker"
		case slices.ContainsFunc(s.Neighbors, func(n datapack.Neighbor) bool { return n.NPCID == dr.killer }):
			kind = "neighbor"
		case slices.ContainsFunc(s.NeighborPrivates, func(n datapack.Neighbor) bool { return n.NPCID == dr.killer }):
			kind = "private of a neighbor"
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
			for h := 2; h < len(packHows); h++ {
				expected[p][h] += r.share[p][h]
				if !packPass(r.c, r.attack, r.margin, r.servant, s, packHows[h], potions) {
					refused[p][h]++
					kr[p][h]++
				}
			}
		}
	}
	t.Logf("deaths to an aggressive monster not the spot's own, at a spot: %d; the bare mean refuses the spot of %d (not replayed), spot not in the datapack %d, class row not priced %d; replayed %d", len(deaths), meanRefused, noSpot, noRow, evaluated)
	for p, label := range []string{"no potion", "potions"} {
		for h := 2; h < len(packHows); h++ {
			t.Logf("%s, %s: refuses %d of the %d replayed deaths' spots (%.1f %%); evenly over the spots the mean passes it would be %.0f (%.1f %%)",
				label, packHows[h], refused[p][h], evaluated, 100*float64(refused[p][h])/float64(max(1, evaluated)), expected[p][h], 100*expected[p][h]/float64(max(1, evaluated)))
		}
	}
	kinds := make([]string, 0, len(killers))
	for k := range killers {
		kinds = append(kinds, k)
	}
	slices.Sort(kinds)
	for _, k := range kinds {
		kr := killerRefused[k]
		t.Logf("killer %q: %d deaths; refused no potion added/sum %d/%d, potions %d/%d", k, killers[k], kr[0][2], kr[0][3], kr[1][2], kr[1][3])
	}
}
