package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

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
// generated from the datapack by TestToggleCoverTable, holds for each class row
// and draining toggle the level from which a reference character of the class
// (the grade-typical gear of refGear, as in docs/mp-budget.md) covers it, the
// row's toggles taken in kit order, each one kept while the drains of those
// kept and its own stay within the regeneration; toggleNever when the row's
// last level does not. A class with no row of its own plays its parent's, as
// its build does (professionKit), so the lookup climbs to the first class with
// an entry; a toggle with no entry at all (not draining, a servitor's) is
// covered.
func toggleCovered(class, skill, level int32) bool {
	return coveredIn(toggleCoverFrom, class, skill, level)
}

// toggleNever is the level a class's regeneration covers a toggle from where
// no level of its row does, so that a bot that stays in the row past its last
// level (waiting for its transfer) does not turn it on either.
const toggleNever int32 = 127

// coveredIn is toggleCovered by table.
func coveredIn(table map[toggleKey]int32, class, skill, level int32) bool {
	for c := class; c >= 0; {
		if from, ok := table[toggleKey{c, skill}]; ok {
			return level >= from
		}
		parent, ok := datapack.ParentClass(c)
		if !ok {
			break
		}
		c = parent
	}
	return true
}
