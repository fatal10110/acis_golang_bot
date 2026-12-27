package botclient

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// The rotation scorer's plays compared one monster at a time (#1605, stage
// A): the monsters a per-monster order would be worth having for. It
// reports; it changes no row.

// worstCases caps the monsters a line of the per-monster table names.
const worstCases = 3

// gapKey is a gap as the table orders them, in millionths: monsters alike in
// every stat stay in id order whatever the last bit of a play's time, as
// StepFight sums the damage over time running in no fixed order.
func gapKey(faster float64) int64 { return int64(math.Round(1e6 * faster)) }

// monsterGap is the two plays against one monster and how much faster than
// the row's order the greedy one kills it.
type monsterGap struct {
	id          int32
	row, greedy charmodel.Played
	faster      float64
}

// monsterGaps are one row play's monsters compared.
type monsterGaps struct {
	// over are the monsters the greedy play kills faster than the row's
	// order by more than scoreMargin, the largest gap first, then by id.
	over []monsterGap
	// within counts those of over the greedy play kills within the MP
	// budget, as a difference of a row does.
	within int
	// share is the part of the mix's spawn weight that over holds.
	share float64
	// largest is the largest gap of any monster of the mix.
	largest monsterGap
}

// compareMonsters compares row and greedy, the plays against each monster
// of mix in its order.
func compareMonsters(mix []scoreMonster, row, greedy []charmodel.Played, budget float64) monsterGaps {
	var out monsterGaps
	var all, over float64
	for i, m := range mix {
		g := monsterGap{id: m.id, row: row[i], greedy: greedy[i], faster: 1 - greedy[i].Time.Seconds()/row[i].Time.Seconds()}
		all += m.n
		if i == 0 || gapKey(g.faster) > gapKey(out.largest.faster) {
			out.largest = g
		}
		if g.faster > scoreMargin {
			over += m.n
			out.over = append(out.over, g)
			if g.greedy.MP <= budget {
				out.within++
			}
		}
	}
	slices.SortFunc(out.over, func(a, b monsterGap) int {
		return cmp.Or(cmp.Compare(gapKey(b.faster), gapKey(a.faster)), cmp.Compare(a.id, b.id))
	})
	out.share = over / all
	return out
}

// monsterTable gathers the per-monster section over every row play. name is
// a monster's name by its id.
type monsterTable struct {
	name          func(int32) string
	plays, fights int
	largest       monsterGap
	largestOf     string
	lines         strings.Builder
}

// add compares one row play, by its row's name (" with shots" added for a
// shot play), and writes its line when a monster is over the margin.
func (t *monsterTable) add(play string, mix []scoreMonster, row, greedy []charmodel.Played, budget float64) {
	c := compareMonsters(mix, row, greedy, budget)
	if t.plays == 0 || gapKey(c.largest.faster) > gapKey(t.largest.faster) {
		t.largest, t.largestOf = c.largest, play
	}
	t.plays++
	t.fights += len(mix)
	if len(c.over) == 0 {
		return
	}
	var worst []string
	for _, g := range c.over[:min(len(c.over), worstCases)] {
		text := fmt.Sprintf("%s (%d): %.1f s, %.0f MP to %.1f s, %.0f MP, %.1f %%", t.name(g.id), g.id,
			g.row.Time.Seconds(), g.row.MP, g.greedy.Time.Seconds(), g.greedy.MP, 100*g.faster)
		if g.greedy.MP > budget {
			text += ", over the budget"
		}
		worst = append(worst, text)
	}
	fmt.Fprintf(&t.lines, "| %s | %d | %d | %d | %.0f %% | %s |\n",
		play, len(mix), len(c.over), c.within, 100*c.share, strings.Join(worst, "; "))
}

// section is the per-monster section of the table file.
func (t *monsterTable) section() string {
	largest := "none"
	if t.plays > 0 {
		largest = fmt.Sprintf("%.1f %% (%s, %s (%d))", 100*t.largest.faster, t.largestOf, t.name(t.largest.id), t.largest.id)
	}
	return fmt.Sprintf(monsterSection, int(100*scoreMargin), t.plays, t.fights, largest,
		cmp.Or(t.lines.String(), "| none | - | - | - | - | - |\n"))
}

// leadTable gathers the section of the order the new brain plays per monster
// (-attack-order-share): charmodel.Lead's choice over every row play of an
// ordered row, from the monster as the brain knows it.
type leadTable struct{ lines strings.Builder }

