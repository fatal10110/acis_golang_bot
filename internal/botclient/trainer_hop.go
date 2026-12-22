package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/nav"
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

// hopSearches is how many planner searches (hopRoute) one decision of the
// hop may run: a search that finds no route spends the walker's whole budget
// (about 0.6 s on the Rune halls), so the plan is made over several
// decisions, each search kept (trainerHop.walks), as the far walk's is
// (farRoutes).
const hopSearches = 3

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

// hopPair is a walk the hop planned over: from one place to another, or,
// with near, to the ground within talkReach of a trainer's spawn (the walk of
// the errand: the spawn's own cell may lie on a platform or in a pocket no
// walk enters, #253, #1411).
type hopPair struct {
	from, to Point
	near     bool
}

// hopRoute is the answer to a hopPair: the ground the walk ends on.
type hopRoute struct {
	at Point
	ok bool
}

// trainerHop is the trainer errand's gatekeeper hop. It is owned by the
// brain goroutine.
type trainerHop struct {
	phase hopPhase
	// home is where the bot stood when the hop was planned, the goal of the
	// way back; landing is where the trip landed it.
	home navPoint
	// place is the landing the plan chose, as the trip search placed it
	// (the key of futile and walks); landing is where the bot stood when
	// the teleport landed it.
	place   navPoint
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
	// walks memoizes the walks hopRoute asked the walker's planner about.
	walks map[hopPair]hopRoute
	// left is how many planner searches the decision in progress may still
	// run; capped is set when one was refused for that (its answer is not
	// known, and is not kept). pending is a plan left unfinished by it: the
	// errand goes on with it in its next decisions (ruleTrain).
	left    int
	capped  bool
	pending bool
	// tried is the decision the plan last ran in.
	tried time.Time
	// limit, when set, replaces hopSearches (a seam of the tests).
	limit int
}

