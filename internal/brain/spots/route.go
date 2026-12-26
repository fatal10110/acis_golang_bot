package spots

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The route question (#1564, new brain only): every claim of a spot asks it, whatever
// path took the claim (a spot of the bot's level, a fallback under it, a starter or
// earning spot, the far walk, a spot farmed beside, a demand hunt, a go order), and writes
// one line (spots: route: spot, distance, path kind, the packs the walk passes, the answer).
// It plans the walker's route to the spot once (Hierarchy.Route, as claimFar did; the
// verdict is kept per spot, farRoute) and reads the aggressive spots the route passes
// (routePasses, routeRisk): spots with monsters within their aggro range of a leg, in the
// Z band of its territory. The walk is read risky when it passes a spot that
//
//   - outlevels the bot by more than the spot fit allows (the far walk's rule since #915),
//   - is a pack a death at a spot taught it to pass over (learnPack), or
//   - a death on the way taught it to avoid (learnRoute).
//
// The line also carries the packs of the walk (routeRead: the sum of spotPack over the
// passes within routeReadBelow levels of the bot, and their number), which refuse nothing:
// what kills on the Raiders' floor on the way to Rune's azit spots (570 deaths of run
// 54a3822) is a string of 16 small makers of the bot's own level, one to three aggressive
// monsters each, that no single pack of them reads as a risk. A threshold wants the lines of
// a home run (#1577).
//
// A claim whose route is read risky is refused before it is committed, as the fleet bar
// refuses (fleet.go): only the new claim is given back, so a spot the bot holds stays held
// with its stay open, and the pick runs again with that spot avoided. When it leaves the
// bot no spot and no trip the refusal yields: the spot is taken, as it was before. The spot
// a bot already holds is never asked again; a demand hunt (TakeHunt) and a go order (GoTo)
// are asked and noted, never refused: the first is the market's claim, the second the
// owner's order.

const (
	// routeReadBelow is how many levels under the bot a passed spot still counts in the
	// line's reading of the walk's packs.
	routeReadBelow = 15
	// routeRefuseMax is how many claims one pick run refuses at most; the next one is
	// kept: a refusal costs another pick, and the pick stays bounded.
	routeRefuseMax = 3
	// routeAvoid is how long a refused spot is avoided: five picks, so a bot that picks
	// every spotRetry does not ask about, and log, the same refused spot each minute.
	routeAvoid = 5 * spotRetry
	// routeKeep is the count of route verdicts past which a plan drops the ones that no
	// longer hold (another level, or planned too far from the bot: farKnown).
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
	// now is the pick's time.
	now time.Time
	// off is set on the yield run: the question is asked and noted, nothing is refused.
	off bool
	// refused are the spots the run refused; again is set by a refusal, which leaves the
	// pick to run again.
	refused []int
	again   bool
	// avoided are the spots the route question avoided, each until the time it set: kept
	// across picks, as the avoid is, so a pick that finds the bot no spot yields on them
	// while they last (routeRunsAgain).
	avoided kit.Holds[int]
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

// routePasses is the aggressive spots a walk along path passes: some leg comes within
// their aggro range of the territory in its Z band (legReach). The spot skip (the
// destination's own: the pick's fit judged it) is left out. The sweep costs O(spots x legs)
// boxes compared (the path's box widened by a spot's range is the cheap reject), the legs
// of the few spots left each a polygon test.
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

// routeRisk reads what a route passes for a bot of level at now: the spot that makes the
// walk risky, and whether it outlevels the bot (hard), else -1. A spot counts when a death
// at a spot taught the bot to pass over its pack (packBound.covers), or its own deaths on
// the way taught it to avoid it (visit.hazard), whatever its pack. While the bot leads bot
// members, a spot a death on the way taught it (visit.wide, whatever killed it) counts too
// when its monsters are within routeReadBelow levels under level or above, and the route
// does not start or end within its reach (no route avoids that one: h.end).
func (s *Spots) routeRisk(c *farRoute, level int, now time.Time) (spot int, hard bool) {
	if i := s.hardHit(c.passed, level); i >= 0 {
		return i, true
	}
	v := &s.visit
	leads := len(v.wide) > 0 && s.leadsBotMembers()
	for _, h := range c.passed {
		switch {
		case v.hazard.Held(h.i, now):
			return h.i, false
		case h.end:
		case leads && v.wide.Held(h.i, now) && s.spotAt(h.i).AggroLevel >= level-routeReadBelow:
			return h.i, false
		case v.pack.covers(s.spotAt(h.i), level, s.w.Self.RunSpeed, now):
			return h.i, false
		}
	}
	return -1, false
}

// routeRead is the packs of a walk, for the line: the sum of spotPack over the spots of c
// it passes (the ones its first or last point is within reach of left out) whose monsters
// are within routeReadBelow levels under a bot of level or above, and their number.
func (s *Spots) routeRead(c *farRoute, level int) (pack float64, near int) {
	for _, h := range c.passed {
		if sp := s.spotAt(h.i); !h.end && sp.AggroLevel >= level-routeReadBelow {
			pack += spotPack(sp)
			near++
		}
	}
	return math.Round(pack*10) / 10, near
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

// routeAsk is the route question about spot i: the verdict of the walk there, kept per spot
// (farKnown) or planned now (farSafe), and the spot that reads it risky (-1 for none). ok is
// false when the question cannot be asked: the bot is off the navigation or in water, or
// the walker has no hierarchy; the claim stands.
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
	risk, hard = s.routeRisk(&c, int(level), now)
	return c, level, risk, hard, true
}

// setWay keeps the aggressive spots the route of a claim kept passes (visit.way), which a
// death on the way teaches the bot about (learnRoute): none for a claim not asked.
func (s *Spots) setWay(c *farRoute, asked bool) {
	v := &s.visit
	v.way = v.way[:0]
	if !asked {
		return
	}
	for _, h := range c.passed {
		v.way = append(v.way, h.i)
	}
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
	pack, near := s.routeRead(&c, int(level))
	s.logger().Info("spots: route", "maker", sp.Maker, "kind", kind, "line", int(line), "char_level", s.w.Self.Level,
		"safe_level", level, "routed", c.routed, "passes", len(c.passed), "near", near, "pack", pack,
		"risk", risky, "hard", hard, "answer", answer)
}

// routeKeeps asks the route question of spot i, which a claim path took (weight w, farmed
// beside when beside) and has not committed yet, and reports whether the bot keeps it. A
// risky route is refused unless the pass is the yield run (routePass.off) or the pick
// already refused routeRefuseMax: only the new claim is released (the spot the bot holds is
// not touched), the spot avoided for routeAvoid, and the pick left to run again. The line is
// written either way. kind names the path. The spot the bot holds is not asked again: the pick
// leaves it out of its candidates (spotCands).
func (s *Spots) routeKeeps(i, w int, kind string, beside bool) bool {
	v, f := &s.visit, &s.visit.route
	c, level, risk, hard, ok := s.routeAsk(i, f.now)
	if !ok {
		s.setWay(&c, false)
		return true
	}
	answer := "kept"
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
		s.setWay(&c, true)
		return true
	}
	if beside {
		s.registry().LeaveBesideN(i, w)
	} else {
		s.registry().ReleaseN(i, w)
	}
	f.refused, f.again = append(f.refused, i), true
	until := f.now.Add(routeAvoid)
	v.avoid.Prune(f.now)
	v.avoid.Set(i, until)
	f.avoided.Set(i, until)
	return false
}

// routeNote asks the route question of a claim that is not refused (a demand hunt, a go
// order), made as the bot gave back its spot, and writes its line.
func (s *Spots) routeNote(i int, kind string, now time.Time) {
	c, level, risk, hard, ok := s.routeAsk(i, now)
	s.setWay(&c, ok)
	if ok {
		s.logRoute(i, kind, "noted", c, level, risk, hard)
	}
}

// pickRouted is pickOnce with the route question asked of every claim it makes (routeKeeps):
// a claim refused leaves the pick to run again (at most routeRefuseMax times) with that spot
// avoided. When the bot is left with no spot and no trip (as fleetRunsAgain says) the
// refusals yield: the spots are not avoided any more and the pick runs once more with the
// question noted only, so a bot that has a spot today has it.
func (s *Spots) pickRouted(now time.Time) {
	v := &s.visit
	f := &v.route
	f.now, f.off, f.refused = now, false, f.refused[:0]
	f.avoided.Prune(now)
	for range routeRefuseMax + 1 {
		f.again = false
		s.pickOnce(now)
		if !f.again {
			break
		}
	}
	f.again = false
	if !s.routeRunsAgain() {
		return
	}
	// Only the avoid the route set is lifted: a spot avoided for a death, or a walk that
	// failed, since keeps its own (the later time).
	for i, until := range f.avoided {
		if v.avoid[i].Equal(until) {
			delete(v.avoid, i)
		}
		delete(f.avoided, i)
	}
	f.off = true
	s.pickOnce(now)
	f.off = false
}

// routeRunsAgain reports whether the pick that is running leaves the bot no spot and no
// trip while the route question avoids a spot (this run's refusal, or an earlier pick's
// still in force): pickRouted yields, so the bot has a spot after all.
func (s *Spots) routeRunsAgain() bool {
	f := &s.visit.route
	return !f.off && len(f.avoided) > 0 && !s.visit.farming() && !(s.hooks.TripActive != nil && s.hooks.TripActive())
}

// learnRoute teaches the bot, on a death on the way to its spot (it never arrived), to read
// the spots of the route that spawn the monster that killed it as risky for d (visit.hazard):
// the spots that share the route are refused for a window as the one it died on its way to
// is, whatever the packs. It notes every spot of the route besides (visit.wide), whatever
// killed it, for the bot to read while it leads bot members (routeRisk): the leaders of run
// 59b103b died again on the walk back from a restart to another monster of the same corridor
// than the one before, most often after a death they had before they led a party
// (docs/unfamiliar-spot-deaths.md, #1590). A death at the spot, or by a player, teaches
// nothing here.
func (s *Spots) learnRoute(k killer, now time.Time, d time.Duration) {
	v := &s.visit
	if v.arrived || k.npc == 0 || now.Sub(k.at) > routeKillerFresh {
		return
	}
	v.hazard.Prune(now)
	v.wide.Prune(now)
	for _, i := range v.way {
		if spawnsNPC(s.spotAt(i), k.npc) {
			v.hazard.Extend(i, now.Add(d))
		}
		v.wide.Extend(i, now.Add(d))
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