// add writes one row play's line: f against each monster of mix, choosing
// among moves. Gains are of the monster's full template.
func (t *leadTable) add(play string, f charmodel.Fighter, mix []scoreMonster, moves []charmodel.Move, charges int, budget float64, skill func(int32) string) {
	first := slices.IndexFunc(moves, func(m charmodel.Move) bool { return m.Leads })
	var led, differ, fights int
	var all, share, least, most float64
	count := make(map[int32]int)
	for _, m := range mix {
		all += m.n
		fights++
		i := charmodel.Lead(f, brainMonster(m.f), moves, charges, scoreMargin, budget)
		if i != charmodel.Lead(f, m.f, moves, charges, scoreMargin, budget) {
			differ++
		}
		if i < 0 {
			continue
		}
		order := slices.Clone(moves)
		charmodel.LeadWith(order, first, i)
		given := charmodel.StepFight(f, m.f, moves, charges, charmodel.InOrder)
		gain := 1 - charmodel.StepFight(f, m.f, order, charges, charmodel.InOrder).Time.Seconds()/given.Time.Seconds()
		if led == 0 || gain < least {
			least = gain
		}
		most = max(most, gain)
		led++
		share += m.n
		count[moves[i].ID]++
	}
	var names []string
	for _, mv := range moves {
		if n := count[mv.ID]; n > 0 {
			names = append(names, fmt.Sprintf("%s %d", skill(mv.ID), n))
			delete(count, mv.ID)
		}
	}
	gains := "-"
	if led > 0 {
		gains = fmt.Sprintf("%.1f %% to %.1f %%", 100*least, 100*most)
	}
	fmt.Fprintf(&t.lines, "| %s | %d | %d | %.0f %% | %s | %s | %d |\n",
		play, fights, led, 100*share/all, cmp.Or(strings.Join(names, ", "), "-"), gains, differ)
}

// brainMonster is what the new brain knows of monster f: its final stats and
// its level.
func brainMonster(f charmodel.Fighter) charmodel.Fighter {
	return charmodel.Fighter{Profile: f.Profile, Level: f.Level}
}

func (t *leadTable) section() string {
	return fmt.Sprintf(leadSection, int(100*scoreMargin), cmp.Or(t.lines.String(), "| none | - | - | - | - | - | - |\n"))
}

const leadSection = `
## Order per monster

What the new brain plays with attack-order on (#1605, stage C, -attack-order-share; off by default):
for the bow and dagger rows and the Tyrant's, the attack step that goes first against a monster where
that kills it more than %d %% sooner than the row's order, within the MP budget (charmodel.Lead);
everywhere else the row's order. Unlike the sections above the openers are played. The choice is made
from the monster's final stats and level, without its CON, MEN and vulnerabilities; "differ" counts
the monsters the full template chooses otherwise. Gains are of the full template.

| row | monsters | led | share | first step (monsters) | gain | differ |
|---|---|---|---|---|---|---|
%s`

const monsterSection = `## Per monster

The same two plays of each row compared one monster at a time (#1605, stage A): a row play is listed
when against some monster of its mix the greedy play kills more than %d %% faster than the row's
order, whatever MP it spends; "within budget" counts those it also kills within the row's MP budget.
"share" is their part of the mix's spawn weight. The worst monsters are named: the row's kill time
and MP to the greedy play's, and the gap. As everywhere in this table, a cast counts whole and the
greedy play picks by damage a cast second whatever HP is left, so against a monster of a few casts it
may spend a long cast where a short one kills.

Compared: %d row plays, %d monsters counted once a row play. Largest gap of one monster: %s.

| row | monsters | over | within budget | share | worst |
|---|---|---|---|---|---|
%s`

