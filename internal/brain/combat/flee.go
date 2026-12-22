package combat

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// fleeRun is the run away from an attacker under way.
type fleeRun struct {
	// from is the attacker the run is away from, to where it goes, at the last
	// decision that kept it.
	from int32
	to   Point
	at   time.Time
}

// fleeKeep is how long after the last decision that kept it a run away is
// kept: a flee again later picks a fresh point away from the attacker.
const fleeKeep = 5 * time.Second

// fleeTurns are the directions a flee point is tried in, in turn, off straight
// away from the attacker: ahead first, then wider either side.
var fleeTurns = [...]float64{0, math.Pi / 4, -math.Pi / 4, math.Pi / 2, -math.Pi / 2, 3 * math.Pi / 4, -3 * math.Pi / 4, math.Pi}

// flee runs FleeDistance away from object id, or in a random direction when id
// is not in sight, standing up first and casting the kit's Flee skill first
// when it is ready. The point is on ground of the bot's SCC (walk.InSCC), walked
// through the walker as checked segments (D13), each from standstill; a run
// that arrived or ended unreachable picks a fresh point at once. None while
// Ultimate Defense holds the bot (immobile). The servitor leaves the fight with
// the bot (Hooks.ServitorStop). Pacing: one walker segment per decision through
// the frame pacer (gateNone), as the walker states, the Flee skill's reuse, and
// fleeKeep for the run's point.
func (c *Combat) flee(id int32, now time.Time) Action {
	s, v := &c.w.Self, &c.fleeing
	if c.hooks.ServitorStop != nil {
		if a, ok := c.hooks.ServitorStop(now); ok {
			return a
		}
	}
	if s.Sitting {
		return c.toggle(now)
	}
	if c.immobile(now) {
		// Ultimate Defense: a move would only idle the bot.
		return Action{}
	}
	if f := c.kitOf().Flee; f != 0 && c.castReady(f, now) {
		return c.CastOn(s.ObjectID, f, false, now)
	}
	if s.Moving(now) || c.walker == nil {
		return Action{}
	}
	keep := v.from == id && v.to != (Point{}) && now.Sub(v.at) <= fleeKeep
	for range 2 {
		if !keep {
			v.from, v.to = id, c.fleePoint(id, now)
		}
		v.at = now
		a, st := c.walker.GoTo(v.to, walk.Slop, walk.Flee, now)
		if st == walk.Walking {
			return a
		}
		keep = false
	}
	v.to = Point{}
	return Action{}
}

// Flee is flee for the features above (pvp's break-off, the servitor). Off:
// nothing.
func (c *Combat) Flee(id int32, now time.Time) Action {
	if c == nil {
		return Action{}
	}
	return c.flee(id, now)
}

// fleePoint is where the bot flees to from id: FleeDistance away from it, on
// ground of the bot's SCC, in the first of fleeTurns off straight away that
// leaves at least half that distance, else the farthest of them. With karma a
// heading whose line enters the karma margin (Hooks.KarmaLine) is skipped like
// a blocked one, unless every heading does.
func (c *Combat) fleePoint(id int32, now time.Time) Point {
	from := c.w.Self.Position(now)
	angle := c.rng.Float64() * 2 * math.Pi
	if o := c.w.Object(id); o != nil {
		if t := o.Position(now); t.X != from.X || t.Y != from.Y {
			angle = math.Atan2(float64(from.Y-t.Y), float64(from.X-t.X))
		}
	}
	w, dist := c.walker, c.p.FleeDistance
	for _, karma := range []bool{true, false} {
		best, bestD := from, int64(-1)
		for _, turn := range fleeTurns {
			to := offset(from, angle+turn, dist)
			if w != nil {
				to = w.InSCC(from, to)
			}
			if karma && c.hooks.KarmaLine.Enters(from, to) {
				continue
			}
			d := horizontal2(from, to)
			if 4*d >= int64(dist)*int64(dist) {
				return to
			}
			if d > bestD {
				best, bestD = to, d
			}
		}
		if bestD >= 0 {
			return best
		}
	}
	return from
}
