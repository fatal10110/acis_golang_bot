package botclient

import (
	"slices"
	"testing"
)

// TestHunterRuleRows checks the rows of the decision table (playRules) the
// hunter plays: the 27 rows of the hunting core (docs/composition.md, "rule
// rows by feature"), in table order. Beside them only the rows decide runs
// whatever the set holds are reached ("duel", "siege leave", "store"), each of
// which checks the set itself. storeRules, the table of an open store, is
// not reached: a hunter opens none.
func TestHunterRuleRows(t *testing.T) {
	core := []string{
		"dead", "prompt", "command", "stay", "critical", "heal", "outnumbered", "attacked", "guard", "sweep",
		"corpse", "servitor", "summon", "chat", "shots", "overweight", "overweight hold", "loot", "recover",
		"rest", "rebuff", "buffpotion", "travel", "spot", "farm", "goal", "idle",
	}
	p := HunterPersona()
	var rows, others []string
	for _, r := range playRules {
		switch {
		case p.Has(r.feature):
			rows = append(rows, r.name)
		case r.always:
			others = append(others, r.name)
		}
	}
	slices.Sort(core)
	slices.Sort(rows)
	slices.Sort(others)
	if !slices.Equal(rows, core) {
		t.Errorf("hunter rows %q, want %q", rows, core)
	}
	if want := []string{"duel", "siege leave", "store"}; !slices.Equal(others, want) {
		t.Errorf("rows run without their feature %q, want %q", others, want)
	}
}
