package party

// What a join member's death record says of its leader (#1732): a third of a
// night's deaths were members holding no spot, and the record of the death named
// neither the leader, how far off it was, nor what the walk was for.

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The walk of a join member's death record.
const (
	walkWith      = "with"      // within GatherRange of its leader
	walkBehind    = "behind"    // farther, after it stood within it this life
	walkReturning = "returning" // farther, and not within it since its last death of this join
	walkJoining   = "joining"   // farther, and not within it since the join
)

// memberWalk is where the bot has stood against the leader its join slot names.
type memberWalk struct {
	leader string    // "" with no join slot
	joined time.Time // the first decision that found the slot naming leader
	seated time.Time // since when the bot has been in a party under it; zero while not
	// near is set once the bot stands within GatherRange of the leader alive, and
	// cleared by its death; ever stays set for as long as the join does.
	near, ever bool
	died       bool // died since the join
}

// trackMember brings the member's walk up to now: the leader its join slot names,
// since when it is seated under one, and whether it stands with it.
func (p *Party) trackMember(now time.Time) {
	slot, m := p.slot(), &p.member
	name := ""
	if slot.Kind == botclient.CommandJoin {
		name = slotLeader(slot)
	}
	if name != m.leader {
		*m = memberWalk{leader: name, joined: now}
	}
	if name == "" {
		return
	}
	if !p.botJoinMember() {
		m.seated = time.Time{}
		return
	}
	if m.seated.IsZero() {
		m.seated = now
	}
	// A corpse beside its leader has not walked back to it: the rules run while dead.
	if at, _, ok := p.mateAt(p.w.Party.LeaderID, now); ok && !p.w.Self.Dead && p.withLeader(at, now) {
		m.near, m.ever = true, true
	}
}

// withLeader reports whether the bot stands within GatherRange of at.
func (p *Party) withLeader(at Point, now time.Time) bool {
	r := int64(p.p.Lead.WithDefaults().GatherRange)
	return sqDist(p.w.Self.Position(now), at) <= r*r
}

// MemberDeath is what the record of the bot's death at now adds for a join member
// of a bot party, nil with no join slot: the leader the slot names, how far off it
// was (-1 unknown) and how old that position is (zero in sight), for how long the
// slot has named it and the bot has been seated under it, whether it ever stood
// with it, and the walk. The death ends the standing with the leader, so it is read
// once a death. It is death's Hooks.MemberWalk. Off: nil.
func (p *Party) MemberDeath(now time.Time) []any {
	if !p.active() {
		return nil
	}
	p.trackMember(now)
	m := &p.member
	if m.leader == "" {
		return nil
	}
	dist, age, seated := -1, "", ""
	with := false
	if !m.seated.IsZero() {
		seated = sinceWhole(m.seated, now)
		id := p.w.Party.LeaderID
		if at, seen, ok := p.mateAt(id, now); ok {
			dist, with = int(math.Sqrt(float64(sqDist(p.w.Self.Position(now), at)))), p.withLeader(at, now)
			age = "0s"
			if !seen {
				age = sinceWhole(p.w.Party.Members[id].PosAt, now)
			}
		}
	}
	walk := walkJoining
	switch {
	case with:
		walk = walkWith
	case m.near:
		walk = walkBehind
	case m.died:
		walk = walkReturning
	}
	ever := m.ever
	m.near, m.died = false, true
	return []any{
		"join_leader", m.leader, "leader_dist", dist, "leader_pos_age", age,
		"join_age", sinceWhole(m.joined, now), "seated_age", seated, "was_with_leader", ever, "walk", walk,
	}
}

// sinceWhole is how long before now at was, to the second.
func sinceWhole(at, now time.Time) string { return now.Sub(at).Round(time.Second).String() }
