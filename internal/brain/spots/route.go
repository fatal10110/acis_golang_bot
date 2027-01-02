package spots

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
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
// passes within routeReadBelow levels of the bot, and their number). No single pack of them
// need read as a risk: what kills on the Raiders' floor on the way to Rune's azit spots is a
// string of small makers of the bot's own level, one to three aggressive monsters each. So
// their number refuses too: a walk past routeCrowd of them or more is crowded (the line's
// crowded field), calibrated on run 00e21c3 (docs/unfamiliar-spot-deaths.md, "The crowded
// walk"). A crowded walk is the softer refusal: it has a budget of its own, so it never
// takes a refusal from a risky walk, and it is the first to yield.
//
// Near and pack leave out the packs more than routeReadBelow levels under the bot, but the
// server's monsters attack whatever the level, and bots walking past them died to them
// (#1689). So a walk whose packs of every level sum past routeHeavy (the line's mass field)
// is crowded too (docs/unfamiliar-spot-deaths.md, "The packs under the bot").
//
// A day or night spot whose half is off stands for no monster on the walk and is not read
// (absent, #1642). The kept verdict holds the walk, which does not turn on the time of day:
// the half is read at every use, so a change of day or night plans no route again.
//
// A walk whose kept verdict already reads risky is asked last (riskyLast): the pick claims
// among the other candidates first.
//
// Past the budget of risky walks a demand claim is not walked (routeFallback): the bot keeps
// the spot it holds, or takes a lower spot that pays on a safe walk. With neither, and for
// every other claim, the pick does not keep whichever it asked last: of the risky walks it has
// asked about it takes the one that passes the fewest aggressive spots (routeSpare; the
// verdicts are in hand, so it plans nothing more). Past the budget of crowded walks a demand
// claim gives way the same, only when its walk passes a spot near counts: the ones crowded by
// the packs far under the bot alone end in a death far less often
// (docs/crowded-demand-walks.md). With nothing to take it is walked, as every other crowded
// claim past that budget is.
//
// A claim whose route is read risky or crowded is refused before it is committed, as the
// fleet bar refuses (fleet.go): only the new claim is given back, so a spot the bot holds
// stays held with its stay open, and the pick runs again with that spot avoided. When it
// leaves the bot no spot and no trip the refusals yield, the crowded ones first and then all:
// the spot is taken, as it was before. The spot a bot already holds is never asked again. A
// demand party's hunt spot (TakeHunt) is refused like any other claim; a go order (GoTo) is
// asked and noted, never refused: it is the owner's order.

