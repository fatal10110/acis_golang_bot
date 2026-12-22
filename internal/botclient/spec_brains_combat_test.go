package botclient_test

import (
	"slices"
	"testing"
)

// The combat feature's specs for the new brain (docs/new-brain.md section 2):
// none is registered by the first half of the feature. Every spec tagged
// "combat" plays through the rows of the second half (critical, heal,
// outnumbered, attacked) or through a feature written after it, so the entry
// of this half carries the interim tag "combatcast", which no spec has; the
// second half's PR renames the tag to "combat" and registers them
// (registerSpecs, in this file).

// TestCombatCastTagHasNoSpec holds the interim tag to its meaning: a spec that
// carries it would be registered by no one until the tag is renamed.
func TestCombatCastTagHasNoSpec(t *testing.T) {
	for name, tags := range specTags(t) {
		if slices.Contains(tags, "combatcast") {
			t.Errorf("%s carries the interim tag of the first half of combat", name)
		}
	}
}
