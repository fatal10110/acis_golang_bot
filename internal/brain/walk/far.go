package walk

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// A follower's leader across the map is often past what one search routes (walkBudget), and
// every Repath step of its is a new slot: the same search fails again, the cell route and then
// the swim route, about 0.9 s of a core together. The walker keeps the last such failure and
// refuses, without searching, a follow walk that would repeat it (#1613;
// docs/walking.md, "Follower and moving destinations").

const (
	// followFar is how far from the bot, horizontally, a follower's goal is at
	// least for its search that ran out of budget to be kept.
	followFar = 20000
	// followFarShare: a goal that moved at most one followFarShare-th of the
	// failed way from the failed goal is the same goal still.
	followFarShare = 8
)

// farFailure is a follow search from from to the far goal to that ran out of
// budget at at, with the door table's change count doors; the zero value, its
// at long past, is none. refused is set once a walk was refused as its repeat.
type farFailure struct {
	from, to botclient.Point
	doors    uint64
	at       time.Time
	refused  bool
}

// repeats reports whether a follow search from pos to the walk's destination
// at now would repeat f: within walkRetry of it, with no door changed since,
// from within movingSegment of where it started, to a goal that moved little
// against the way there.
func (w *Walker) repeats(f farFailure, pos botclient.Point, now time.Time) bool {
	return now.Sub(f.at) < walkRetry && f.doors == w.nav.DoorChanges() &&
		horizontal2(pos, f.from) <= movingSegment*movingSegment &&
		horizontal2(w.dest, f.to)*followFarShare*followFarShare <= horizontal2(f.from, f.to)
}

// SearchOwed reports that the walker refused a follow walk without searching
// and that its search may run at now: a follower whose leader stands since has
// no other reason to ask for it again.
func (w *Walker) SearchOwed(now time.Time) bool {
	return w.far.refused && now.Sub(w.far.at) >= walkRetry
}
