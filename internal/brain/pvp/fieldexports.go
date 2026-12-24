package pvp

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What the arena and the siege (docs/new-brain/arena.md, siege.md) read of pvp's
// arena ground and of the guard's Esc. Each is nil-safe.

// ArenaEdge is how far inside an arena the bot keeps (docs/pvp/guards.md "Arena
// edge"): the arena trip's walk ends past it, and the siege reads a battlefield
// the same way.
const ArenaEdge = arenaEdge

// ArenaAt is where pt stands in the travel map's arenas: the 1-based index of the
// arena polygon holding it (0 for none) and its distance to that arena's edge.
// Off: none.
func (p *Pvp) ArenaAt(pt Point) (arena int, edge float64) {
	if p == nil {
		return 0, 0
	}
	at := p.arenaAt(pt)
	return at.Arena, at.Edge
}

// ZoneEdge is the distance from pt to z's edge in the plane.
func ZoneEdge(z datapack.Zone, pt Point) float64 { return zoneEdge(z, pt) }

// EscHonoured reports whether an Esc for the damage cast in flight would still be
// honoured at now and none went out for it yet: the cast has landed, its hit is
// more than escLead away and the guard's one Esc per cast (escFor, set by every
// ActTargetCancel that goes out, whatever rule wrote it) is not spent. The arena
// edge's leave asks it before its own Esc. Off: no.
func (p *Pvp) EscHonoured(now time.Time) bool {
	if p == nil {
		return false
	}
	s := &p.w.Self
	return s.Landing(now) && now.Before(s.CastEnd().Add(-escLead)) && !p.guard.escFor.Equal(s.CastEnd())
}
