package botclient

// toggleKey names a combat toggle of a class.
type toggleKey struct{ class, skill int32 }

// toggleCovered reports whether a class's regeneration at level covers the
// MP the combat toggle skill drains (#1240). The drain of a toggle is
// ManaDamOverTime, one Value every Time seconds while it is on, over the
// MPAbove it stays on from; where the regeneration of a standing character
// (its fight's posture) does not cover the drains of the toggles on, each
// cycle burns the pool down to MPAbove and the bot rests for it. Such a toggle
// is not turned on at engage (toggleCast). The brain does not read its
// regeneration (UserInfo and StatusUpdate do not carry it): toggleCoverFrom,
// generated from the datapack by TestToggleCoverTable, holds for each class and
// draining toggle the level from which a reference character of the class
// (the grade-typical gear of refGear, as in docs/mp-budget.md) covers it, the
// row's toggles taken in kit order, each one kept while the drains of those
// kept and its own stay within the regeneration. A toggle with no entry (not
// draining, a servitor's, or covered from its first level) is covered.
func toggleCovered(class, skill, level int32) bool {
	return coveredIn(toggleCoverFrom, class, skill, level)
}

// coveredIn is toggleCovered by table.
func coveredIn(table map[toggleKey]int32, class, skill, level int32) bool {
	return level >= table[toggleKey{class, skill}]
}
