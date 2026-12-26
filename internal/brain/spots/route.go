package spots

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The route question (#1564, new brain only): every claim of a spot asks it, whatever
// path took the claim (a spot of the bot's level, a fallback under it, a starter or
// earning spot, the far walk, a demand hunt, a go order), and writes one line (spots:
// route: spot, distance, path kind, the answer). It plans the walker's route to the spot
// once (Hierarchy.Route, as claimFar did; the verdict is kept per spot, farRoute) and
// reads the packs the route passes (routePasses, routeRisk): a spot of aggressive
// monsters within their aggro range of a leg, in the Z band of its territory, that
//
//   - outlevel the bot by more than the spot fit allows (the far walk's rule since #915),
//   - are of its level (within SpotPolicy.Above under it) and a pack of routePack or more
//     (spotPack): the packs of 32 monsters of the Raiders' floor that a walk to Rune's
//     azit spots passed killed 570 bots of run 54a3822, though they outlevel nobody,
//   - are a pack a death at a spot taught it to pass over (learnPack), or
//   - a death on the way taught it to avoid (learnRoute).
//
// A claim whose route is read risky is refused, as the fleet bar refuses (fleet.go): the
// pick runs again with that spot avoided, and when it leaves the bot no spot and no trip
// the refusal yields: the spot is taken, as it was before. The spot a bot already holds
// is never asked again; a demand hunt (TakeHunt) and a go order (GoTo) are asked and
// noted, never refused: the first is the market's claim, the second the owner's order.

const (
	// routePack is the smallest pack (spotPack) of a spot of the bot's level that a walk
	// passing it is read risky for.
	routePack = 8
	// routeRefuseMax is how many claims one pick run refuses at most; the next one is
	// kept: a refusal costs another pick, and the pick stays bounded.
	routeRefuseMax = 3
	// routeAvoid is how long a refused spot is avoided.
	routeAvoid = spotRetry
	// routeKeep bounds the route verdicts a bot keeps; past it they are forgotten.
	routeKeep = 64
	// routeKillerFresh is how old the killer NoteDeath noted may be for the death the bot
	// gives its spot back on (Died) to be its.
	routeKillerFresh = 10 * time.Second
)

// routeHit is an aggressive spot a route passes: i its index, end set when the route's
// first or last point is within its reach too (a spot the bot stands at the edge of, or
// whose neighbor its destination is: no route avoids it, and the spot fit judged the
// pack at the destination).
type routeHit struct {
	i   int
	end bool
}

// routePass is the route question's state across one pick run (pickRouted). The bot's
// tick owns it, like the rest of visit.
type routePass struct {
	// off is set on the yield run: the question is asked and noted, nothing is refused.
	off     bool
	refused []int
}

// killer is the monster of the death NoteDeath noted last.
type killer struct {
	npc int32
	at  time.Time
}

// zGap is the distance between the Z ranges [a0, a1] and [b0, b1], 0 when they overlap.
func zGap(a0, a1, b0, b1 int32) float64 { return float64(max(0, max(a0, b0)-min(a1, b1))) }

// legReach reports whether the leg from a to b comes within the aggro range of sp's
// monsters: in 3D, the leg's Z range against the territory's Z band (zGap), as the
// neighbors' reading is (datapack spots_neighbors.go), so a floor above or below the
// walk is no reach.
func legReach(sp *datapack.Spot, a, b Point) bool {
	rng := float64(sp.AggroRange)
	dz := zGap(min(a.Z, b.Z), max(a.Z, b.Z), sp.Territory.MinZ, sp.Territory.MaxZ)
	if dz >= rng {
		return false
	}
	return legNear(sp.Territory, a, b, math.Sqrt(rng*rng-dz*dz))
}

// routePasses is the aggressive spots a walk along path passes: no leg comes within their
// aggro range of the territory in its Z band (legReach). The spot skip (the destination's
// own: the pick's fit judged it) is left out. The sweep costs O(spots x legs) boxes
// compared (the path's box widened by a spot's range is the cheap reject), the legs of
// the few spots left each a polygon test.
func (s *Spots) routePasses(path []Point, skip int) []routeHit {
	if len(path) < 2 {
		return nil
	}
	lo, hi := path[0], path[0]
	for _, p := range path[1:] {
		lo.X, lo.Y = min(lo.X, p.X), min(lo.Y, p.Y)
		hi.X, hi.Y = max(hi.X, p.X), max(hi.Y, p.Y)
	}
	var hits []routeHit
	spots := s.registry().Spots()
	for i := range spots {
		sp := &spots[i]
		if i == skip || sp.AggroLevel <= 0 || sp.AggroRange <= 0 || sp.Territory == nil || len(sp.Territory.Nodes) < 3 {
			continue
		}
		if !boxNear(sp.Territory, lo, hi, float64(sp.AggroRange)) {
			continue
		}
		reached := false
		for j := 1; j < len(path) && !reached; j++ {
			reached = legReach(sp, path[j-1], path[j])
		}
		if reached {
			end := legReach(sp, path[0], path[0]) || legReach(sp, path[len(path)-1], path[len(path)-1])
			hits = append(hits, routeHit{i: i, end: end})
		}
	}
	return hits
}

// boxNear reports whether the box lo..hi on the X/Y plane comes within rng of the box of t.
func boxNear(t *datapack.Territory, lo, hi Point, rng float64) bool {
	tl, th := t.Nodes[0], t.Nodes[0]
	for _, n := range t.Nodes[1:] {
		tl.X, tl.Y = min(tl.X, n.X), min(tl.Y, n.Y)
		th.X, th.Y = max(th.X, n.X), max(th.Y, n.Y)
	}
	return float64(hi.X) >= float64(tl.X)-rng && float64(lo.X) <= float64(th.X)+rng &&
		float64(hi.Y) >= float64(tl.Y)-rng && float64(lo.Y) <= float64(th.Y)+rng
}

// routeHard reports whether any of hits outlevels a bot of level by more than the spot fit
// allows: the far walk's rule, never yielded.
func (s *Spots) routeHard(hits []routeHit, level int) bool {
	return s.hardHit(hits, level) >= 0
}

// hardHit is the first of hits that outlevels a bot of level, or -1.
func (s *Spots) hardHit(hits []routeHit, level int) int {
	bound := level + s.p.Spots.AggroAboveOf(level)
	for _, h := range hits {
		if s.spotAt(h.i).AggroLevel > bound {
			return h.i
		}
	}
	return -1
}

// routeRisk reads the packs a route passes for a bot of level at now: the spot that makes
// the walk risky, and whether it outlevels the bot (hard), else -1. A spot of the bot's
// own level counts when it is a pack of routePack (spotPack) or more, or one a death taught
// the bot to pass over; one the bot's deaths on the way taught it to avoid counts whatever
// its pack (visit.hazard).
func (s *Spots) routeRisk(c *farRoute, level int, now time.Time) (spot int, hard bool) {
	if i := s.hardHit(c.passed, level); i >= 0 {
		return i, true
	}
	v, p := &s.visit, &s.p.Spots
	for _, h := range c.passed {
		sp := s.spotAt(h.i)
		switch {
		case v.hazard.Held(h.i, now):
			return h.i, false
		case h.end:
		case v.pack.covers(sp, level, s.w.Self.RunSpeed, now),
			sp.AggroLevel >= level-p.Above && spotPack(sp) >= routePack:
			return h.i, false
		}
	}
	return -1, false
}

// routeLevel is the level a route is read for: the bot's fit band's lowest (lo), and its
// bot members' lowest.
func (s *Spots) routeLevel(lo int) int32 {
	level := int32(lo)
	if low, _, ok := s.botLevels(); ok {
		level = min(level, int32(low))
	}
	return level
}

// routeAsk is the route question about spot i claimed (or held) as kind: the verdict of the
// walk there, kept per spot (farKnown) or planned now (farSafe), and the spot that reads it
// risky (-1 for none). ok is false when the question cannot be asked: the bot is off the
// navigation or in water, or the walker has no hierarchy; the claim stands.
func (s *Spots) routeAsk(i int, now time.Time) (c farRoute, level int32, risk int, hard, ok bool) {
	if s.walker == nil || s.walker.Nav() == nil || s.walker.Nav().Hier == nil {
		return c, 0, -1, false, false
	}
	here, found := s.walker.Locate(s.walker.Standing(now))
	if found {
		here, found = s.ashore(here)
	}
	if !found {
		return c, 0, -1, false, false
	}
	lo, _, _ := s.fitBand()
	level = s.routeLevel(lo)
	c, known := s.farKnown(i, here.At, level)
	if !known {
		c = s.farSafe(i, here, level)
	}
	s.visit.way = s.visit.way[:0]
	for _, h := range c.passed {
		s.visit.way = append(s.visit.way, h.i)
	}
	risk, hard = s.routeRisk(&c, int(level), now)
	return c, level, risk, hard, true
}

// routeKind names the path that took the claim of spot i held: the line's via.
func (s *Spots) routeKind(line float64) string {
	v, p := &s.visit, &s.p.Spots
	switch {
	case v.earning:
		return "earn"
	case v.lower && v.demand:
		return "demand"
	case v.lower:
		return "lower"
	case line > float64(max(p.MaxTravel, p.Wander)):
		return "far"
	}
	return "pick"
}

// logRoute writes the claim's line: what the walk to spot i is, and what was done about it
// (answer: kept, refused, yielded, noted).
func (s *Spots) logRoute(i int, kind, answer string, c farRoute, level int32, risk int, hard bool) {
	sp := s.spotAt(i)
	line := math.Sqrt(float64(horizontal2(c.from, c.at)))
	risky := ""
	if risk >= 0 {
		risky = s.spotAt(risk).Maker
	}
	s.logger().Info("spots: route", "maker", sp.Maker, "kind", kind, "line", int(line), "char_level", s.w.Self.Level,
		"safe_level", level, "routed", c.routed, "passes", len(c.passed), "risk", risky, "hard", hard, "answer", answer)
}

// routeKeeps asks the route question of the spot the pick just claimed and reports whether
// the bot keeps it. A risky route is refused (the spot given back, avoided for routeAvoid,
// remembered for the yield) unless the pass is the yield run (routePass.off) or the pick
// already refused routeRefuseMax. The line is written either way. A spot a demand hunt took
// was asked by TakeHunt (visit.asked) and is kept.
func (s *Spots) routeKeeps(now time.Time) bool {
	v := &s.visit
	if v.asked {
		return true
	}
	i := v.idx
	c, level, risk, hard, ok := s.routeAsk(i, now)
	if !ok {
		return true
	}
	kind, answer := s.routeKind(math.Sqrt(float64(horizontal2(c.from, c.at)))), "kept"
	f := &v.route
	switch {
	case risk < 0:
	case f.off:
		answer = "yielded"
	case len(f.refused) >= routeRefuseMax:
		answer = "kept: out of refusals"
	default:
		answer = "refused"
	}
	s.logRoute(i, kind, answer, c, level, risk, hard)
	if answer != "refused" {
		return true
	}
	f.refused = append(f.refused, i)
	s.leaveSpot()
	v.avoid.Prune(now)
	v.avoid.Set(i, now.Add(routeAvoid))
	return false
}

// routeNote asks the route question of a claim that is not refused (a demand hunt, a go
// order) and writes its line.
func (s *Spots) routeNote(i int, kind string, now time.Time) {
	c, level, risk, hard, ok := s.routeAsk(i, now)
	if !ok {
		return
	}
	s.logRoute(i, kind, "noted", c, level, risk, hard)
	s.visit.asked = true
}

// pickRouted is pickOnce with the route question asked of the spot it claims: a claim
// refused leaves the pick to run again (at most routeRefuseMax times) with that spot
// avoided. When the bot is left with no spot and no trip (as fleetRunsAgain says) the
// refusals yield: the spots are not avoided any more and the pick runs once more with the
// question noted only, so a bot that has a spot today has it.
func (s *Spots) pickRouted(now time.Time) {
	v := &s.visit
	f := &v.route
	f.off, f.refused = false, f.refused[:0]
	held, was := v.held && !v.beside, v.idx
	for range routeRefuseMax + 1 {
		s.pickOnce(now)
		if !v.held || v.beside || held && v.idx == was || s.routeKeeps(now) {
			break
		}
		held = false
	}
	if !s.routeRunsAgain() {
		return
	}
	// None of them was avoided when it was claimed, so none was held before the refusal.
	for _, i := range f.refused {
		delete(v.avoid, i)
	}
	f.off = true
	s.pickOnce(now)
	if v.held && !v.beside {
		s.routeKeeps(now)
	}
	f.off = false
}

// routeRunsAgain reports whether the pick that is running refused a route and leaves the
// bot no spot and no trip: pickRouted yields, so the bot has a spot after all.
func (s *Spots) routeRunsAgain() bool {
	f := &s.visit.route
	return !f.off && len(f.refused) > 0 && !s.visit.farming() && !(s.hooks.TripActive != nil && s.hooks.TripActive())
}

// learnRoute teaches the bot, on a death on the way to its spot (it never arrived), to read
// the spots of the route that spawn the monster that killed it as risky for d (visit.hazard):
// the spots that share the route are refused for a window as the one it died on its way to
// is, whatever the packs. A death at the spot, or by a player, teaches nothing here.
func (s *Spots) learnRoute(k killer, now time.Time, d time.Duration) {
	v := &s.visit
	if v.arrived || k.npc == 0 || now.Sub(k.at) > routeKillerFresh {
		return
	}
	v.hazard.Prune(now)
	for _, i := range v.way {
		if spawnsNPC(s.spotAt(i), k.npc) {
			v.hazard.Extend(i, now.Add(d))
		}
	}
}

// spawnsNPC reports whether sp's aggressive monsters, their minions or the neighbors that
// reach it include template npc.
func spawnsNPC(sp *datapack.Spot, npc int32) bool {
	for _, m := range sp.Mobs {
		if m.NPCID == npc {
			return true
		}
	}
	for _, m := range sp.Minions {
		if m.NPCID == npc {
			return true
		}
	}
	for _, n := range sp.Neighbors {
		if n.NPCID == npc {
			return true
		}
	}
	for _, n := range sp.NeighborPrivates {
		if n.NPCID == npc {
			return true
		}
	}
	return false
}
