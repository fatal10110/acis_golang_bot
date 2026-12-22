package pvp

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// arenaEdge is how far inside an arena the bot keeps (docs/pvp/guards.md
// "Arena edge").
const arenaEdge = 150

// arenaPos is where a point stands in the arenas: the 1-based index of the
// arena polygon holding it (0 for none) and its distance to that arena's
// edge, what the guards' arena-edge rule reads (X4b).
type arenaPos struct {
	Arena int
	Edge  float64
}

// arenaAt is where pt stands in the travel map's arenas.
func (p *Pvp) arenaAt(pt Point) arenaPos {
	if p.travel() == nil {
		return arenaPos{}
	}
	for i, z := range p.travel().Zones().Arenas {
		if z.Contains(pt.X, pt.Y, pt.Z) {
			return arenaPos{Arena: i + 1, Edge: zoneEdge(z, pt)}
		}
	}
	return arenaPos{}
}

// InArena reports whether the bot stands in an arena at now. Off: no.
func (p *Pvp) InArena(now time.Time) bool {
	return p != nil && p.arenaAt(p.w.Self.Position(now)).Arena != 0
}

// SameArena reports whether player id stands in the arena the bot stands in at
// now: attackable without force there (character_social.go
// SocialWithoutForce). Combat's Hooks.SameArena. Off: no.
func (p *Pvp) SameArena(id int32, now time.Time) bool {
	if p == nil {
		return false
	}
	o := p.w.Object(id)
	if o == nil || o.Kind != botclient.KindPlayer {
		return false
	}
	a := p.arenaAt(p.w.Self.Position(now)).Arena
	return a != 0 && p.arenaAt(o.Position(now)).Arena == a
}

// MoveOK reports whether the bot may step from from to to at now: inside an
// arena the step ends at least arenaEdge inside (or, from closer, further
// in), and in a duel it keeps off forbidden ground and clear of aggressive
// monsters (the duel ground's DuelGround): combat's Hooks.MoveOK. Off: yes.
func (p *Pvp) MoveOK(from, to Point, now time.Time) bool {
	if p == nil {
		return true
	}
	if own := p.arenaAt(from); own.Arena != 0 {
		at := p.arenaAt(to)
		if at.Arena != own.Arena || at.Edge < arenaEdge && at.Edge <= own.Edge {
			return false
		}
	}
	return p.duelGround(from, to, now)
}

// zoneEdge is the distance from pt to z's edge in the plane.
func zoneEdge(z datapack.Zone, pt Point) float64 {
	x, y := float64(pt.X), float64(pt.Y)
	edge := math.Inf(1)
	for i, a := range z.Ring {
		n := z.Ring[(i+1)%len(z.Ring)]
		edge = min(edge, segmentDist(x, y, float64(a.X), float64(a.Y), float64(n.X), float64(n.Y)))
	}
	return edge
}

// segmentDist is the distance from (x, y) to the segment (ax, ay)-(bx, by).
func segmentDist(x, y, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = max(0, min(1, ((x-ax)*dx+(y-ay)*dy)/l))
	}
	return math.Hypot(x-(ax+t*dx), y-(ay+t*dy))
}
