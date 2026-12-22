package walk

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// RouteClear reports whether the segment the last decision's walk is about to
// send and the rest of the walk's route after it each pass ok, segment by
// segment (docs/pvp/finding.md "Duel ground": every point of the M7 path): the
// check of a duel's chase against the duel ground, which pvp's MoveOK answers.
// It reads the walker's next segment and route tail, which GoTo has just set;
// a segment that is not on the route has no tail to check. Off (a nil walker): it
// passes.
func (w *Walker) RouteClear(ok func(from, to botclient.Point) bool) bool {
	if w == nil {
		return true
	}
	n := w.next
	if !ok(n.from, n.to) {
		return false
	}
	i := slices.Index(w.route, n.to)
	if i < 0 {
		return true
	}
	for ; i+1 < len(w.route); i++ {
		if !ok(w.route[i], w.route[i+1]) {
			return false
		}
	}
	return true
}