func TestCompareMonsters(t *testing.T) {
	mix := []scoreMonster{{id: 1, n: 1}, {id: 2, n: 2}, {id: 3, n: 3}, {id: 4, n: 4}}
	played := func(seconds, mp float64) charmodel.Played {
		return charmodel.Played{Killed: true, Time: time.Duration(seconds * float64(time.Second)), MP: mp}
	}
	row := []charmodel.Played{played(100, 10), played(100, 10), played(100, 10), played(100, 10)}
	for _, tc := range []struct {
		name    string
		greedy  []charmodel.Played
		over    []int32
		within  int
		share   float64
		largest int32
	}{
		{
			"none over the margin",
			[]charmodel.Played{played(110, 1), played(91, 1), played(90, 1), played(100, 1)},
			nil, 0, 0, 3,
		},
		{
			"over and under the margin",
			[]charmodel.Played{played(89, 1), played(91, 1), played(100, 1), played(100, 1)},
			[]int32{1},
			1, 0.1, 1,
		},
		{
			"over the MP budget",
			[]charmodel.Played{played(100, 1), played(80, 51), played(100, 1), played(70, 50)},
			[]int32{4, 2},
			1, 0.6, 4,
		},
		{
			"largest gap first, then id",
			[]charmodel.Played{played(80, 1), played(60, 1), played(80, 1), played(100, 1)},
			[]int32{2, 1, 3},
			3, 0.6, 2,
		},
		{
			"every monster slower for the greedy play",
			[]charmodel.Played{played(130, 1), played(120, 1), played(140, 1), played(150, 1)},
			nil, 0, 0, 2,
		},
		{
			"gaps alike to a millionth are in id order",
			[]charmodel.Played{played(80, 1), played(80-1e-7, 1), played(100, 1), played(100, 1)},
			[]int32{1, 2},
			2, 0.3, 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := compareMonsters(mix, row, tc.greedy, 50)
			var over []int32
			for _, g := range got.over {
				over = append(over, g.id)
			}
			if !slices.Equal(over, tc.over) || got.within != tc.within || got.share != tc.share || got.largest.id != tc.largest {
				t.Errorf("over %v within %d share %v largest %d, want %v %d %v %d",
					over, got.within, got.share, got.largest.id, tc.over, tc.within, tc.share, tc.largest)
			}
		})
	}
}

func TestMonsterTable(t *testing.T) {
	mix := []scoreMonster{{id: 1, n: 1}, {id: 2, n: 1}, {id: 3, n: 1}, {id: 4, n: 1}, {id: 5, n: 4}}
	plays := func(mp float64, seconds ...int) []charmodel.Played {
		var out []charmodel.Played
		for _, s := range seconds {
			out = append(out, charmodel.Played{Killed: true, Time: time.Duration(s) * time.Second, MP: mp})
		}
		return out
	}
	row := plays(10, 10, 10, 10, 10, 10)
	table := monsterTable{name: func(id int32) string { return fmt.Sprintf("m%d", id) }}
	if got := table.section(); !strings.Contains(got, "one monster: none.") || !strings.HasSuffix(got, "|\n| none | - | - | - | - | - |\n") {
		t.Errorf("empty section:\n%s", got)
	}
	table.add("none over", mix, row, plays(10, 10, 10, 10, 10, 10), 50)
	if got := table.section(); !strings.Contains(got, "one monster: 0.0 % (none over, m1 (1)).") {
		t.Errorf("no gap at all:\n%s", got)
	}
	table.add("four over", mix, row, plays(60, 8, 7, 6, 5, 10), 50)
	table.add("smaller gap", mix, row, plays(10, 9, 10, 10, 10, 10), 50)
	alike := plays(10, 10, 10, 10, 10, 10)
	alike[0].Time = 5*time.Second - time.Nanosecond
	table.add("alike", mix, row, alike, 50)
	got := table.section()
	for _, want := range []string{
		"Compared: 4 row plays, 20 monsters counted once a row play. Largest gap of one monster: 50.0 % (four over, m4 (4)).",
		"| four over | 5 | 4 | 0 | 50 % | m4 (4): 10.0 s, 10 MP to 5.0 s, 60 MP, 50.0 %, over the budget; " +
			"m3 (3): 10.0 s, 10 MP to 6.0 s, 60 MP, 40.0 %, over the budget; " +
			"m2 (2): 10.0 s, 10 MP to 7.0 s, 60 MP, 30.0 %, over the budget |\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("section lacks %q:\n%s", want, got)
		}
	}
	for _, absent := range []string{"| none over |", "| smaller gap |", "| none |"} {
		if strings.Contains(got, absent) {
			t.Errorf("section holds %q:\n%s", absent, got)
		}
	}
}

func TestMeanScore(t *testing.T) {
	mix := []scoreMonster{{n: 1}, {n: 3}, {n: 5}}
	got := meanScore(mix, []charmodel.Played{
		{Killed: true, Time: 2 * time.Second, MP: 4},
		{Killed: true, Time: 6 * time.Second, MP: 8},
		{Time: time.Hour, MP: 100},
	})
	if want := (score{seconds: 5, mp: 7, unkilled: 5}); got != want {
		t.Errorf("meanScore = %+v, want %+v", got, want)
	}
}
