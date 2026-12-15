package botclient

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

var updateToggleCover = flag.Bool("update-toggle-cover", false, "rewrite toggle_cover_table.go from BOT_DATAPACK_XML")

const toggleCoverFile = "toggle_cover_table.go"

// toggleCoverHead is the generated file up to the table's entries.
const toggleCoverHead = `package botclient

// This file is the datapack's word on where a class's regeneration covers the
// drain of a combat toggle (toggleCovered). TestToggleCoverTable checks that it
// is what the budget's reference characters give (mpbudget_test.go); on a
// machine that has the datapack, rewrite it with
//
//	BOT_DATAPACK_XML=<data/xml> go test ./internal/botclient -run TestToggleCoverTable -update-toggle-cover
//
// An entry is the first level from which the class's row covers the toggle at
// every level of it (0: from the first), 127 where its last level is not
// covered either.

// toggleCoverFrom is keyed by class and toggle skill.
var toggleCoverFrom = map[toggleKey]int32{
`

// toggleCoverTable is the table the budget's reference characters give: for
// each class row and level, the draining toggles of its kit in order, each kept
// while the drains kept and its own stay within the MP a standing character
// regenerates a second (the posture of a fight); a toggle it does not keep
// raises its entry to the level above, to toggleNever at the row's last level.
func (d budgetData) toggleCoverTable(t *testing.T) map[toggleKey]int32 {
	t.Helper()
	table := make(map[toggleKey]int32)
	for _, r := range d.coverRows() {
		_, end, _ := rowSpan(r.class)
		c := d.budgetCharacter(t, r, false)
		var kept float64
		for _, tg := range r.bd.Kit.Toggles {
			k, ok := c.brain.world.Skills[tg.Skill]
			if !ok || tg.Servitor {
				continue
			}
			drain := drainOf(c.brain.cfg.Travel.skills[datapack.SkillRef{ID: tg.Skill, Level: k.Level}])
			key := toggleKey{r.class, tg.Skill}
			switch {
			case drain <= 0:
			case kept+drain <= c.mp.standing:
				kept += drain
				table[key] = max(table[key], 0)
			case r.level == end:
				table[key] = toggleNever
			default:
				table[key] = max(table[key], r.level+1)
			}
		}
	}
	return table
}

// coverRows are the rows of every level of each class's row (budgetRows has
// the last level of each band): those whose kit holds a toggle.
func (d budgetData) coverRows() []budgetRow {
	var out []budgetRow
	ids := make([]int32, 0, len(d.travel.classes))
	for id := range d.travel.classes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		start, end, ok := rowSpan(id)
		if !ok || start == 40 && !slices.Contains(secondRows(), id) {
			continue
		}
		for level := start; level <= end; level++ {
			for _, r := range budgetBuilds(d.travel.classes, id, level) {
				if slices.ContainsFunc(r.bd.Kit.Toggles, func(tg Toggle) bool { return !tg.Servitor }) {
					out = append(out, r)
				}
			}
		}
	}
	return out
}

// renderToggleCover is the source of toggle_cover_table.go for table.
func renderToggleCover(table map[toggleKey]int32) ([]byte, error) {
	keys := make([]toggleKey, 0, len(table))
	for k := range table {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b toggleKey) int {
		if a.class != b.class {
			return int(a.class - b.class)
		}
		return int(a.skill - b.skill)
	})
	var b strings.Builder
	b.WriteString(toggleCoverHead)
	for _, k := range keys {
		fmt.Fprintf(&b, "{class: %d, skill: %d}: %d,\n", k.class, k.skill, table[k])
	}
	b.WriteString("}\n")
	return format.Source([]byte(b.String()))
}

// TestToggleCoverTable checks toggle_cover_table.go against the datapack, or
// rewrites it with -update-toggle-cover.
func TestToggleCoverTable(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	want, err := renderToggleCover(loadBudgetData(t, dir).toggleCoverTable(t))
	if err != nil {
		t.Fatal(err)
	}
	if *updateToggleCover {
		if err := os.WriteFile(toggleCoverFile, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.ReadFile(toggleCoverFile); err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s is not the cover table of the datapack (err %v): run with -update-toggle-cover", toggleCoverFile, err)
	}
}
