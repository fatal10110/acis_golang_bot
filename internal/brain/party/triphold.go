package party

// Why a decision of TripToBotLeader planned no trip (#1720), and what it keeps of
// a leader that lay dead: its reported place is its corpse's.

import "time"

// tripHold is the return that ended one decision of TripToBotLeader; holdNone is a
// trip planned or the party left.
type tripHold uint8

const (
	holdNone         tripHold = iota
	holdDead                  // the member lies dead
	holdNoMap                 // no travel map
	holdUnseated              // not a join member of its bot party
	holdFollowing             // on its leader's trip
	holdOwnTrip               // on a trip of its own
	holdSupply                // on a supply trip
	holdArena                 // on an arena trip
	holdCarried               // carried: its leader takes it
	holdLeaderLost            // its leader is lost (rule "leader")
	holdNoReport              // its leader is in sight, or not reported
	holdStale                 // its leader stood up, its report is still the corpse's
	holdOnFoot                // its leader is in walking reach
	holdNoTown                // no town
	holdSameTown              // the town nearest its leader is nearest itself too
	holdTownOnFoot            // that town is in walking reach
	holdNoWalker              // no navigation
	holdOffNav                // the member is off the navigation
	holdLeaderOffNav          // the leader is, and no teleport lands in its town
	holdWalkOn                // it walks on from a town short of the leader's
	holdRecall                // its recall is due or being cast
	holdGap                   // within Travel.Gap of its last trip
	holdLeaderDead            // it would leave, and its leader lies dead
	holdCount
)

// holdNames name the holds in the line of a member left behind.
var holdNames = [holdCount]string{
	holdDead: "dead", holdNoMap: "no_map", holdUnseated: "unseated", holdFollowing: "on_leader_trip",
	holdOwnTrip: "on_own_trip", holdSupply: "supply_trip", holdArena: "arena_trip", holdCarried: "carried",
	holdLeaderLost: "leader_lost", holdNoReport: "no_report", holdStale: "stale_place", holdOnFoot: "on_foot",
	holdNoTown: "no_town", holdSameTown: "same_town", holdTownOnFoot: "town_on_foot", holdNoWalker: "no_walker",
	holdOffNav: "off_nav", holdLeaderOffNav: "leader_off_nav", holdWalkOn: "walk_on", holdRecall: "recall",
	holdGap: "gap", holdLeaderDead: "leader_dead",
}

// corpseWatch is what a join member keeps of its bot leader's death.
type corpseWatch struct {
	// downAt is the last decision that found the leader dead in the party window,
	// the zero time before one: a position reported no later is its corpse's.
	downAt time.Time
	// retry spaces the searches of a member that would leave while the leader lies
	// dead.
	retry time.Time
}

// keepForDead holds a leave the member would take while its leader lies dead: the
// place it found no trip to is a corpse's, and it searches again townTripRetry on.
func (p *Party) keepForDead(now time.Time) tripHold {
	p.follow.corpse.retry = now.Add(townTripRetry)
	return holdLeaderDead
}
