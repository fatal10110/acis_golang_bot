package pvp

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Duel ground (docs/pvp/finding.md "Duel ground"): the server cancels a duel
// whose duellist stands in a peace, siege or PvP zone, or strays more than 2000
// from its opponent (character_duel.go InDuelBlockedZone), so from the
// countdown to the end the bot's own moves keep duelEdge off such ground and
// within duelLeash of its opponent, and it stops the server's follow before it
// walks the bot there. The ground sends nothing: what it answers is read by the
// guards' disengage move, which the frame pacer bounds.
const (
	duelEdge  = 100
	duelLeash = 1800
	// groundSample is the spacing of the points a move's straight segment is
	// checked at.
	groundSample = 20
	// duelClear is how far a duel stays clear of an aggressive monster's aggro
	// range (docs/pvp/finding.md "Clear of monsters").
	duelClear = 300
)

// zoneDist is the plane distance from p to z's edge, negative inside z.
func zoneDist(z datapack.Zone, p Point) float64 {
	if z.Contains(p.X, p.Y, z.MinZ()) || z.Contains(p.X, p.Y, z.MaxZ()) {
		return -zoneEdge(z, p)
	}
	return zoneEdge(z, p)
}

// groundDist is the plane distance from p to the nearest ground a duellist may
// not stand on (negative inside it): every peace, town, Derby track and arena
// zone, and every siege zone but those holding from, the bot's own spot (a
// running siege is invisible from outside). Without a travel map nothing is
// forbidden.
func (p *Pvp) groundDist(pt, from Point) float64 {
	d := math.Inf(1)
	if p.travel() == nil {
		return d
	}
	zs := p.travel().Zones()
	for _, set := range [...][]datapack.Zone{zs.Peace, zs.Towns, zs.DerbyTracks, zs.Arenas} {
		for _, z := range set {
			d = min(d, zoneDist(z, pt))
		}
	}
	for _, z := range zs.Sieges {
		if !z.Contains(from.X, from.Y, from.Z) {
			d = min(d, zoneDist(z, pt))
		}
	}
	return d
}

// segmentNear reports whether a point of the straight segment from from to to,
// every groundSample, comes within duelEdge of forbidden ground.
func (p *Pvp) segmentNear(from, to Point) bool {
	n := int(math.Ceil(math.Sqrt(float64(dist2(from, to))) / groundSample))
	for i := 0; i <= n; i++ {
		t := 1.0
		if n > 0 {
			t = float64(i) / float64(n)
		}
		pt := Point{X: from.X + int32(math.Round(t*float64(to.X-from.X))), Y: from.Y + int32(math.Round(t*float64(to.Y-from.Y))), Z: from.Z}
		if p.groundDist(pt, from) < duelEdge {
			return true
		}
	}
	return false
}

// groundOK reports whether the bot may step from from to to at now (outside a
// duel always): every point of the step keeps duelEdge off forbidden ground, or,
// from a spot already within duelEdge of it, the step leads out; and its end
// stays within duelLeash of the opponent's last position.
func (p *Pvp) groundOK(from, to Point, now time.Time) bool {
	if !p.InDuel(now) {
		return true
	}
	if o := p.w.Object(p.DuelOpponent(now)); o != nil && dist2(to, o.Position(now)) > duelLeash*duelLeash {
		return false
	}
	if d := p.groundDist(from, from); d < duelEdge {
		return p.groundDist(to, from) > d
	}
	return !p.segmentNear(from, to)
}

// AggroDisc is an aggressive monster's duel clearance: where it stands (At) and
// its aggro range plus duelClear (R).
type AggroDisc struct {
	At Point
	R  int64
}

// AggroDiscs are the clearances at now of the aggressive monsters in sight
// (docs/pvp/finding.md "Clear of monsters"): every live, attackable NPC but a
// summon whose template has an aggro range. Playerhunting's clear-of-monsters
// check reads the same discs. Off, or without a travel map: none.
func (p *Pvp) AggroDiscs(now time.Time) []AggroDisc {
	if p == nil || p.travel() == nil {
		return nil
	}
	var ds []AggroDisc
	for _, o := range p.w.Objects {
		if o.Kind != botclient.KindNPC || o.Dead || o.Summon || !o.Attackable {
			continue
		}
		if r := int64(p.travel().AggroOf(o.NPCID)); r > 0 {
			ds = append(ds, AggroDisc{At: o.Position(now), R: r + duelClear})
		}
	}
	return ds
}

