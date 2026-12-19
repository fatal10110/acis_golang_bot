package botclient

import "testing"

// The seam of the toggle cover specs (spec_toggle_cover_test.go): the class
// and the toggles they play, and the switch of the cover table.

// A warrior, a gladiator and their combat toggles.
const (
	ClassWarrior       = classWarrior
	ClassGladiator     = classGladiator
	SkillAccuracy      = skillAccuracy
	SkillViciousStance = skillViciousStance
	SkillWarFrenzy     = skillWarFrenzy
)

// AddTrainer makes npcID a trainer of class on m (the fixture map knows
// the mystics' only).
func AddTrainer(m *TravelMap, class, npcID int32) {
	m.trainers[class] = append(m.trainers[class], npcID)
}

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