const (
	// routeReadBelow is how many levels under the bot a passed spot still counts in the
	// line's reading of the walk's packs.
	routeReadBelow = 15
	// routeRefuseMax is how many claims one pick run refuses at most for a risky walk, and
	// as many again for a crowded one; the next one is kept: a refusal costs another pick,
	// and the pick stays bounded. A risky one past them is not kept while a crowded refusal
	// stands (routeHeldBack): the crowd yields first.
	routeRefuseMax = 3
	// routeCrowd is how many aggressive spots of the bot's level (routeRead's near) make a
	// walk crowded. On run 00e21c3 the walks past six or more ended in a death 23 times in
	// 100 against 3, and were 3 in 100 of the claims read riskless.
	routeCrowd = 6
	// routeHeavy is the sum of spotPack over every aggressive spot a walk passes, whatever
	// its level (routeMass), past which a walk is crowded. On runs ba0b716 and 1d1635a the
	// riskless walks past it ended in the claimer's death 8.9 and 7.3 times in 100 against 1.6 and
	// 1.1 under it, and were 4.5 and 6.9 in 100 of those claims.
	routeHeavy = 80
	// routeAvoid is how long a refused spot is avoided: five picks, so a bot that picks
	// every spotRetry does not ask about, and log, the same refused spot each minute.
	routeAvoid = 5 * spotRetry
	// routeHeldBack is the line's answer for a risky claim given back past its budget while a
	// crowded refusal stands.
	routeHeldBack = "refused: crowd first"
	// routeLonger is the line's answer for a risky claim given back past its budget for one
	// the pick refused whose walk passes fewer spots, and routeShorter the answer for that
	// one, taken.
	routeLonger  = "refused: passes more"
	routeShorter = "kept: passes fewer"
	// routeKeep is the count of route verdicts past which a plan drops the ones that no
	// longer hold (another level, or planned too far from the bot: farKnown).
	routeKeep = 64
	// routeKillerFresh is how old the killer NoteDeath noted may be for the death the bot
	// gives its spot back on (Died) to be its.
	routeKillerFresh = 10 * time.Second
	// walkHorizon is how far ahead of a reading a walk may still be under way. A half that
	// comes on within it is read as there. SpotPolicy.FarWalk (120000) bounds the straight
	// line to a far spot, 17 minutes at a run speed of 120; the horizon covers a route up to
	// 1.8 times that line, fights on it included in the time.
	walkHorizon = 30 * time.Minute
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
	// off is set on the yield run: the question is asked and noted, nothing is refused. lax
	// is set on the run before it, which refuses no crowded walk.
	off, lax bool
	// refused and crowded count the claims the run refused for a risky walk and for a
	// crowded one; again is set by a refusal, which leaves the pick to run again.
	refused, crowded int
	again            bool
	// avoided are the spots the route question avoided, each until the time it set: kept
	// across picks, as the avoid is, so a pick that finds the bot no spot yields on them
	// while they last (routeRunsAgain). crowds are those of them a refusal avoided for the
	// crowd alone, which yield first; a claim given back past its budget is not among them.
	avoided, crowds kit.Holds[int]
	// spare is, while spared is set, the claim of the pick the run refused for a risky walk
	// that passes the fewest spots (routeSpare).
	spare  routeClaim
	spared bool
}

// routeClaim is a claim as the route question takes it: the spot, where the bot walks for it,
// the path that claimed it (kind) and whether it was taken past the spot's cap (over). A refused one is kept with its answer (walk, level,
// risk, hard) and the number of spots its walk passes, for its line should the pick take it
// after all.
type routeClaim struct {
	i      int
	at     Point
	kind   string
	over   bool
	walk   farRoute
	level  int32
	risk   int
	hard   bool
	passes int
}

// picked reports whether claimSpot made the claim, the one path that can take another claim
// in its place (routeSpare).
func (c routeClaim) picked() bool { return c.kind == "pick" || c.kind == "demand" }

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

// absent reports whether no monster of sp stands on a walk read at now: its half of the day
// is off (halfOff), has been for switchLag, so the maker's check has deleted them, and is
// off walkHorizon ahead still. False while the server's time is not known.
func (s *Spots) absent(sp *datapack.Spot, now time.Time) bool {
	if !s.halfOff(sp, now) || !s.halfOff(sp, now.Add(walkHorizon)) {
		return false
	}
	_, since, _ := s.w.DayNight(now)
	return !now.Before(since.Add(switchLag))
}

// routeHard reports whether any of hits outlevels a bot of level at now by more than the
// spot fit allows: the far walk's rule, never yielded.
func (s *Spots) routeHard(hits []routeHit, level int, now time.Time) bool {
	return s.hardHit(hits, level, now) >= 0
}

