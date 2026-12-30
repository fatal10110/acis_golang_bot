package walk

import (
	"time"

	"github.com/fatal10110/acis_golang/shared/geo"
	actorplayer "github.com/fatal10110/acis_golang/shared/model/actor/player"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// Ground with no way (#1684) is dry ground from which no gatekeeper and no
// spot is reachable (Hooks.WayFrom says which). Where no restart point covers
// it, neither the Scroll of Escape nor /unstuck moves the bot off it, and the
// way off is by water.

const (
	// recallSkill and unstuckSkill are the casts of the Scroll of Escape and
	// of /unstuck.
	recallSkill  int32 = 2013
	unstuckSkill int32 = 2099
	// leaveShore is how near a water zone, in world units, the way off such
	// ground keeps: ground with no way is left by water only, so the search
	// follows the shores and the water and never spends its budget on the
	// inland. The basin west of 22_13_water2 is 4 million cells.
	leaveShore = 256
)

// recalls is what the walker knows of its own recalls (#1684).
type recalls struct {
	// cast is when the recall cast the server last started for the bot ends,
	// zero for none or one cut short.
	cast time.Time
	// nowhere is the map tile a recall that ran to its end took the bot
	// nowhere from, set when stuck.
	stuck   bool
	nowhere [2]int
	// tooFar is the point the last way off refused for its swim was searched
	// from, so it logs once.
	tooFar location.Location
}

// leaving is the walk off ground with no way under way, to is its landing.
type leaving struct {
	on bool
	to botclient.Point
}

// Leaving reports whether the bot is on its way off ground with no way: the
// rule that drives it (LeaveGround) keeps its turn until it lands.
func (w *Walker) Leaving() bool { return w != nil && w.leaving.on }

// tileOf is the map tile of p, the key of the server's restart points
// (restartPointAreas.xml).
func tileOf(p botclient.Point) [2]int {
	return [2]int{(int(p.X) - geo.WorldXMin) / geo.TileSize, (int(p.Y) - geo.WorldYMin) / geo.TileSize}
}

// seeRecall follows the bot's own recall casts.
func (w *Walker) seeRecall(ev botclient.Event, now time.Time) {
	switch e := ev.(type) {
	case botclient.MagicSkillUse:
		if e.CasterID == w.world.Self.ObjectID && (e.SkillID == recallSkill || e.SkillID == unstuckSkill) {
			w.recalled.cast = now.Add(e.HitTime)
		}
	case botclient.MagicSkillCanceled:
		if e.CasterID == w.world.Self.ObjectID {
			w.recalled.cast = time.Time{}
		}
	}
}

// noteRecall is called once the wait for the recall asked at asked ran out
// with no teleport, the bot standing at pos. A cast that ran to its end took
// the bot nowhere: the server found no restart point for the place
// (acis_golang network/recall.go sends nothing then), so it asks no more
// from this map tile until a teleport. A refused or cut short cast says
// nothing about the place.
func (w *Walker) noteRecall(pos botclient.Point, asked time.Time) {
	if asked.IsZero() || !w.recalled.cast.After(asked) {
		return
	}
	w.recalled.cast = time.Time{}
	if t := tileOf(pos); !w.recalled.stuck || w.recalled.nowhere != t {
		w.recalled.stuck, w.recalled.nowhere = true, t
		w.log.Info("recall took the bot nowhere: no more from this map tile until a teleport", "at", logPoint(pos))
	}
}

// recallsNowhere reports whether a recall from pos is known to take the bot
// nowhere (noteRecall).
func (w *Walker) recallsNowhere(pos botclient.Point) bool {
	return w.recalled.stuck && w.recalled.nowhere == tileOf(pos)
}

// verdicts are the answers of one of the walker's ground hooks kept by
// abstract SCC: a landing search asks for every cell it pops.
type verdicts map[int32]bool

// ask is hook's answer for p, true without the hook.
func (v *verdicts) ask(hook func(NavPoint) bool, p NavPoint) bool {
	if hook == nil {
		return true
	}
	if p.M.Kind() != nav.InSCC {
		return hook(p)
	}
	k := p.M.SCC()
	got, ok := (*v)[k]
	if !ok {
		if got = hook(p); *v == nil {
			*v = make(verdicts)
		}
		(*v)[k] = got
	}
	return got
}

// hasWay reports whether ground p has a way out, by Hooks.WayFrom.
func (w *Walker) hasWay(p NavPoint) bool { return w.ways.ask(w.hooks.WayFrom, p) }

// hasGate reports whether a gatekeeper is reachable from ground p, by
// Hooks.GateFrom: the cheaper verdict, for a search that may pop many grounds
// with no way (the spots of one dead cliff cell take 100 ms on the owner's
// geodata, and a shore has hundreds).
func (w *Walker) hasGate(p NavPoint) bool { return w.gates.ask(w.hooks.GateFrom, p) }

// endsStranded reports whether a route from from to to ends a bot on dry
// ground with no way, from a place that is not such ground itself (#1684): a
// follow's swim or one way drop never takes a bot there. A route that only
// crosses such ground on its way to better is taken, the one way off the
// basin does.
func (w *Walker) endsStranded(from, to location.Location) bool {
	if w.hooks.WayFrom == nil || w.nav.Water.Contains(to.X, to.Y, to.Z) {
		return false
	}
	end, ok := w.Locate(fromLoc(to))
	if !ok || w.hasWay(end) {
		return false
	}
	if w.nav.Water.Contains(from.X, from.Y, from.Z) {
		return true
	}
	here, ok := w.Locate(fromLoc(from))
	return ok && w.hasWay(here)
}

// leaveBreath is the longest stretch of water, in world units, the way off
// ground with no way may swim: the server's whole breath, 60 s times the
// race's multiplier (acis_golang network/taskeffects.go breathTime), at the
// bot's swim speed. The bot enters that water by choice, so it never counts
// on the HP drowning takes (a follower's swimBudget does).
func (w *Walker) leaveBreath() float64 {
	s := &w.world.Self
	return float64(s.SwimSpeed) * breathSeconds * actorplayer.Race(s.Race).BreathMultiplier()
}

// shoreArea is the columns farther than leaveShore from any water zone at
// height z, together with the columns area holds.
func (w *Walker) shoreArea(z int, area func(x, y int) bool) func(x, y int) bool {
	water := w.nav.Water
	return joinAreas(area, func(x, y int) bool {
		p := location.Location{X: x, Y: y, Z: z}
		return !water.Near(p, p, leaveShore)
	})
}

// wayOff is the route from from, on ground with no way or in the water beside
// it, to the nearest dry ground with a way, by water and along its shores
// (Walker.SwimOut). From dry ground a route that swims a stretch past one
// breath (leaveBreath) is refused; a bot already in water takes any.
func (w *Walker) wayOff(from location.Location) ([]location.Location, bool) {
	if w.hooks.GateFrom == nil {
		return nil, false
	}
	// A gatekeeper, not a spot: every place is reached from one.
	route, ok := w.SwimOut(from, SwimFor{off: true}, w.hasGate)
	if !ok {
		return nil, false
	}
	if !w.nav.Water.Contains(from.X, from.Y, from.Z) {
		if swim := w.plan.LongestSwim(route); swim > w.leaveBreath() {
			if w.recalled.tooFar != from {
				w.recalled.tooFar = from
				w.log.Info("no way off this ground within a breath", "from", logPoint(fromLoc(from)), "swim", int(swim), "breath", int(w.leaveBreath()))
			}
			return nil, false
		}
	}
	return route, true
}

// startLeaving walks the bot, standing at pos on ground a recall takes it
// nowhere from, off it by water (wayOff); nothing without such a way, or
// without a swim speed. The walk plans with the same search each time
// (planRoute), so a replan from the water or a shore goes the same way.
func (w *Walker) startLeaving(pos botclient.Point, why string, now time.Time) (botclient.Action, bool) {
	if !w.leaving.on {
		// A walk off that ended unreachable stays so for walkRetry, as any
		// walk does.
		if w.purpose == Leave && w.status == Unreachable && now.Sub(w.endedAt) < walkRetry {
			return botclient.Action{}, false
		}
		// The columns another walk's refused segments left are not this
		// one's (reset): in a passage one cell wide they cut the only way,
		// for good, and a search under them is never cached.
		w.plan.Avoid.Clear()
		w.size()
		route, ok := w.wayOff(toLoc(pos))
		if !ok {
			return botclient.Action{}, false
		}
		w.leaving = leaving{on: true, to: fromLoc(route[len(route)-1])}
		w.log.Info(why+": leaving by water", "at", logPoint(pos), "to", logPoint(w.leaving.to), "swim", int(w.plan.LongestSwim(route)))
	}
	return w.leave(now)
}

// leave is the next packet of the walk off ground with no way (startLeaving).
// The walk ends on arrival, or unreachable: LeaveGround starts it again.
func (w *Walker) leave(now time.Time) (botclient.Action, bool) {
	a, st := w.GoTo(w.leaving.to, walkSlop, Leave, now)
	switch st {
	case Arrived:
		w.leaving.on = false
		w.log.Info("off the ground with no way", "at", logPoint(w.Standing(now)))
		return botclient.Action{}, true
	case Unreachable:
		w.leaving.on = false
		return botclient.Action{}, false
	}
	return a, true
}

// planLeave is planRoute for the walk off ground with no way: the way off
// from where the bot stands now, whose landing may differ from the last.
func (w *Walker) planLeave(from location.Location) (botclient.Action, bool) {
	route, ok := w.wayOff(from)
	if !ok {
		w.unreachable(reasonNoRoute)
		return botclient.Action{}, false
	}
	w.take(route)
	w.leaving.to = fromLoc(route[len(route)-1])
	w.dest = w.leaving.to
	return botclient.Action{}, true
}

// joinShore keeps far, the planner of a swim out search from height z, to the
// shores when the search is for the way off (SwimFor.off).
func (w *Walker) joinShore(far *nav.Planner, want SwimFor, z int) {
	if want.off {
		far.Avoid.Area = w.shoreArea(z, far.Avoid.Area)
	}
}
