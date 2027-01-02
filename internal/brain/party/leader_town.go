package party

import (
	"cmp"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The town a join member's trip to its bot leader goes to when no teleport lands
// in the leader's (#1720): the travel map's towns are gatekeeper spawns, and some
// only send their players out (Kurfa, Teranu Mardui).

// behindFor is how long the organizer keeps a member out of party range of its
// leader before it drops it (botparty's Policy.BehindFor).
const behindFor = 10 * time.Minute

// townForLeader is the town TripToBotLeader takes the member, standing at here
// by the town near, for its leader at at, whose nearest town is home. It is home
// when a teleport lands there. Else it is the town with a landing nearest the
// leader from which the walk to the leader plans, if the member walks that, and
// the way to its gatekeeper when one is in Spots.MaxTravel (farther out it
// recalls first), within behindFor at its speed; with no such town, home still,
// which plans no path (noTripTown). A hold other than holdNone plans nothing: the
// leader off the navigation, whose town the walk cannot pick, or the member walks on
// instead (holdWalkOn): it is by that town, or its walk to the leader is at most
// Spots.MaxTravel longer than the town's. That keeps a member on the walk from
// its landing in the party, its path leading through other towns' cells and far
// from every gatekeeper. It holds at any speed, ahead of behindFor: a member
// that restarted by that town after dying near its leader, the leader's last
// report still the spot, stays with a leader that restarts there too.
func (p *Party) townForLeader(here walk.NavPoint, at, home, near Point, now time.Time) (Point, tripHold) {
	if p.landsIn(home) {
		return home, holdNone
	}
	lead, ok := p.follow.d.Walker.Locate(at)
	if !ok {
		return Point{}, holdLeaderOffNav
	}
	town, dist, ok := p.landedTownToward(lead, at)
	if !ok {
		return home, holdNone
	}
	if town == near {
		return Point{}, holdWalkOn
	}
	if d, ok := p.spots.NavDistance(here, lead); ok && d <= dist+float64(p.p.Spots.MaxTravel) {
		return Point{}, holdWalkOn
	}
	if d, _ := p.gatekeepers(here.At, now); d >= 0 && d <= int(p.p.Spots.MaxTravel) {
		dist += float64(d)
	}
	if s := &p.w.Self; dist > float64(max(s.RunSpeed, s.WalkSpeed))*behindFor.Seconds() {
		return home, holdNone
	}
	return town, holdNone
}

// landedTownToward is the town of the travel map with a landing nearest at, in
// straight line, from which the walk to lead plans, and the walk's distance.
func (p *Party) landedTownToward(lead walk.NavPoint, at Point) (Point, float64, bool) {
	towns := slices.Clone(p.travelTowns())
	slices.SortFunc(towns, func(a, b Point) int { return cmp.Compare(botclient.Dist2D(at, a), botclient.Dist2D(at, b)) })
	for _, t := range towns {
		if !p.landsIn(t) {
			continue
		}
		if from, ok := p.locatePlace(t); ok {
			if d, ok := p.spots.NavDistance(from, lead); ok {
				return t, d, true
			}
		}
	}
	return Point{}, 0, false
}