// clearMargin is how far pt stands outside the nearest of ds (negative or zero
// inside one), +Inf with none.
func clearMargin(pt Point, ds []AggroDisc) float64 {
	m := math.Inf(1)
	for _, d := range ds {
		m = min(m, math.Sqrt(float64(dist2(pt, d.At)))-float64(d.R))
	}
	return m
}

// clearOK reports whether the bot may step from from to to at now (outside a
// duel always) by the monster clearance (docs/pvp/finding.md "Clear of
// monsters"): the straight segment keeps out of every aggressive monster's aggro
// range plus duelClear, or, from a spot already inside one, the step ends
// further out.
func (p *Pvp) clearOK(from, to Point, now time.Time) bool {
	if !p.InDuel(now) {
		return true
	}
	ds := p.AggroDiscs(now)
	if m := clearMargin(from, ds); m <= 0 {
		return clearMargin(to, ds) > m
	}
	for _, d := range ds {
		if segmentDist(float64(d.At.X), float64(d.At.Y), float64(from.X), float64(from.Y), float64(to.X), float64(to.Y)) <= float64(d.R) {
			return false
		}
	}
	return true
}

// DuelGround reports whether the bot may step from from to to at now by the
// duel's ground: outside a duel always, else the step keeps off forbidden ground
// (groundOK) and clear of aggressive monsters (clearOK). It is Hooks.DuelGround,
// which arena.go's MoveOK and the kite's stand point read. Off: yes.
func (p *Pvp) DuelGround(from, to Point, now time.Time) bool {
	return p == nil || p.groundOK(from, to, now) && p.clearOK(from, to, now)
}

// followBlocked reports whether the server's follow from from toward to would
// leave the duel's ground or clearance at now: the straight segment comes within
// duelEdge of forbidden ground or fails clearOK.
func (p *Pvp) followBlocked(from, to Point, now time.Time) bool {
	return p.segmentNear(from, to) || !p.clearOK(from, to, now)
}

// DuelHeld reports whether the server's follow toward duel opponent id would
// walk the bot onto forbidden ground or into a monster's clearance at now: the
// bot stands within duelEdge of forbidden ground, or the straight segment to id
// comes within duelEdge of it or fails clearOK. The bot then sends no swing or
// cast it would walk for (docs/pvp/finding.md "The server's follow"). The
// server's follow path is its own: the straight segment is the bot's model of
// it. Off: no.
func (p *Pvp) DuelHeld(id int32, now time.Time) bool {
	if p == nil || !p.InDuel(now) || id != p.DuelOpponent(now) {
		return false
	}
	o := p.w.Object(id)
	if o == nil {
		return false
	}
	from := p.w.Self.Position(now)
	return p.groundDist(from, from) < duelEdge || p.followBlocked(from, o.Position(now), now)
}

// DuelGroundStop reports whether the bot must drop its intention on duel
// opponent id at now; intent is whether the guards' intention is on id (the
// rule's own memory, guardState.intent). It does when the bot stands within
// duelEdge of forbidden ground, or id is out of its reach and the straight
// segment to it or to the end of its walk comes within duelEdge of it or crosses
// an aggressive monster's clearance (followBlocked), or the bot's own leg's
// destination comes within duelEdge of it. It is Hooks.DuelGroundStop. Off: no.
func (p *Pvp) DuelGroundStop(id int32, intent bool, now time.Time) bool {
	if p == nil || !intent || !p.InDuel(now) || id != p.DuelOpponent(now) {
		return false
	}
	s := &p.w.Self
	from := s.Position(now)
	if p.groundDist(from, from) < duelEdge {
		return true
	}
	if p.MeleeInRange(id, now) {
		return false
	}
	if s.Moving(now) && p.groundDist(s.Move().To(), from) < duelEdge {
		return true
	}
	// The follow walks the bot after the opponent along its path: a walk toward
	// ground near forbidden stops as soon as it is seen.
	if o := p.w.Object(id); o != nil && o.Moving(now) && p.followBlocked(from, o.Move().To(), now) {
		return true
	}
	return p.DuelHeld(id, now)
}
