package botclient

import (
	"time"
)

// The trainer errand's gatekeeper hop (#1408). A trainer the walker finds
// no route to (the Rune guild halls from the town, #1051) is reached the way
// a player reaches it: by a gatekeeper whose destination lands where a walk
// to a trainer of the bot's class does reach one. The errand takes the
// teleport once, learns, and takes the way back (a walk, else one more
// teleport) when it ends. The plan reads the teleport lists and the walker's
// own routes, never a place by name.
//
// Pacing: the hop's clicks and bypasses are the travel errand's
// (ruleTravel): the frame pacer for legs and clicks, the bypass gate
// (gateBypass, bypassGap, the server drops one within ServerBypassTime) for
// the list and destination links, at most visitClicks clicks. Nothing is
// sent that the gatekeeper trips of the supply and arena errands do not.

// hopFutileFor is how long a landing whose walk to the trainers failed
// (the walker found no route there either) stays out of the plans: the
// geodata does not change while the bot plays.
const hopFutileFor = 24 * time.Hour

// hopPhase is where the errand's hop stands.
type hopPhase uint8

const (
	// hopNone is no hop.
	hopNone hopPhase = iota
	// hopOut is the trip to the landing, run by the errand through
	// ruleTravel.
	hopOut
	// hopAway is the bot landed: the errand runs there.
	hopAway
	// hopBack is the trip home, run through ruleTravel.
	hopBack
)

// hopPair is a walk the hop planned over: from one place to another.
type hopPair struct{ from, to Point }

// trainerHop is the trainer errand's gatekeeper hop. It is owned by the
// brain goroutine.
type trainerHop struct {
	phase hopPhase
	// home is where the bot stood when the hop was planned, the goal of the
	// way back; landing is where the trip landed it.
	home    navPoint
	landing Point
	// landed is set by the bot's own teleport while a trip of the hop runs
	// (teleported), read by hopTravel.
	landed bool
	// level is the bot's level at the last hop planned (or tried to): one
	// per level, so a hop that cannot be planned is not searched for again
	// at every failed walk.
	level int32
	// futile are the landings whose walk to a trainer the bot found
	// unreachable, until a time.
	futile holds[Point]
	// walks memoizes the walks hopWalk asked the walker's planner about.
	walks map[hopPair]bool
}

// driving reports whether a trip of the hop runs (ruleTravel carries it).
func (h *trainerHop) driving() bool { return h.phase == hopOut || h.phase == hopBack }

// teleported records that the bot's own teleport, the trip's when gk, landed
// it.
func (h *trainerHop) teleported(gk bool) {
	if h.driving() && gk {
		h.landed = true
	}
}

// hopWanted plans the hop when a walk to a trainer just ended unreachable and
// no trainer of the class is left to walk to: a gatekeeper trip, one
// teleport at most, to a landing from which a walk reaches one, that the
// bot's adena pays together with its way back. It reports whether it
// planned one. A bot in a party, one told to follow and one with no
// gatekeeper trips never hops.
func (b *Brain) hopWanted(now time.Time) bool {
	t, s, h := &b.train, &b.world.Self, &b.train.hop
	if h.phase == hopAway {
		// The walk from the landing found no way to a trainer either.
		if h.futile == nil {
			h.futile = make(holds[Point])
		}
		h.futile.set(h.landing, now.Add(hopFutileFor))
		return false
	}
	m := b.cfg.Travel
	if h.phase != hopNone || h.level == s.Level || m == nil || b.world.Party.In() || b.orders.follow != 0 || b.trip.onward != 0 {
		return false
	}
	reach := int64(b.persona.TrainerReach) * int64(b.persona.TrainerReach)
	from := s.Position(now)
	if left := b.trainerSpawn(from, now, reach, func(Point) bool { return true }); left.active() {
		return false
	}
	here, ok := b.locate(from)
	if !ok {
		return false
	}
	h.level = s.Level
	if !b.planQuery(here, now, pathQuery{maxHops: 1, noGap: true, landing: func(l tripLabel) bool { return b.hopLands(l, here, now) }}) {
		return false
	}
	h.phase, h.home = hopOut, here
	t.since, t.sinceLevel = now, s.Level
	g := m.Gate(b.trip.gk)
	b.log.Info("trainer: taking a gatekeeper to a trainer no walk reaches",
		"class", s.ClassID, "gatekeeper", g.npcID, "destination", b.trip.dest.index,
		"landing_x", b.trip.goal.X, "landing_y", b.trip.goal.Y, "landing_z", b.trip.goal.Z,
		"fare", b.trip.price, "x", from.X, "y", from.Y, "z", from.Z)
	return true
}

// hopLands reports whether the one-teleport path of label l is a hop worth
// taking from here: its landing is not one the walk failed from, a walk
// from it reaches a trainer spawn of the bot's class within
// Persona.TrainerReach, and the adena pays the fare and the way back.
func (b *Brain) hopLands(l tripLabel, home navPoint, now time.Time) bool {
	h := &b.train.hop
	if l.hops != 1 || h.futile.held(l.p.at, now) || !b.hopTrainer(l.p) {
		return false
	}
	back, ok := b.hopBackFare(l.p, home, now, l.price)
	return ok && int64(l.price)+back <= b.adena()
}

