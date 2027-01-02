package party

// What a join member did while it was out of range of its bot leader (#1720): the
// organizer drops a member that stays farther than its party range for BehindFor, and
// no line said what stopped such a member. The member keeps the counters, sampled each
// decision (trackMember), and logs them once when its slot is taken away (Unparty).
// The unparty order names no reason, so behind_for tells a drop from a break
// (docs/parties/members.md, "The line of a member left behind").

import (
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	// behindRange is how far from its leader, in 3D, the organizer counts a member
	// as behind (botparty.DefaultPolicy's Range).
	behindRange = 1500
	// behindTrips is how many gatekeeper trips the record keeps the distances of.
	behindTrips = 4
	// behindNames is how many rules, and how many errands, the record times apart.
	behindNames = 8
	// followRule is the rule that walks a member to its leader.
	followRule = "follow"
)

// tally is the time under each of at most behindNames names, the rest in other. It
// is kept in place: adding allocates nothing.
type tally struct {
	names [behindNames]string
	times [behindNames]time.Duration
	other time.Duration
}

func (t *tally) add(name string, d time.Duration) {
	for i := range t.names {
		if t.names[i] == "" {
			t.names[i] = name
		}
		if t.names[i] == name {
			t.times[i] += d
			return
		}
	}
	t.other += d
}

// String is "name=1m5s ...", in the order first seen.
func (t *tally) String() string {
	var b []string
	for i, name := range t.names {
		if name != "" {
			b = append(b, name+"="+whole(t.times[i]))
		}
	}
	if t.other > 0 {
		b = append(b, "other="+whole(t.other))
	}
	return strings.Join(b, " ")
}

// behindLog is a join member's record since it was last in range of its leader, or
// since its slot named that leader.
type behindLog struct {
	leader string // "" with no join slot
	joined time.Time
	// since is when the member was last within behindRange of its leader's place,
	// joined until it was; at is the last sample.
	since, at time.Time
	inRange   bool // within it at least once since joined

	// The member at the last sample: the time to the next one is counted under it.
	pos         Point
	errand      string
	dead, fight bool
	rest        bool
	unseated    bool
	onTrip      bool

	deadFor, fightFor, restFor, unseatedFor time.Duration
	// stoodFor is the time alive and up in one place; routeFor, stuckFor and cutFor
	// are the time under rule "follow" with its walk under way, the same with the
	// walk ended unreachable, and on the way off cut off ground.
	stoodFor, routeFor, stuckFor, cutFor time.Duration
	rules, errands                       tally

	// lead is the leader's last known place and seenAt when it was known, zero for
	// never; anchor is the place its next move is measured from.
	lead, anchor Point
	seenAt       time.Time
	// distJoin is the first distance to the leader known since joined, distMin the
	// least since `since`, dist the latest; -1 unknown.
	distJoin, distMin, dist int32
	moves                   int
	moved                   int64
	// trips counts the leader's gatekeeper trips the member ended, tripDist the
	// distance to the leader before and after each (the last one overwrites).
	trips    int
	tripFrom int32
	tripDist [behindTrips][2]int32

	// held is why the last decision planned no trip to the leader (TripToBotLeader),
	// heldFor the time under each such return while the leader was farther than
	// Spots.MaxTravel.
	held    tripHold
	heldFor [holdCount]time.Duration
}

// restart clears the counters: the member is in range of its leader at now, or its
// slot has just named it.
func (b *behindLog) restart(now time.Time) {
	*b = behindLog{
		leader: b.leader, joined: b.joined, since: now, at: b.at, inRange: b.inRange,
		pos: b.pos, errand: b.errand, dead: b.dead, fight: b.fight, rest: b.rest, unseated: b.unseated, onTrip: b.onTrip,
		lead: b.lead, anchor: b.lead, seenAt: b.seenAt, distJoin: b.distJoin, distMin: -1, dist: b.dist, tripFrom: b.tripFrom,
	}
}

// trackBehind brings the record up to now for the leader the member's join slot
// names, "" with none. It runs every decision, ahead of the rules: the time since
// the last sample goes to the member as sampled then, and to the rule that decided
// then and the walk that rule left. A second call at one now changes nothing.
func (p *Party) trackBehind(name string, now time.Time) {
	b := &p.away
	if name != b.leader {
		*b = behindLog{leader: name, joined: now, since: now, distJoin: -1, distMin: -1, dist: -1, tripFrom: -1}
	}
	if name == "" {
		return
	}
	pos := p.w.Self.Position(now)
	if !b.at.IsZero() {
		p.countBehind(now.Sub(b.at), pos)
	}
	b.at, b.pos = now, pos
	b.dead, b.fight, b.rest = p.w.Self.Dead, p.inFight(now), p.w.Self.Sitting || p.follow.d.Rest.Resting()
	b.errand = p.errandName()
	seated := p.botJoinMember()
	b.unseated = !seated
	// A leader out of the window, ousted or not seated yet, keeps its last place.
	if seated {
		if at, seen, ok := p.mateAt(p.w.Party.LeaderID, now); ok {
			if b.seenAt.IsZero() {
				b.anchor = at
			}
			b.lead, b.seenAt = at, now
			if !seen {
				b.seenAt = p.w.Party.Members[p.w.Party.LeaderID].PosAt
			}
		}
	}
	if !b.seenAt.IsZero() {
		b.dist = distance(pos, b.lead)
		if b.distJoin < 0 {
			b.distJoin = b.dist
		}
		if d := distance(b.anchor, b.lead); d > behindRange {
			b.moves++
			b.moved += int64(d)
			b.anchor = b.lead
		}
	}
	switch on := p.PartyTrip(); {
	case on && !b.onTrip:
		b.onTrip, b.tripFrom = true, b.dist
	case !on && b.onTrip:
		b.onTrip = false
		b.tripDist[min(b.trips, behindTrips-1)] = [2]int32{b.tripFrom, b.dist}
		b.trips++
	}
	if seated && !b.seenAt.IsZero() && b.dist <= behindRange {
		b.inRange = true
		b.restart(now)
	} else if b.dist >= 0 && (b.distMin < 0 || b.dist < b.distMin) {
		b.distMin = b.dist
	}
}