// searches is how many planner searches a decision of the hop may run.
func (h *trainerHop) searches() int {
	if h.limit > 0 {
		return h.limit
	}
	return hopSearches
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
// teleport at most, to a landing from which a walk reaches the ground beside
// one, that the bot's adena pays together with its way back. It reports
// whether it planned one. A bot in a party, one told to follow and one with
// no gatekeeper trips never hops. A plan that ran out of its searches for
// this decision (hopSearches) is left pending and goes on in the next.
func (b *Brain) hopWanted(now time.Time) bool {
	t, s, h := &b.train, &b.world.Self, &b.train.hop
	if h.phase == hopAway {
		// The walk from the landing found no way to a trainer; with none
		// left to try, this landing is not tried again.
		if !b.trainersLeft(now) {
			if h.futile == nil {
				h.futile = make(holds[Point])
			}
			h.futile.set(h.place.at, now.Add(hopFutileFor))
		}
		return false
	}
	m := b.cfg.Travel
	if h.phase != hopNone || h.level == s.Level || m == nil || b.world.Party.In() || b.orders.follow != 0 || b.trip.onward != 0 {
		return false
	}
	if b.trainersLeft(now) {
		return false
	}
	from := s.Position(now)
	here, ok := b.locate(from)
	if !ok {
		return false
	}
	h.left, h.capped, h.tried = h.searches(), false, now
	planned := b.planQuery(here, now, pathQuery{maxHops: 1, noGap: true, landing: func(l tripLabel) bool { return b.hopLands(l, here, now) }})
	h.pending = !planned && h.capped
	if !h.pending {
		h.level = s.Level
	}
	if !planned {
		return false
	}
	h.phase, h.home = hopOut, here
	h.place, _ = b.locatePlace(b.trip.goal)
	t.since, t.sinceLevel = now, s.Level
	g := m.Gate(b.trip.gk)
	b.log.Info("trainer: taking a gatekeeper to a trainer no walk reaches",
		"class", s.ClassID, "gatekeeper", g.npcID, "destination", b.trip.dest.index,
		"landing_x", b.trip.goal.X, "landing_y", b.trip.goal.Y, "landing_z", b.trip.goal.Z,
		"fare", b.trip.price, "x", from.X, "y", from.Y, "z", from.Z)
	return true
}

// trainersLeft reports whether the errand has a trainer of the class left to
// try from where the bot stands: one in sight it has not shunned, or a spawn
// within Persona.TrainerReach of a template it has not shunned that its walk
// allows (startTrainerWalk). Away on a hop, a spawn whose ground is not yet
// known (the decision's searches ran out) counts: the errand waits for it.
func (b *Brain) trainersLeft(now time.Time) bool {
	t, h := &b.train, &b.train.hop
	kit := b.build().Kit
	for _, npcID := range kit.Trainers {
		for id, o := range b.world.Objects {
			if o.Kind == KindNPC && o.NPCID == npcID && !o.Dead && !t.shunned.held(id, now) {
				return true
			}
		}
	}
	reach := int64(b.persona.TrainerReach) * int64(b.persona.TrainerReach)
	h.left, h.capped = h.searches(), false
	spawn := b.trainerSpawn(b.world.Self.Position(now), now, reach, b.trainerWalk(now))
	return spawn.active() || h.capped
}

// trainerWalk is the spawns the errand's walks may go to: spawnWalk's, and
// away on a hop, those with ground the walker routes to from the landing.
func (b *Brain) trainerWalk(now time.Time) func(Point) bool {
	walk := b.spawnWalk(now)
	h := &b.train.hop
	if h.phase != hopAway {
		return walk
	}
	return func(at Point) bool {
		if !walk(at) {
			return false
		}
		_, ok := b.hopGround(h.place.at, at)
		return ok
	}
}

// hopLands reports whether the one-teleport path of label l is a hop worth
// taking from here: its landing is not one the walk failed from, a walk
// from it reaches ground beside a trainer spawn of the bot's class within
// Persona.TrainerReach, and the adena pays the fare and the way back. The
// search asks it of a landing when its label is the cheapest left (a
// landing's checks run the planner).
func (b *Brain) hopLands(l tripLabel, home navPoint, now time.Time) bool {
	h := &b.train.hop
	if l.hops != 1 || h.futile.held(l.p.at, now) || !b.hopTrainer(l.p) {
		return false
	}
	back, ok := b.hopBackFare(l.p, home, now, l.price)
	return ok && int64(l.price)+back <= b.adena()
}

// hopTrainer reports whether the bot landing at from walks to ground within
// talkReach of a spawn of one of its class's trainers within
// Persona.TrainerReach of it.
func (b *Brain) hopTrainer(from navPoint) bool {
	m := b.cfg.Travel
	reach := float64(b.persona.TrainerReach)
	for _, npcID := range b.build().Kit.Trainers {
		for _, at := range m.spawns[npcID] {
			if Dist2D(from.at, at) > reach {
				continue
			}
			if _, ok := b.hopGround(from.at, at); ok {
				return true
			}
		}
	}
	return false
}

// hopBackFare is the fare of the bot's way back from the landing from to
// home: 0 for a walk the walker routes, else the cheapest one-teleport
// path to a landing from which one does, by a gatekeeper the walker routes
// to from the landing, within what the bot carries after the fare out
// (paid) and Travel.MaxPrice.
func (b *Brain) hopBackFare(from, home navPoint, now time.Time, paid int32) (int64, bool) {
	if b.hopWalk(from, home) {
		return 0, true
	}
	l, ok := b.hopBackPath(from, home, now, paid)
	return int64(l.price), ok
}

// hopBackPath is the cheapest one-teleport path home from the landing from.
func (b *Brain) hopBackPath(from, home navPoint, now time.Time, paid int32) (tripLabel, bool) {
	left := b.adena() - int64(paid)
	if left <= 0 {
		return tripLabel{}, false
	}
	return b.searchPath(from, now, pathQuery{
		maxHops: 1, noGap: true, budget: int32(min(left, int64(b.persona.Travel.MaxPrice))),
		landing:  func(r tripLabel) bool { return r.hops == 1 && b.hopHome(r.p, home) },
		gateWalk: b.hopWalk,
	})
}

// hopHome reports whether a landing at from is within the trip search's
// walking reach of home and a walk reaches it.
func (b *Brain) hopHome(from, home navPoint) bool {
	reach := int64(b.persona.Spots.MaxTravel)
	return horizontal2(from.at, home.at) <= reach*reach && b.hopWalk(from, home)
}

// hopWalk reports whether the bot at from walks to to: in one SCC of the
// abstract graph (navDistance) and with a route of the walker's own planner,
// which the graph does not promise (the Rune halls, #1051).
func (b *Brain) hopWalk(from, to navPoint) bool {
	if _, ok := b.navDistance(from, to); !ok {
		return false
	}
	_, ok := b.hopRoute(hopPair{from: from.at, to: to.at}, func(w *walker) (Point, bool) {
		return to.at, w.routes(from.at, to.at)
	})
	return ok
}

// hopGround is the ground the bot at from walks to beside the spawn at: the
// nearest within talkReach of it (3D) by path, which the walker routes to as
// well. The spawn's own cell may lie off any walk (the Rune guild halls'
// platforms, #1411), and the server talks from the interaction distance
// (visitTalkRange), blind to walls.
func (b *Brain) hopGround(from, at Point) (Point, bool) {
	return b.hopRoute(hopPair{from: from, to: at, near: true}, func(w *walker) (Point, bool) {
		g, ok := w.talkGround(from, at, talkReach)
		return g, ok && w.routes(from, g)
	})
}

// hopRoute is the answer to the planner search ask, kept in trainerHop.walks:
// the planner's search runs to its budget on a walk it cannot find. A search
// the decision has no room for (hopSearches) is not run and not kept: capped
// is set, and the answer is no.
func (b *Brain) hopRoute(key hopPair, ask func(*walker) (Point, bool)) (Point, bool) {
	h := &b.train.hop
	if r, ok := h.walks[key]; ok {
		return r.at, r.ok
	}
	if h.left <= 0 {
		h.capped = true
		return Point{}, false
	}
	h.left--
	if h.walks == nil {
		h.walks = make(map[hopPair]hopRoute)
	}
	at, ok := ask(b.walker())
	h.walks[key] = hopRoute{at, ok}
	return at, ok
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

// talkGround is the ground the planner reaches from from that is nearest by
// path within rng (3D) of at: where the route ends. One search, which spends
// the walker's budget when there is none.
func (w *walker) talkGround(from, at Point, rng float64) (Point, bool) {
	if w.nav == nil {
		return Point{}, false
	}
	far := w.plan
	route, err := far.RouteToNearest(toLoc(from), func(c nav.Cell) bool {
		return within3(fromLoc(c.World()), at, rng)
	})
	if err != nil || len(route) == 0 {
		return Point{}, false
	}
	return fromLoc(route[len(route)-1]), true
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

// hopWalkAt points the errand's walk to the trainer spawn t.walk at the
// ground beside it that the planner routes to from the landing, which is
// where the bot can talk (hopGround), not the spawn's own cell or the cell
// of its SCC nearest it, which no walk need reach (walkTo).
func (b *Brain) hopWalkAt(v *npcVisit) {
	h := &b.train.hop
	if h.phase != hopAway || v.walkAt != (Point{}) {
		return
	}
	if g, ok := b.hopGround(h.place.at, v.at); ok {
		v.walkAt = g
	}
}

// hopStand gives visit v, a trainer in sight away on a hop, the stand point
// closeIn would not find: the ground the planner routes to within talkReach
// of the trainer (hopGround), when no stand point with an open line to it
// that the walker routes to exists and the bot is not within reach already. closeIn (visit.go) takes a
// stand point given and walks to it.
func (b *Brain) hopStand(v *npcVisit, now time.Time) {
	h := &b.train.hop
	o := b.world.Object(v.obj)
	if h.phase != hopAway || o == nil || v.stand != (Point{}) {
		return
	}
	from, to := b.world.Self.Position(now), o.Position(now)
	if within3(from, to, talkReach) {
		return
	}
	h.left, h.capped = h.searches(), false
	if sp, ok := b.walker().standPoint(from, to, visitTalkRange, nav.StandLine, 0); ok {
		// The graph puts platforms no walk reaches in the bot's SCC
		// (#1411): a line stand point is taken only when the walker
		// routes to it.
		if _, routed := b.hopRoute(hopPair{from: from, to: sp}, func(w *walker) (Point, bool) {
			return sp, w.routes(from, sp)
		}); routed {
			return
		}
	}
	if g, ok := b.hopGround(h.place.at, to); ok {
		v.stand, v.standFor, v.noLine = g, to, true
	}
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
	// The landing's own place and home are what the plan asked the planner
	// about (hopWalk keeps the answers); the trip starts from it too.
	land, home := h.place, h.home
	h.left, h.capped = h.searches(), false
	if b.hopWalk(land, home) {
		return Action{}, false
	}
	if !b.planQuery(land, now, pathQuery{
		maxHops: 1, noGap: true,
		landing:  func(r tripLabel) bool { return r.hops == 1 && b.hopHome(r.p, home) },
		gateWalk: b.hopWalk,
	}) {
		b.log.Info("trainer: no way back by gatekeeper", "class", b.world.Self.ClassID)
		return Action{}, false
	}
	h.phase = hopBack
	a, ok, _ := b.hopTravel(now)
	return a, ok
}