// hopTrainer reports whether the bot landing at from walks to a spawn of one
// of its class's trainers within Persona.TrainerReach of it.
func (b *Brain) hopTrainer(from navPoint) bool {
	m := b.cfg.Travel
	reach := float64(b.persona.TrainerReach)
	for _, npcID := range b.build().Kit.Trainers {
		for _, at := range m.spawns[npcID] {
			if Dist2D(from.at, at) > reach {
				continue
			}
			if to, ok := b.locatePlace(at); ok && b.hopWalk(from, to) {
				return true
			}
		}
	}
	return false
}

// hopBackFare is the fare of the bot's way back from the landing from to
// home: 0 for a walk the walker routes, else the cheapest one-teleport
// path to a landing from which one does, within what the bot carries after
// the fare out (paid) and Travel.MaxPrice.
func (b *Brain) hopBackFare(from, home navPoint, now time.Time, paid int32) (int64, bool) {
	if b.hopWalk(from, home) {
		return 0, true
	}
	left := b.adena() - int64(paid)
	if left <= 0 {
		return 0, false
	}
	q := pathQuery{maxHops: 1, noGap: true, budget: int32(min(left, int64(b.persona.Travel.MaxPrice)))}
	q.landing = func(r tripLabel) bool { return r.hops == 1 && b.hopHome(r.p, home) }
	l, ok := b.searchPath(from, now, q)
	return int64(l.price), ok
}

// hopHome reports whether a landing at from is within the trip search's
// walking reach of home and a walk reaches it.
func (b *Brain) hopHome(from, home navPoint) bool {
	reach := int64(b.persona.Spots.MaxTravel)
	return horizontal2(from.at, home.at) <= reach*reach && b.hopWalk(from, home)
}

// hopWalk reports whether the bot at from walks to to: in one SCC of the
// abstract graph (navDistance) and with a route of the walker's own planner,
// which the graph does not promise (the Rune halls, #1051). The answer is
// kept: the planner's search runs to its budget on a walk it cannot find.
func (b *Brain) hopWalk(from, to navPoint) bool {
	if _, ok := b.navDistance(from, to); !ok {
		return false
	}
	h := &b.train.hop
	key := hopPair{from.at, to.at}
	if v, ok := h.walks[key]; ok {
		return v
	}
	if h.walks == nil {
		h.walks = make(map[hopPair]bool)
	}
	v := b.walker().routes(from.at, to.at)
	h.walks[key] = v
	return v
}

// routes reports whether the planner finds a route from from to to within
// its budget, which it does not take.
func (w *walker) routes(from, to Point) bool {
	if w.nav == nil {
		return false
	}
	f, t := toLoc(from), toLoc(to)
	c, ok := w.plan.Locate(t)
	if !ok {
		return false
	}
	t.Z = int(c.Z)
	_, err := w.nav.Hier.Route(&w.plan, f, t, w.nav.Closed())
	return err == nil
}

// hopTravel runs the hop's trip through the travel errand (ruleTravel), and
// moves the hop on when the trip ended: the bot landed (the errand goes on
// from there, in this decision, or the hop is over), or it did not (a
// gatekeeper out of reach, a refused teleport; the travel errand recorded
// why). It reports done when it carries this decision.
func (b *Brain) hopTravel(now time.Time) (a Action, ok, done bool) {
	tr, h := &b.trip, &b.train.hop
	switch {
	case h.landed:
		h.landed = false
		if h.phase == hopOut {
			b.hopArrived(now)
		} else {
			h.phase = hopNone
		}
		return Action{}, false, false
	case !tr.v.active():
		// Ended with no teleport: no hop out, no way back by the hop.
		h.phase = hopNone
		return Action{}, false, false
	}
	a, ok = b.ruleTravel(now)
	if !ok && !tr.v.active() {
		h.phase = hopNone
		return Action{}, false, false
	}
	return a, ok, true
}

// hopArrived starts the errand over at the landing: the trainers its walks
// found no route to from where the bot stood are tried again from here, and
// the errand's bound runs from here.
func (b *Brain) hopArrived(now time.Time) {
	t, s, h := &b.train, &b.world.Self, &b.train.hop
	h.phase, h.landing = hopAway, s.Position(now)
	t.reset()
	clear(t.walkShunned)
	t.since, t.sinceLevel = now, s.Level
	b.log.Info("trainer: landed by gatekeeper, looking for a trainer", "class", s.ClassID,
		"x", h.landing.X, "y", h.landing.Y, "z", h.landing.Z)
}

// hopReturn takes the bot home once its errand ended away from home: by the
// walk when the walker routes one (the other rules walk it), else by the
// gatekeeper trip planned for it, one teleport. A bot that is no longer near
// the landing (a restart, a GM) has no hop to undo.
func (b *Brain) hopReturn(now time.Time) (Action, bool) {
	h := &b.train.hop
	pos := b.world.Self.Position(now)
	h.phase = hopNone
	if Dist2D(pos, h.landing) > float64(b.persona.TrainerReach) {
		return Action{}, false
	}
	here, ok := b.locate(pos)
	if !ok || b.hopWalk(here, h.home) {
		return Action{}, false
	}
	home := h.home
	if !b.planQuery(here, now, pathQuery{maxHops: 1, noGap: true, landing: func(r tripLabel) bool { return r.hops == 1 && b.hopHome(r.p, home) }}) {
		b.log.Info("trainer: no way back by gatekeeper", "class", b.world.Self.ClassID)
		return Action{}, false
	}
	h.phase = hopBack
	a, ok, _ := b.hopTravel(now)
	return a, ok
}
