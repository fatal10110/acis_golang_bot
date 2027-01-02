package party

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// A member left behind by its leader's recall (#1732,
// docs/party-member-deaths.md). A bot party's leader raised beside a pack reads
// its Scroll of Escape (death's rule "leave"), and one nobody raised restarts in
// town: the members beside it stayed in the pack, and rule "follow" and the
// member's supply trip after a teleported leader rank below every rule that
// fights or rests, the trip never under attack.

// FollowsHome reports whether the bot, a join member of its bot party whose
// leader just teleported to landing, gets there by its own Scroll of Escape: the
// scroll lands in the town the leader landed in, and the bot stands outside that
// town. Not a bot on a gatekeeper trip, its leader's or its own: that trip takes
// it. The server lands every recall of a region in a place of the same town
// (network/restartpoint.go restartDestination). It is death's Hooks.FollowsHome.
// Off: false.
func (p *Party) FollowsHome(landing Point, now time.Time) bool {
	if !p.active() || !p.botJoinMember() || p.trip.Active() {
		return false
	}
	from := p.w.Self.Position(now)
	home := p.escapeTown(from)
	return home != nil && botclient.Dist2D(*home, landing) <= botclient.StoreTownRadius &&
		botclient.Dist2D(from, landing) > botclient.StoreTownRadius
}
