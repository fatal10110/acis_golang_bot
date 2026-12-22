package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// What the gatekeeper trip reads of the spots (docs/new-brain.md section 5):
// the trip's search is above this package in the layer order and calls down.

// NavDistance is the walking distance from from to to in world units by the
// abstract graph, every door open and nothing refined (docs/navigation.md,
// "Distances for ranking"); false when to is not in from's SCC, the search ran
// out of its budget, or the feature is off or has no navigation.
func (s *Spots) NavDistance(from, to walk.NavPoint) (float64, bool) {
	if !s.active() || s.walker == nil || s.walker.Nav() == nil {
		return 0, false
	}
	return s.navDistance(from, to)
}

// Avoided reports whether spot i is avoided at now (a walk to it ended
// unreachable, a death or a refusal taught it). False for a feature that is off.
func (s *Spots) Avoided(i int, now time.Time) bool {
	return s.active() && s.visit.avoid.Held(i, now)
}

// OpenFights starts the memo of one pick's pack fights at now when none is
// running and reports whether it did: only that caller closes it
// (CloseFights). A trip search inside a pick shares the pick's. False for a
// feature that is off.
func (s *Spots) OpenFights(now time.Time) bool {
	return s.active() && s.openFights(now)
}

// CloseFights ends the memo OpenFights started.
func (s *Spots) CloseFights(opened bool) {
	if s.active() {
		s.closeFights(opened)
	}
}

// RetryAt sets when the bot may look for a spot again after finding none (the
// retry a pick that found no spot sets): the zero time is at once. A trip's
// landing sets it so, and a fare call that failed sets it to now. Nothing for
// a feature that is off.
func (s *Spots) RetryAt(at time.Time) {
	if s.active() {
		s.visit.retryAt = at
	}
}
