package walk

import (
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// A follower's leader across the map is often past what one search routes (walkBudget), and
// every Repath step of its is a new slot: the same search fails again, the hierarchy route and
// then the swim route, about 0.45 s of a core each. The walker keeps the last such failure and,
// for a follow plan that would repeat it, runs the hierarchy search alone (#1613;
// docs/walking.md, "Follower and moving destinations"). The hierarchy search runs as ever: a
// goal a few hundred units from a failed one often has a route, so no walk is refused.

const (
	// followFar is how far from the bot, horizontally, a follower's goal is at
	// least for its failed swim search to be kept.
	followFar = 20000
	// followFarShare: a goal that moved at most one followFarShare-th of the
	// failed way from the failed goal is the same goal still.
	followFarShare = 8
)

// farFailure is a follow plan from from to the far goal to whose hierarchy
// search ran out of budget and whose swim search then found no way, at at,
// with the door table's change count doors and the swim limit swim; the zero
// value, its at long past, is none.
type farFailure struct {
	from, to botclient.Point
	doors    uint64
	swim     float64
	at       time.Time
}

// swimFailed reports whether the swim search of a follow plan from pos to the
// walk's destination at now would repeat the kept failure: within walkRetry of
// it, with no door changed since and the swim limit not grown, from within
// movingSegment of where it started, to a goal that moved little against the
// way there.
func (w *Walker) swimFailed(pos botclient.Point, doors uint64, now time.Time) bool {
	f := &w.far
	return now.Sub(f.at) < walkRetry && f.doors == doors && w.plan.Swim <= swimRegrow*f.swim &&
		horizontal2(pos, f.from) <= movingSegment*movingSegment &&
		horizontal2(w.dest, f.to)*followFarShare*followFarShare <= horizontal2(f.from, f.to)
}

// keepFar keeps the failure of the swim search a follow plan from pos (from on
// the geodata) just ran, when the goal is far and the search did run: it runs
// only with water near the way (walker.swimRoute). One refused for no swim
// limit leaves a kept limit of zero, which no swim limit above zero repeats.
func (w *Walker) keepFar(pos botclient.Point, from location.Location, doors uint64, now time.Time) {
	if horizontal2(pos, w.dest) >= followFar*followFar && w.nav.Water.Near(from, toLoc(w.dest), walkSwimNear) {
		w.far = farFailure{from: pos, to: w.dest, doors: doors, swim: w.plan.Swim, at: now}
	}
}
