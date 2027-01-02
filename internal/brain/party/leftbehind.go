package party

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// landingSlack is how far from a restart place the server puts a character that
// lands there: it adds up to 20 on each axis (network/restartpoint.go
// restartTeleportOffset).
const landingSlack = 100

// A member left behind by its leader's recall (#1732,
// docs/party-member-deaths.md). A bot party's leader raised beside a pack reads
// its Scroll of Escape (death's rule "leave"), and one nobody raised restarts in
// town: the members beside it stayed in the pack, and rule "follow" and the
// member's supply trip after a teleported leader rank below every rule that
// fights or rests, the trip never under attack.

// FollowsHome reports whether the bot, a join member of its bot party whose
// leader just teleported to landing, gets there by its own Scroll of Escape: it
// stands outside every town, and the landing is in the town its scroll takes it
// to (TownOf, as ChaseRecall reads it) or is one of the places its scroll may
// land it in (Trip.LandingPlaces: the server draws one, and many lie past the
// town's circle and its zone; Rune's lie by two gatekeepers). Not a bot on a
// gatekeeper trip, its leader's or its own: that trip takes it. It is death's
// Hooks.FollowsHome. Off: false.
func (p *Party) FollowsHome(landing Point, now time.Time) bool {
	if !p.active() || !p.botJoinMember() || p.trip.Active() || p.inTown(now) {
		return false
	}
	from := p.w.Self.Position(now)
	home := p.escapeTown(from)
	if home == nil {
		return false
	}
	if town, ok := p.TownOf(landing); ok && town == *home {
		return true
	}
	places, ok := p.trip.LandingPlaces(from)
	return ok && slices.ContainsFunc(places, func(at location.Location) bool {
		return botclient.Dist2D(Point{X: int32(at.X), Y: int32(at.Y)}, landing) <= landingSlack
	})
}
