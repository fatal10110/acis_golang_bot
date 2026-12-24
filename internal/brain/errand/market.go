package errand

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// What the market's visit to another player's store needs of the approach (#1163): the
// walk to a stand point within an arrival distance of its own, and the reason a walk
// the market ended itself is recorded under.

// CloseIn is the next segment toward a stand point of the visit's object in sight,
// within arrive of it: the approach's closeIn, whose arrival distance the NPC visits
// fix at 300 and a click on a player's store takes at the server's interact offset
// (the market's 100). It reports false once the bot may click, or when no stand point
// or walk there holds. The object must be in sight. A nil Visitor or Visit may click.
func (r *Visitor) CloseIn(v *Visit, arrive float64, now time.Time) (botclient.Action, bool) {
	if r == nil || v == nil {
		return botclient.Action{}, false
	}
	return r.closeIn(v, arrive, now)
}

// SetWhy sets why the visit's walk failed: the market ends a walk to a listing that is
// gone from the board with ReasonLost.
func (v *Visit) SetWhy(why Reason) {
	if v != nil {
		v.why = why
	}
}