// hardHit is the first of hits that outlevels a bot of level at now, or -1.
func (s *Spots) hardHit(hits []routeHit, level int, now time.Time) int {
	bound := level + s.p.Spots.AggroAboveOf(level)
	for _, h := range hits {
		if sp := s.spotAt(h.i); sp.AggroLevel > bound && !s.absent(sp, now) {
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
	if i := s.hardHit(c.passed, level, now); i >= 0 {
		return i, true
	}
	v := &s.visit
	leads := len(v.wide) > 0 && s.leadsBotMembers()
	for _, h := range c.passed {
		switch {
		case s.absent(s.spotAt(h.i), now):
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
// are within routeReadBelow levels under a bot of level or above, and their number. The
// spots absent at now are not counted.
func (s *Spots) routeRead(c *farRoute, level int, now time.Time) (pack float64, near int) {
	for _, h := range c.passed {
		if sp := s.spotAt(h.i); !h.end && sp.AggroLevel >= level-routeReadBelow && !s.absent(sp, now) {
			pack += spotPack(sp)
			near++
		}
	}
	return math.Round(pack*10) / 10, near
}

// routeMass is routeRead's pack with no level cut, as a bot of level 0 would read it.
func (s *Spots) routeMass(c *farRoute, now time.Time) float64 {
	mass, _ := s.routeRead(c, 0, now)
	return mass
}

// routeCrowded reports whether a walk is crowded for a bot of level: it passes routeCrowd or
// more of the spots routeRead counts, or its packs of every level sum past routeHeavy.
func (s *Spots) routeCrowded(c *farRoute, level int, now time.Time) bool {
	_, near := s.routeRead(c, level, now)
	return near >= routeCrowd || s.routeMass(c, now) > routeHeavy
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
	here, found := s.routeHere(now)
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

// routeHere is where the route question plans a walk from: where the bot stands, ashore.
func (s *Spots) routeHere(now time.Time) (walk.NavPoint, bool) {
	here, ok := s.walker.Locate(s.walker.Standing(now))
	if !ok {
		return here, false
	}
	return s.ashore(here)
}

// setWay keeps the aggressive spots the route of a claim kept passes (visit.way), which a
// death on the way teaches the bot about (learnRoute): none for a claim not asked.
func (s *Spots) setWay(c *farRoute, asked bool) {
	v := &s.visit
	v.way, v.byGate = v.way[:0], false
	if !asked {
		return
	}
	for _, h := range c.passed {
		v.way = append(v.way, h.i)
	}
}

// routePassed is the number of spots a walk passes, the ones absent at now not counted.
func (s *Spots) routePassed(c *farRoute, now time.Time) int {
	n := 0
	for _, h := range c.passed {
		if !s.absent(s.spotAt(h.i), now) {
			n++
		}
	}
	return n
}

// logRoute writes the claim's line: what the walk to spot i is, and what was done about it
// (answer: kept, refused, yielded, noted, routeHeldBack, routeLonger, routeShorter,
// routeForHeld, routeForLower, routeSafeLower). crowded is
// set for a walk no spot of which reads risky that passes too much (routeCrowded).
func (s *Spots) logRoute(i int, kind, answer string, c farRoute, level int32, risk int, hard, crowded bool, now time.Time) {
	sp := s.spotAt(i)
	line := math.Sqrt(float64(horizontal2(c.from, c.at)))
	risky := ""
	if risk >= 0 {
		risky = s.spotAt(risk).Maker
	}
	pack, near := s.routeRead(&c, int(level), now)
	s.logger().Info("spots: route", "maker", sp.Maker, "kind", kind, "line", int(line), "char_level", s.w.Self.Level,
		"safe_level", level, "routed", c.routed, "passes", s.routePassed(&c, now), "near", near, "pack", pack,
		"mass", s.routeMass(&c, now),
		"risk", risky, "hard", hard, "crowded", crowded, "answer", answer)
}

// routeKeeps is routeTake for a claim of a path that takes no other in its place: whether the
// bot keeps spot i.
func (s *Spots) routeKeeps(i, w int, kind string, beside bool) bool {
	_, ok := s.routeTake(routeClaim{i: i, kind: kind}, w, beside)
	return ok
}

// routeTake asks the route question of claim cl, which a claim path took (weight w, farmed
// beside when beside) and has not committed yet, and returns the claim the bot keeps, if
// any. A risky or crowded walk is refused unless the pass is the yield run (routePass.off, or
// routePass.lax for a crowded one) or the pick already refused routeRefuseMax of its sort
// (a risky one then is still given back while a crowded refusal stands, and the run ends):
// only the new claim is released (the spot the bot holds is not touched), the spot avoided
// for routeAvoid, and the pick left to run again. A demand claim past the budget whose walk is
// risky, or crowded and past a spot near counts, is given back for no walk or a safe one
// (routeFallback), and a risky claim of the pick past it may be given back for one refused
// before it (routeSpare), which is then the one kept. The
// line is written either way. The spot the bot holds is not asked again: the pick leaves it
// out of its candidates (spotCands).
func (s *Spots) routeTake(cl routeClaim, w int, beside bool) (routeClaim, bool) {
	v, f := &s.visit, &s.visit.route
	i, kind := cl.i, cl.kind
	c, level, risk, hard, ok := s.routeAsk(i, f.now)
	if !ok {
		s.setWay(&c, false)
		return cl, true
	}
	crowded := risk < 0 && s.routeCrowded(&c, int(level), f.now)
	spent := f.refused
	if crowded {
		spent = f.crowded
	}
	cl.walk, cl.level, cl.risk, cl.hard, cl.passes = c, level, risk, hard, s.routePassed(&c, f.now)
	answer := "kept"
	switch {
	case risk < 0 && !crowded:
	case f.off || f.lax && crowded:
		answer = "yielded"
	// Past its budget a risky walk is not taken while a crowded refusal stands: the crowd
	// yields first (pickRouted), so the rule never leaves the bot a riskier walk.
	case spent >= routeRefuseMax && !crowded && len(f.crowds) > 0:
		answer = routeHeldBack
	case spent >= routeRefuseMax:
		if _, near := s.routeRead(&c, int(level), f.now); !crowded || near > 0 {
			if got, kept, done := s.routeFallback(cl, w, crowded); done {
				return got, kept
			}
		}
		if !crowded {
			if spare, ok := s.routeSpare(cl, w); ok {
				return spare, true
			}
		}
		answer = "kept: out of refusals"
	default:
		answer = "refused"
	}
	s.logRoute(i, kind, answer, c, level, risk, hard, crowded, f.now)
	if answer != "refused" && answer != routeHeldBack {
		s.setWay(&c, true)
		return cl, true
	}
	if beside {
		s.registry().LeaveBesideN(i, w)
	} else {
		s.registry().ReleaseN(i, w)
	}
	if answer == routeHeldBack {
		// Neither avoided nor counted, so it asks for no run of its own: the crowd yields.
		// The pick ends here for a bot that keeps the spot it holds, which would else
		// pick again on its next tick.
		v.retryAt = f.now.Add(spotRetry)
		return cl, false
	}
	until := s.routeAvoidSpot(i)
	if crowded {
		f.crowded++
		f.crowds.Set(i, until)
	} else {
		f.refused++
		if cl.picked() && (!f.spared || cl.passes < f.spare.passes) {
			f.spare, f.spared = cl, true
		}
	}
	f.again = true
	return cl, false
}

// routeAvoidSpot avoids spot i, refused for its walk, for routeAvoid, and returns until when.
func (s *Spots) routeAvoidSpot(i int) time.Time {
	v, f := &s.visit, &s.visit.route
	until := f.now.Add(routeAvoid)
	v.avoid.Prune(f.now)
	v.avoid.Set(i, until)
	f.avoided.Set(i, until)
	return until
}

// routeSpare takes, in place of the risky claim cl of the pick (weight w) that is past the
// budget of refusals, the one of the run's refused claims whose walk passes the fewest spots,
// when that is fewer than cl passes and the registry still has its place, taken as it was
// claimed (past the cap, within its limit, when over): cl is given back and
// refused as the others were, the spare is no longer avoided, and both lines are written. The
// number of spots passed, not the risk, is what told the walks that ended in a death from the
// others (docs/unfamiliar-spot-deaths.md, "Past the budget"). On run ba0b716 the claim kept
// past the budget was the one asked last, whatever it passed.
func (s *Spots) routeSpare(cl routeClaim, w int) (routeClaim, bool) {
	f := &s.visit.route
	b := f.spare
	if !cl.picked() || !f.spared || b.passes >= cl.passes {
		return cl, false
	}
	take := s.registry().ClaimN
	if b.over {
		take = s.registry().ClaimOverN
	}
	if _, ok := take([]int{b.i}, w); !ok {
		return cl, false
	}
	s.logRoute(cl.i, cl.kind, routeLonger, cl.walk, cl.level, cl.risk, cl.hard, false, f.now)
	s.registry().ReleaseN(cl.i, w)
	s.routeAvoidSpot(cl.i)
	s.liftRoute(kit.Holds[int]{b.i: f.avoided[b.i]})
	s.logRoute(b.i, b.kind, routeShorter, b.walk, b.level, b.risk, b.hard, false, f.now)
	s.setWay(&b.walk, true)
	return b, true
}

// riskyLast splits order, the candidates of a claim best first, the first n of them within
// MaxTravel, into the parts claimSpot claims one after another: within reach and beyond, as the
// order has them, and after both the ones of each whose walk from here is known risky (#1577
// point 4): the verdict kept for the spot still holds (farKnown) and reads a spot that makes it
// risky (routeRisk). Asking one of those spends a pickOnce, and a refusal of the pick's
// routeRefuseMax, on an answer the bot has; asked last, the budget goes to spots it does not
// know. No spot is taken out, so with no other to claim the pick asks them as before: no bot
// loses a spot by it. It plans no route. A crowded walk is not moved: its refusal is the softer
// one and yields first.
func (s *Spots) riskyLast(order []int, n int, here *walk.NavPoint, now time.Time) (parts [4][]int) {
	var level int32
	if len(s.visit.far) > 0 {
		lo, _, _ := s.fitBand()
		level = s.routeLevel(lo)
	}
	for k, i := range order {
		p := 0
		if k >= n {
			p = 1
		}
		// A claim has candidates only where the bot stands on the navigation: here is set.
		if c, ok := s.farKnown(i, here.At, level); ok {
			if risk, _ := s.routeRisk(&c, int(level), now); risk >= 0 {
				p += 2
			}
		}
		parts[p] = append(parts[p], i)
	}
	return parts
}

// routeNote asks the route question of a claim that is not refused (a go order), made as the
// bot gave back its spot, and writes its line.
func (s *Spots) routeNote(i int, kind string, now time.Time) {
	c, level, risk, hard, ok := s.routeAsk(i, now)
	s.setWay(&c, ok)
	if ok {
		s.logRoute(i, kind, "noted", c, level, risk, hard, risk < 0 && s.routeCrowded(&c, int(level), now), now)
	}
}

// pickRouted is pickOnce with the route question asked of every claim it makes (routeKeeps):
// a claim refused leaves the pick to run again with that spot avoided. When the bot is left
// with no spot and no trip (as fleetRunsAgain says) the refusals yield, so a bot that has a
// spot today has it: first those for a crowded walk, whose spots are not avoided any more
// while the pick runs again refusing only risky ones, and then all of them, with the
// question noted only.
func (s *Spots) pickRouted(now time.Time) {
	f := &s.visit.route
	f.now, f.off, f.refused, f.crowded, f.spared = now, false, 0, 0, false
	f.avoided.Prune(now)
	f.crowds.Prune(now)
	s.pickRefusing(now)
	if len(f.crowds) > 0 && s.routeRunsAgain() {
		s.liftRoute(f.crowds)
		f.lax = true
		s.pickRefusing(now)
		f.lax = false
	}
	if !s.routeRunsAgain() {
		return
	}
	s.liftRoute(f.avoided)
	f.off = true
	s.pickOnce(now)
	f.off = false
}

// pickRefusing runs pickOnce until no claim of it is refused: at most routeRefuseMax times
// more for the risky walks and as many for the crowded ones.
func (s *Spots) pickRefusing(now time.Time) {
	f := &s.visit.route
	for range 2*routeRefuseMax + 1 {
		f.again = false
		s.pickOnce(now)
		if !f.again {
			break
		}
	}
	f.again = false
}

// liftRoute lifts the avoid the route set for the spots of held: a spot avoided for a death,
// or a walk that failed, since keeps its own (the later time).
func (s *Spots) liftRoute(held kit.Holds[int]) {
	v, f := &s.visit, &s.visit.route
	for i, until := range held {
		if v.avoid[i].Equal(until) {
			delete(v.avoid, i)
		}
		delete(f.avoided, i)
		delete(f.crowds, i)
	}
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
