package party

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The gather of a leader at its spot (docs/parties/spots.md): it holds its next farm
// target for a bot member behind it, or for a buff of a buffer member due on the
// party, each at most GatherWait. This is the port of gathering, gatherHold,
// holdSince, memberBehind and botsBehind of partyspot.go. The leader's gather before
// its gatekeeper teleport is the trip's (Hooks.GatherHold, which writes the trip's
// own clock), and a member's pull holds for the same lag (follow's
// FollowHooks.BotsBehind).

// sqDist is the squared horizontal distance between two points.
func sqDist(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}

// Gathering reports whether the leader at its spot holds its next farm target for a
// bot member behind (memberBehind), or for a buff of a buffer member due on the
// party (#949): each at most GatherWait from when it began, on a clock of its own
// (each due buff on its own, so a buff that never lands ends only its own hold).
// It is farming's Hooks.Gathering, a fact. Off: false.
func (p *Party) Gathering(now time.Time) bool {
	if !p.active() {
		return false
	}
	s := &p.side
	behind := s.holdSince(s.memberBehind(now), &s.gatherSince, now)
	var due []partybuffer.Key
	if slot := p.slot(); view.LeadsBotParty(p.w, slot) {
		due = s.p.follow.d.PartyBuffer.SlotBuffsDue(slot, now)
	}
	return s.p.follow.d.PartyBuffer.BuffHold(due, &s.buffSince, now) || behind
}

// GatherHold reports whether the leader holds for a bot member behind, at most
// GatherWait from since, when it fell behind: at its gatekeeper before its
// teleport (trip's Hooks.GatherHold, which passes the trip's own clock and has the
// hold write it). since is cleared once none is. Off: false.
func (p *Party) GatherHold(since *time.Time, now time.Time) bool {
	if !p.active() || since == nil {
		return false
	}
	return p.side.holdSince(p.side.memberBehind(now), since, now)
}

// holdSince reports whether a gather hold runs at now: a member is behind, at most
// GatherWait from since, when it fell behind; since is cleared once none is.
func (s *spotSide) holdSince(behind bool, since *time.Time, now time.Time) bool {
	if !behind {
		*since = time.Time{}
		return false
	}
	if since.IsZero() {
		*since = now
	}
	return now.Sub(*since) < s.p.p.Lead.WithDefaults().GatherWait
}

// memberBehind reports whether a living bot member of the party the bot leads is
// farther from it than GatherRange and no farther than FarAway (BotsBehind).
func (s *spotSide) memberBehind(now time.Time) bool {
	p := s.p
	slot := p.slot()
	return view.LeadsBotParty(p.w, slot) && s.botsBehind(slot, p.w.Self.Position(now), now)
}

// BotsBehind reports whether a living party member slot names is farther from from
// than GatherRange, a buffer (partybuffer.BufferMate) than its reach (#949), and no
// farther than FarAway: where it is in sight, else where it was last reported
// (PartyMemberPosition, every 12 s). A member neither in sight nor reported yet, or
// dead, holds nothing. It is follow's FollowHooks.BotsBehind: a member holds its
// fresh pulls the way its leader holds its farm target. Off: false.
func (p *Party) BotsBehind(slot Command, from Point, now time.Time) bool {
	return p.active() && p.side.botsBehind(slot, from, now)
}

func (s *spotSide) botsBehind(slot Command, from Point, now time.Time) bool {
	p := s.p
	pol := p.p.Lead.WithDefaults()
	far := int64(pol.FarAway) * int64(pol.FarAway)
	for id, m := range p.w.Party.Members {
		if !slotNames(slot, m.Name) || m.HP <= 0 {
			continue
		}
		near := int64(pol.GatherRange)
		if partybuffer.BufferMate(m) {
			near = min(near, partybuffer.BuffReachRange)
		}
		near *= near
		pos := m.Pos
		if o := p.w.Objects[id]; o != nil {
			if o.Dead {
				continue
			}
			pos = o.Position(now)
		} else if m.PosAt.IsZero() {
			continue
		}
		if d := sqDist(from, pos); d > near && d <= far {
			return true
		}
	}
	return false
}

// Left ends the gather's clocks when the bot gives its spot up (spots'
// Hooks.Left, chained by the entry after farming's: the present leaveSpot cleared
// gatherSince and buffSince with the idle stretch). Off: nothing.
func (p *Party) Left() {
	if p == nil {
		return
	}
	p.side.gatherSince, p.side.buffSince = time.Time{}, nil
}
