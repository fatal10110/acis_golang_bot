package botclient

import "testing"

// The seam of the toggle cover specs (spec_toggle_cover_test.go): the class
// and the toggles they play, and the switch of the cover table.

// A warrior and two of its combat toggles.
const (
	ClassWarrior       = classWarrior
	SkillAccuracy      = skillAccuracy
	SkillViciousStance = skillViciousStance
)

// NoToggleCover plays the rest of t with every combat toggle covered, as the
// rows' own tests do, for a spec of something else a toggle is part of.
func NoToggleCover(t *testing.T) { noToggleCover(t) }

// shippedToggleCover is the cover table as generated: the tests that empty
// toggleCoverFrom (noToggleCover) leave it to the budget, which prices it.
var shippedToggleCover = toggleCoverFrom

// noToggleCover empties the cover table until t ends: every toggle is covered.
func noToggleCover(t *testing.T) {
	t.Helper()
	old := toggleCoverFrom
	toggleCoverFrom = nil
	t.Cleanup(func() { toggleCoverFrom = old })
}
