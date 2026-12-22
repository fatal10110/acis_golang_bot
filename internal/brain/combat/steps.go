package combat

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The short steps of the fight: the side step off a stuck attack, the
// disengage that drops an attack in flight, and the checked step they and the
// idle rule share. Each goes out as one MoveBackwardToLocation through the
// frame pacer.

const (
	// stuckAfter is how long the bot may stand engaged with no swing, cast or
	// move of its own before it side steps (plan, shared behavior).
	stuckAfter = 2500 * time.Millisecond
	// sideStepDist is the length of that step.
	sideStepDist = 150
	// switchFactor is how many times its target's damage a harder hitter must
	// have dealt before rule 4 switches to it, so a close race does not flip
	// the target every decision.
	switchFactor = 2
	// turnStep is the length of a turn-around step; turnHeadings how many
	// evenly spaced headings a turn tries.
	turnStep     = 40
	turnHeadings = 8
)

// offset is the point dist away from p in the horizontal direction angle.
func offset(p Point, angle float64, dist int32) Point {
	return Point{
		X: p.X + int32(math.Round(float64(dist)*math.Cos(angle))),
		Y: p.Y + int32(math.Round(float64(dist)*math.Sin(angle))),
		Z: p.Z,
	}
}

// disengage drops the attack in flight with a short step: a move replaces the
// attack intention on the server. The step goes in a random direction that
// holds on the geodata and keeps inside an arena and off a duel's forbidden
// ground (turnAround, moveOK), else nowhere (orStay).
func (c *Combat) disengage(now time.Time) Action {
	return c.orStay(c.turnAround(c.rng.Float64()*2*math.Pi, now), now)
}

// sideStep steps sideStepDist across the line to id, to either side, when an
// attack on it is stuck. The side it picks comes first; when that step does
// not hold on the geodata the other side is tried, else it steps nowhere
// (orStay): the move still drops the stuck attack, so the next decision
// attacks again and counts the attempt toward the blacklist.
func (c *Combat) sideStep(id int32, now time.Time) Action {
	from := c.w.Self.Position(now)
	angle := c.rng.Float64() * 2 * math.Pi
	if o := c.w.Object(id); o != nil {
		if t := o.Position(now); t.X != from.X || t.Y != from.Y {
			angle = math.Atan2(float64(t.Y-from.Y), float64(t.X-from.X)) + math.Pi/2
			if c.rng.IntN(2) == 0 {
				angle -= math.Pi
			}
		}
	}
	return c.orStay(c.checkedStep(sideStepDist, now, angle, angle+math.Pi), now)
}

// turnAround is a turnStep step heading angle, else the first of the other
// turnHeadings headings around it whose step holds and moveOK passes; nothing
// when none does.
func (c *Combat) turnAround(angle float64, now time.Time) Action {
	var angles [turnHeadings]float64
	for i := range angles {
		angles[i] = angle + float64(i)*2*math.Pi/turnHeadings
	}
	return c.groundStep(turnStep, now, c.moveOK, angles[:]...)
}

// TurnAround is turnAround for the features above (idle). Off: nothing.
func (c *Combat) TurnAround(angle float64, now time.Time) Action {
	if c == nil {
		return Action{}
	}
	return c.turnAround(angle, now)
}

// checkedStep is a move of dist from where the bot stands along the first of
// angles whose step holds on the geodata both ways (D13): the walker's segment
// check there and back, so the step neither crosses a wall nor drops off a
// ledge or into a pit the bot cannot climb back out of, and whose end is not
// in water. It is the zero Action when no angle holds. Without geodata nothing
// is checked and the first angle goes out, as before.
func (c *Combat) checkedStep(dist int32, now time.Time, angles ...float64) Action {
	return c.groundStep(dist, now, nil, angles...)
}

// CheckedStep is checkedStep for the features above. Off: nothing.
func (c *Combat) CheckedStep(dist int32, now time.Time, angles ...float64) Action {
	if c == nil {
		return Action{}
	}
	return c.checkedStep(dist, now, angles...)
}

// groundStep is checkedStep along the first of angles whose step also passes
// accept (from the bot's spot to the step's end at now); nil accepts every
// step.
func (c *Combat) groundStep(dist int32, now time.Time, accept func(from, to Point, now time.Time) bool, angles ...float64) Action {
	pos := c.w.Self.Position(now)
	var wk *walk.Walker
	if c.walker != nil {
		wk = c.walker.Size()
	}
	if wk == nil || wk.Nav() == nil {
		for _, angle := range angles {
			if to := offset(pos, angle, dist); accept == nil || accept(pos, to, now) {
				return moveAction(to, pos)
			}
		}
		return Action{}
	}
	nv := wk.Nav()
	from := wk.Standing(now)
	for _, angle := range angles {
		to := offset(from, angle, dist)
		if accept != nil && !accept(from, to, now) {
			continue
		}
		cell, ok := wk.Plan().Locate(location.Location{X: int(to.X), Y: int(to.Y), Z: int(to.Z)})
		if !ok {
			continue
		}
		to.Z = int32(cell.Z)
		// A swimmer's segments may cross water, but a step never ends in it: a
		// bot left standing in water drowns.
		if nv.Water.Contains(int(to.X), int(to.Y), int(cell.Z)) {
			continue
		}
		if wk.SegmentOK(from, to) && wk.SegmentOK(to, from) {
			return moveAction(to, pos)
		}
	}
	return Action{}
}
