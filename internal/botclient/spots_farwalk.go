package botclient

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The far walk (#915): a solo bot with no spot of its level within Wander,
// no trip its adena pays and no fallback walks to one past Wander, but only
// along a route the walker would take (Hierarchy.Route) that passes no
// aggressive spot whose monsters outlevel it. The unchecked far walk #905
// tried killed a level 1 elf 7,000 units out of Gludio (an aggressive level
// 19 monster); its route crossed exactly such a spot.

const (
	// farRoutes is how many far spots without a verdict claimFar routes in
	// one pick at most, nearest first: the next picks (spotRetry) route the
	// next ones.
	farRoutes = 3
	// farReuse is how far, in straight line, the bot may stand from where a
	// far route was planned for its verdict to stand.
	farReuse = 2000
)

// farRoute is the verdict on the walk to one far spot: planned from from
// at level, to at; routed when the walker has a route there, safe when
// routeSafe passed it too.
type farRoute struct {
	from, at     Point
	level        int32
	routed, safe bool
}

// claimFar is pickSpot's last fallback for a solo bot holding no spot (#915),
// and for a leader carrying a stranded member with no trip (#970), which
// may give back a spot that fails its band (misfit): of the spots that fit
// it (spotFitsBand, the leader's band, a pre-nuke mystic also a starter
// spot, starterFits) past Wander and within SpotPolicy.FarWalk in straight
// line, with room for it (spotWeight) under the cap, it claims the nearest
// whose walk is safe (farSafe) for the lowest of it and its bot members
// (botLevels). Each spot's route is planned once (farSafe keeps the
// verdict) and at most farRoutes new ones a pick. It records whether a
// route it found to one was unsafe (spotVisit.farUnsafe, logNoSpot's
// reason). It reports whether it claimed one.
func (b *Brain) claimFar(here navPoint, now time.Time) bool {
	r, v, p := b.cfg.Spots, &b.spot, &b.persona.Spots
	v.farUnsafe = false
	if p.FarWalk <= 0 || v.held && !(b.carrying() && b.misfit()) || b.walk.nav == nil || b.walk.nav.Hier == nil {
		return false
	}
	near := float64(max(p.MaxTravel, p.Wander))
	lo, hi, _ := b.fitBand()
	safe, w := int32(lo), b.spotWeight()
	if low, _, ok := b.botLevels(); ok {
		safe = min(safe, int32(low))
	}
	starter := b.starterMode()
	type far struct {
		i    int
		line float64
	}
	var fars []far
	for i := range r.spots {
		sp := &r.spots[i]
		if v.avoid.held(i, now) || !r.HasRoomFor(i, w) {
			continue
		}
		// The window first: the fit is the pack-fight model.
		line := math.Sqrt(float64(horizontal2(here.at, Point{X: sp.Center.X, Y: sp.Center.Y})))
		if line > near && line <= float64(p.FarWalk) && (b.spotFitsBand(sp, lo, hi, now) || starter && b.starterFits(sp, now)) {
			fars = append(fars, far{i: i, line: line})
		}
	}
	slices.SortFunc(fars, func(x, y far) int { return cmp.Compare(x.line, y.line) })
	routed := 0
	for _, f := range fars {
		c, known := b.farKnown(f.i, here.at, safe)
		if !known {
			if routed == farRoutes {
				break
			}
			routed++
			c = b.farSafe(f.i, here, safe)
		}
		if !c.safe {
			v.farUnsafe = v.farUnsafe || c.routed
			continue
		}
		i, ok := r.ClaimN([]int{f.i}, w)
		if !ok {
			continue
		}
		b.trip.onward = 0
		b.leaveSpot()
		// A far spot fits the bot's level, not a lower trip's tier (claimSpot).
		v.idx, v.held, v.at, v.weight, v.farUnsafe, v.tiered = i, true, c.at, w, false, false
		b.log.Info("spot: far walk", "maker", r.spots[i].Maker, "line", int(f.line), "char_level", b.world.Self.Level,
			"safe_level", safe)
		return true
	}
	return false
}

// farKnown is the verdict farSafe keeps for spot i, and whether it holds
// for the bot standing at at for a walker of level.
func (b *Brain) farKnown(i int, at Point, level int32) (farRoute, bool) {
	c, ok := b.spot.far[i]
	return c, ok && c.level == level && Dist2D(c.from, at) <= farReuse
}

// farSafe plans the walker's route from here to spot i's point on walkable
// ground (spotPoint) as the walker plans it (Hierarchy.Route, the doors as
// they stand) and keeps the verdict: safe when the route exists and passes
// routeSafe for a walker of level.
func (b *Brain) farSafe(i int, here navPoint, level int32) farRoute {
	v, w := &b.spot, &b.walk
	c := farRoute{from: here.at, level: level}
	if at, ok := b.spotPoint(i, here); ok {
		c.at = at.at
		route, err := w.nav.Hier.Route(&w.plan, toLoc(here.at), toLoc(at.at), w.nav.Closed())
		if c.routed = err == nil; c.routed {
			path := make([]Point, 0, len(route)+1)
			path = append(path, here.at)
			for _, l := range route {
				path = append(path, fromLoc(l))
			}
			c.safe = b.routeSafe(path, int(c.level))
		}
	}
	if v.far == nil {
		v.far = make(map[int]farRoute)
	}
	v.far[i] = c
	return c
}

// routeSafe reports whether a walk along path passes no spot whose
// aggressive monsters outlevel a bot of level by more than the spot fit
// allows (AggroLevel above level plus SpotPolicy.aggroAbove): no leg comes
// within such a spot's AggroRange of its territory, where its monsters
// roam.
func (b *Brain) routeSafe(path []Point, level int) bool {
	r, p := b.cfg.Spots, &b.persona.Spots
	bound := level + p.AggroAboveOf(level)
	for i := range r.spots {
		sp := &r.spots[i]
		if sp.AggroLevel <= bound || sp.Territory == nil || len(sp.Territory.Nodes) < 3 {
			continue
		}
		for j := 1; j < len(path); j++ {
			if legNear(sp.Territory, path[j-1], path[j], float64(sp.AggroRange)) {
				return false
			}
		}
	}
	return true
}

// legNear reports whether the leg from a to b on the X/Y plane comes within
// rng of territory t: an end inside it, or a leg within rng of one of its
// edges.
func legNear(t *datapack.Territory, a, b Point, rng float64) bool {
	lo, hi := t.Nodes[0], t.Nodes[0]
	for _, n := range t.Nodes[1:] {
		lo.X, lo.Y = min(lo.X, n.X), min(lo.Y, n.Y)
		hi.X, hi.Y = max(hi.X, n.X), max(hi.Y, n.Y)
	}
	if float64(max(a.X, b.X)) < float64(lo.X)-rng || float64(min(a.X, b.X)) > float64(hi.X)+rng ||
		float64(max(a.Y, b.Y)) < float64(lo.Y)-rng || float64(min(a.Y, b.Y)) > float64(hi.Y)+rng {
		return false
	}
	if t.Contains(datapack.Point{X: a.X, Y: a.Y}) || t.Contains(datapack.Point{X: b.X, Y: b.Y}) {
		return true
	}
	n := len(t.Nodes)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		u, w := t.Nodes[j], t.Nodes[i]
		if segDist(a, b, Point{X: u.X, Y: u.Y}, Point{X: w.X, Y: w.Y}) <= rng {
			return true
		}
	}
	return false
}

// segDist is the distance on the X/Y plane between the segments ab and cd:
// 0 when they cross.
func segDist(a, b, c, d Point) float64 {
	if cross(a, b, c)*cross(a, b, d) < 0 && cross(c, d, a)*cross(c, d, b) < 0 {
		return 0
	}
	return min(pointSeg(a, c, d), pointSeg(b, c, d), pointSeg(c, a, b), pointSeg(d, a, b))
}

// cross is the cross product of ab and ac on the X/Y plane.
func cross(a, b, c Point) float64 {
	return float64(b.X-a.X)*float64(c.Y-a.Y) - float64(b.Y-a.Y)*float64(c.X-a.X)
}

// pointSeg is the distance on the X/Y plane from p to the segment ab.
func pointSeg(p, a, b Point) float64 {
	dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
	px, py := float64(p.X-a.X), float64(p.Y-a.Y)
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = max(0, min(1, (px*dx+py*dy)/l))
	}
	return math.Hypot(px-t*dx, py-t*dy)
}