// countBehind counts the dt that ended with the member at pos.
func (p *Party) countBehind(dt time.Duration, pos Point) {
	b := &p.away
	rule := ""
	if p.follow.d.Decision != nil {
		rule = p.follow.d.Decision()
	}
	if rule == followRule {
		switch {
		case p.follow.slot.stuck:
			b.stuckFor += dt
		case p.follow.slot.traveling:
			b.routeFor += dt
		}
	}
	if rule == "" {
		rule = "none"
	}
	b.rules.add(rule, dt)
	if p.spots.Leaving() {
		b.cutFor += dt
	}
	if b.dead {
		b.deadFor += dt
	}
	if b.fight {
		b.fightFor += dt
	}
	if b.rest {
		b.restFor += dt
	}
	if b.unseated {
		b.unseatedFor += dt
	}
	if b.errand != "" {
		b.errands.add(b.errand, dt)
	}
	if !b.seenAt.IsZero() && !p.inReach(b.pos, b.lead) {
		b.heldFor[b.held] += dt
	}
	if !b.dead && !b.rest && pos == b.pos {
		b.stoodFor += dt
	}
}

// inFight reports whether the bot attacks a target or is attacked at now.
func (p *Party) inFight(now time.Time) bool {
	if p.follow.d.Combat.EngagedOn() != 0 {
		return true
	}
	for id := range p.w.Attackers {
		if p.w.Attacking(id, now) {
			return true
		}
	}
	return false
}

// errandName is the first errand under way, "" for none. It reads the kernel's list
// and not the errand fact, which builds a list of the visits.
func (p *Party) errandName() string {
	if p.follow.d.Errands == nil {
		return ""
	}
	for _, e := range p.follow.d.Errands() {
		if e != nil && e.Active() {
			return e.Name()
		}
	}
	return ""
}

// logBehind writes the record of a join member that loses its slot out of range of its
// leader, as of the last decision, and drops the record: one line a join. A member in
// range then, or with no record, writes nothing.
func (p *Party) logBehind() {
	b := &p.away
	defer func() { *b = behindLog{} }()
	if b.leader == "" || !b.at.After(b.since) {
		return
	}
	posAge := ""
	if !b.seenAt.IsZero() {
		posAge = whole(b.at.Sub(b.seenAt))
	}
	trips := make([]string, 0, behindTrips)
	for _, d := range b.tripDist[:min(b.trips, behindTrips)] {
		trips = append(trips, strconv.Itoa(int(d[0]))+">"+strconv.Itoa(int(d[1])))
	}
	// The return that held the trip longest while the leader was far.
	held, longest := holdNone, time.Duration(0)
	for h := holdNone + 1; h < holdCount; h++ {
		if b.heldFor[h] > longest {
			held, longest = h, b.heldFor[h]
		}
	}
	p.info("party: unparty out of range of the bot leader",
		"leader", b.leader, "behind_for", whole(b.at.Sub(b.since)), "join_age", whole(b.at.Sub(b.joined)), "was_in_range", b.inRange,
		"dist_join", b.distJoin, "dist_min", b.distMin, "dist", b.dist, "leader_pos_age", posAge,
		"leader_moves", b.moves, "leader_moved", b.moved,
		"rules", b.rules.String(), "errands", b.errands.String(),
		"dead_for", whole(b.deadFor), "fight_for", whole(b.fightFor), "rest_for", whole(b.restFor), "unseated_for", whole(b.unseatedFor),
		"stood_for", whole(b.stoodFor), "route_for", whole(b.routeFor), "stuck_for", whole(b.stuckFor), "cut_for", whole(b.cutFor),
		"walk_failed", p.walkFailed(), "trips", b.trips, "trip_dists", strings.Join(trips, " "),
		"trip_held", holdNames[held], "trip_held_for", whole(longest))
}

// walkFailed is why the walker's last walk ended unreachable, "" when it did not.
func (p *Party) walkFailed() string {
	if p.follow.d.Walker == nil {
		return ""
	}
	return p.follow.d.Walker.Failed()
}

// whole is d to the second.
func whole(d time.Duration) string { return d.Round(time.Second).String() }

// distance is how far apart a and b are, in 3D as the organizer measures.
func distance(a, b Point) int32 {
	dx, dy, dz := float64(a.X)-float64(b.X), float64(a.Y)-float64(b.Y), float64(a.Z)-float64(b.Z)
	return int32(math.Sqrt(dx*dx + dy*dy + dz*dz))
}
