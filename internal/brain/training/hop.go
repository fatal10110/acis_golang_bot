package training

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// The trainer errand's gatekeeper hop (#1408). A trainer the walker finds no
// route to (the Rune guild halls from the town, #1051) is reached the way a
// player reaches it: by a gatekeeper whose destination lands where a walk to a
// trainer of the bot's class does reach one. The errand takes the teleport once,
// learns, and takes the way back (a walk, else one more teleport) when it ends.
// The plan reads the teleport lists and the walker's own routes, never a place by
// name.
//
// Pacing: the hop's clicks and bypasses are the trip's (Trip.Rule): the frame
// pacer for legs and clicks, the bypass gate (the server drops a bypass within
// ServerBypassTime) for the list and destination links, at most the visit's
// clicks. Nothing is sent that the gatekeeper trips of the supply and arena
// errands do not.

// hopFutileFor is how long a landing whose walk to the trainers failed (the
// walker found no route there either) stays out of the plans: the geodata does
// not change while the bot plays.
const hopFutileFor = 24 * time.Hour

// hopSearches is how many planner searches (route) one decision of the hop may
// run: a search that finds no route spends the walker's whole budget (about 0.6 s
// on the Rune halls), so the plan is made over several decisions, each search
// kept (trainerHop.walks).
const hopSearches = 3

// hopPhase is where the errand's hop stands.
type hopPhase uint8

const (
	// hopNone is no hop.
	hopNone hopPhase = iota
	// hopOut is the trip to the landing, run by the errand through Trip.Rule.
	hopOut
	// hopAway is the bot landed: the errand runs there.
	hopAway
	// hopBack is the trip home, run through Trip.Rule.
	hopBack
)

// hopPair is a walk the hop planned over: from one place to another, or, with
// near, to the ground within errand.TalkReach of a trainer's spawn (the walk of
// the errand: the spawn's own cell may lie on a platform or in a pocket no walk
// enters, #253, #1411).
type hopPair struct {
	from, to Point
	near     bool
}

// hopRoute is the answer to a hopPair: the ground the walk ends on.
type hopRoute struct {
	at Point
	ok bool
}

// trainerHop is the trainer errand's gatekeeper hop. It is owned by the brain
// goroutine.
type trainerHop struct {
	phase hopPhase
	// home is where the bot stood when the hop was planned, the goal of the way
	// back; landing is where the trip landed it.
	home walk.NavPoint
	// place is the landing the plan chose, as the trip search placed it (the key
	// of futile and walks); landing is where the bot stood when the teleport
	// landed it.
	place   walk.NavPoint
	landing Point
	// landed is set by the bot's own teleport while a trip of the hop runs
	// (Teleported), read by hopTravel.
	landed bool
	// level is the bot's level at the last hop planned (or tried to): one per
	// level, so a hop that cannot be planned is not searched for again at every
	// failed walk.
	level int32
	// futile are the landings whose walk to a trainer the bot found unreachable,
	// until a time.
	futile kit.Holds[Point]
	// walks memoizes the walks route asked the walker's planner about.
	walks map[hopPair]hopRoute
	// left is how many planner searches the decision in progress may still run;
	// capped is set when one was refused for that (its answer is not known, and
	// is not kept). pending is a plan left unfinished by it: the errand goes on
	// with it in its next decisions (Rule).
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

// driving reports whether a trip of the hop runs (Trip.Rule carries it).
func (h *trainerHop) driving() bool { return h.phase == hopOut || h.phase == hopBack }

// HopDriving reports whether the trainer hop's gatekeeper trip runs, out or back
// (the present train.hop.driving): a trip the party's member leaves to the hop,
// as it does the supply trip's and the arena's (party's ownTrip). Off: false.
func (t *Training) HopDriving() bool { return t != nil && t.hop.driving() }

// Teleported records that the bot's own teleport landed it, and gatekeeper
// whether it was the trip's (Record.Gatekeeper, set before this handler runs: the
// handler trainWarp).
func (t *Training) Teleported(gatekeeper bool) {
	if t != nil && t.hop.driving() && gatekeeper {
		t.hop.landed = true
	}
}

// adena is what the bot carries.
func (t *Training) adena() int64 { return view.Adena(t.d.World) }

// hopWanted plans the hop when a walk to a trainer just ended unreachable and no
// trainer of the class is left to walk to: a gatekeeper trip, one teleport at
// most, to a landing from which a walk reaches the ground beside one, that the
// bot's adena pays together with its way back. It reports whether it planned one.
// A bot in a party, one told to follow and one with no gatekeeper trips never
// hops. A plan that ran out of its searches for this decision (hopSearches) is
// left pending and goes on in the next.
func (t *Training) hopWanted(now time.Time) bool {
	w, h, tr := t.d.World, &t.hop, t.d.Trip
	s := &w.Self
	if h.phase == hopAway {
		// The walk from the landing found no way to a trainer; with none left to
		// try, this landing is not tried again.
		if !t.trainersLeft(now) {
			if h.futile == nil {
				h.futile = make(kit.Holds[Point])
			}
			h.futile.Set(h.place.At, now.Add(hopFutileFor))
		}
		return false
	}
	var m *botclient.TravelMap
	if t.d.Cfg != nil {
		m = t.d.Cfg.Travel
	}
	if h.phase != hopNone || h.level == s.Level || m == nil || w.Party.In() || t.following() || tr.Onward() != 0 {
		return false
	}
	if t.trainersLeft(now) {
		return false
	}
	from := s.Position(now)
	here, ok := t.d.Walker.Locate(from)
	if !ok {
		return false
	}
	h.left, h.capped, h.tried = h.searches(), false, now
	planned := tr.PlanQuery(here, now, trip.Query{MaxHops: 1, NoGap: true, Landing: func(l trip.Label) bool { return t.hopLands(l, here, now) }})
	h.pending = !planned && h.capped
	if !h.pending {
		h.level = s.Level
	}
	if !planned {
		return false
	}
	h.phase, h.home = hopOut, here
	h.place, _ = t.locatePlace(tr.Goal())
	t.since, t.sinceLevel = now, s.Level
	g, goal := m.Gate(tr.Gatekeeper()), tr.Goal()
	t.log().Info("trainer: taking a gatekeeper to a trainer no walk reaches",
		"class", s.ClassID, "gatekeeper", g.NPCID(), "destination", tr.Dest().Index(),
		"landing_x", goal.X, "landing_y", goal.Y, "landing_z", goal.Z,
		"fare", tr.Price(), "x", from.X, "y", from.Y, "z", from.Z)
	return true
}

// locatePlace is the walker's Locate for a static place, the same for every bot
// (the landing's centre): the hierarchy's place table answers it after the first
// time (Hierarchy.LocatePlace), as the spots' own does.
func (t *Training) locatePlace(p Point) (walk.NavPoint, bool) {
	wk := t.d.Walker.Size()
	if wk.Nav() == nil {
		return walk.NavPoint{}, false
	}
	cell, ok := wk.Plan().Locate(toLoc(p))
	if !ok {
		return walk.NavPoint{}, false
	}
	m, err := wk.Nav().Hier.LocatePlace(cell)
	if err != nil {
		return walk.NavPoint{}, false
	}
	p.Z = int32(cell.Z)
	return walk.NavPoint{At: p, M: m}, true
}

// trainersLeft reports whether the errand has a trainer of the class left to try
// from where the bot stands: one in sight it has not shunned, or a spawn within
// Persona.TrainerReach of a template it has not shunned that its walk allows
// (startWalk). Away on a hop, a spawn whose ground is not yet known (the
// decision's searches ran out) counts: the errand waits for it.
func (t *Training) trainersLeft(now time.Time) bool {
	w, h := t.d.World, &t.hop
	for _, npcID := range t.build().Kit.Trainers {
		for id, o := range w.Objects {
			if o.Kind == botclient.KindNPC && o.NPCID == npcID && !o.Dead && !t.shunned.Held(id, now) {
				return true
			}
		}
	}
	if t.d.Cfg == nil || t.d.Cfg.Travel == nil {
		return false
	}
	reach := int64(t.d.Persona.TrainerReach) * int64(t.d.Persona.TrainerReach)
	h.left, h.capped = h.searches(), false
	spawn := t.spawn(w.Self.Position(now), now, reach, t.spawnWalk(now))
	return spawn.Active() || h.capped
}

// spawnWalk is the spawns the errand's walks may go to: the visitor's, and away
// on a hop, those with ground the walker routes to from the landing.
func (t *Training) spawnWalk(now time.Time) func(Point) bool {
	walkable := t.d.Visitor.SpawnWalk(now)
	h := &t.hop
	if h.phase != hopAway {
		return walkable
	}
	return func(at Point) bool {
		if !walkable(at) {
			return false
		}
		_, ok := t.ground(h.place.At, at)
		return ok
	}
}

// hopLands reports whether the one-teleport path of label l is a hop worth taking
// from here: its landing is not one the walk failed from, a walk from it reaches
// ground beside a trainer spawn of the bot's class within Persona.TrainerReach,
// and the adena pays the fare and the way back. The search asks it of a landing
// when its label is the cheapest left (a landing's checks run the planner).
func (t *Training) hopLands(l trip.Label, home walk.NavPoint, now time.Time) bool {
	h := &t.hop
	if l.Hops != 1 || h.futile.Held(l.Place.At, now) || !t.landingTrainer(l.Place) {
		return false
	}
	back, ok := t.backFare(l.Place, home, now, l.Price)
	return ok && int64(l.Price)+back <= t.adena()
}

// landingTrainer reports whether the bot landing at from walks to ground within
// errand.TalkReach of a spawn of one of its class's trainers within
// Persona.TrainerReach of it.
func (t *Training) landingTrainer(from walk.NavPoint) bool {
	if t.d.Cfg == nil || t.d.Cfg.Travel == nil {
		return false
	}
	spawns := t.d.Cfg.Travel.Spawns()
	reach := float64(t.d.Persona.TrainerReach)
	for _, npcID := range t.build().Kit.Trainers {
		for _, at := range spawns[npcID] {
			if botclient.Dist2D(from.At, at) > reach {
				continue
			}
			if _, ok := t.ground(from.At, at); ok {
				return true
			}
		}
	}
	return false
}

// backFare is the fare of the bot's way back from the landing from to home: 0 for
// a walk the walker routes, else the cheapest one-teleport path to a landing from
// which one does, by a gatekeeper the walker routes to from the landing, within
// what the bot carries after the fare out (paid) and Travel.MaxPrice.
func (t *Training) backFare(from, home walk.NavPoint, now time.Time, paid int32) (int64, bool) {
	if t.walks(from, home) {
		return 0, true
	}
	l, ok := t.backPath(from, home, now, paid)
	return int64(l.Price), ok
}

// backPath is the cheapest one-teleport path home from the landing from.
func (t *Training) backPath(from, home walk.NavPoint, now time.Time, paid int32) (trip.Label, bool) {
	left := t.adena() - int64(paid)
	if left <= 0 {
		return trip.Label{}, false
	}
	return t.d.Trip.SearchPath(from, now, trip.Query{
		MaxHops: 1, NoGap: true, Budget: int32(min(left, int64(t.d.Persona.Travel.MaxPrice))),
		Landing:  func(r trip.Label) bool { return r.Hops == 1 && t.homeLanding(r.Place, home) },
		GateWalk: t.walks,
	})
}

// homeLanding reports whether a landing at from is within the trip search's
// walking reach of home and a walk reaches it.
func (t *Training) homeLanding(from, home walk.NavPoint) bool {
	reach := int64(t.d.Persona.Spots.MaxTravel)
	return dist2(from.At, home.At) <= reach*reach && t.walks(from, home)
}

// walks reports whether the bot at from walks to to: in one SCC of the abstract
// graph (NavDistance) and with a route of the walker's own planner, which the
// graph does not promise (the Rune halls, #1051).
func (t *Training) walks(from, to walk.NavPoint) bool {
	if _, ok := t.d.Spots.NavDistance(from, to); !ok {
		return false
	}
	_, ok := t.route(hopPair{from: from.At, to: to.At}, func() (Point, bool) {
		return to.At, t.routes(from.At, to.At)
	})
	return ok
}

// ground is the ground the bot at from walks to beside the spawn at: the nearest
// within errand.TalkReach of it (3D) by path, which the walker routes to as well.
// The spawn's own cell may lie off any walk (the Rune guild halls' platforms,
// #1411), and the server talks from the interaction distance, blind to walls.
func (t *Training) ground(from, at Point) (Point, bool) {
	return t.route(hopPair{from: from, to: at, near: true}, func() (Point, bool) {
		g, ok := t.talkGround(from, at, errand.TalkReach)
		return g, ok && t.routes(from, g)
	})
}

// route is the answer to the planner search ask, kept in trainerHop.walks: the
// planner's search runs to its budget on a walk it cannot find. A search the
// decision has no room for (hopSearches) is not run and not kept: capped is set,
// and the answer is no.
func (t *Training) route(key hopPair, ask func() (Point, bool)) (Point, bool) {
	h := &t.hop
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
	at, ok := ask()
	h.walks[key] = hopRoute{at, ok}
	return at, ok
}

// routes reports whether the planner finds a route from from to to within its
// budget, which it does not take.
func (t *Training) routes(from, to Point) bool {
	wk := t.d.Walker.Size()
	n := wk.Nav()
	if n == nil {
		return false
	}
	plan := wk.Plan()
	f, tl := toLoc(from), toLoc(to)
	c, ok := plan.Locate(tl)
	if !ok {
		return false
	}
	tl.Z = int(c.Z)
	_, err := n.Hier.Route(plan, f, tl, n.Closed())
	return err == nil
}

// talkGround is the ground the planner reaches from from that is nearest by path
// within rng (3D) of at: where the route ends. One search, which spends the
// walker's budget when there is none.
func (t *Training) talkGround(from, at Point, rng float64) (Point, bool) {
	wk := t.d.Walker.Size()
	if wk.Nav() == nil {
		return Point{}, false
	}
	far := *wk.Plan()
	route, err := far.RouteToNearest(toLoc(from), func(c nav.Cell) bool {
		return within3(fromLoc(c.World()), at, rng)
	})
	if err != nil || len(route) == 0 {
		return Point{}, false
	}
	return fromLoc(route[len(route)-1]), true
}

// hopTravel runs the hop's trip through the trip's rule, and moves the hop on
// when the trip ended: the bot landed (the errand goes on from there, in this
// decision, or the hop is over), or it did not (a gatekeeper out of reach, a
// refused teleport; the trip recorded why). It reports done when it carries this
// decision.
func (t *Training) hopTravel(now time.Time) (a Action, ok, done bool) {
	tr, h := t.d.Trip, &t.hop
	switch {
	case h.landed:
		h.landed = false
		if h.phase == hopOut {
			t.hopArrived(now)
		} else {
			h.phase = hopNone
		}
		return Action{}, false, false
	case !tr.Active():
		// Ended with no teleport: no hop out, no way back by the hop.
		h.phase = hopNone
		return Action{}, false, false
	}
	a, ok = tr.Rule(now)
	if !ok && !tr.Active() {
		h.phase = hopNone
		return Action{}, false, false
	}
	return a, ok, true
}

// hopArrived starts the errand over at the landing: the trainers its walks found
// no route to from where the bot stood are tried again from here, and the
// errand's bound runs from here.
func (t *Training) hopArrived(now time.Time) {
	s, h := &t.d.World.Self, &t.hop
	h.phase, h.landing = hopAway, s.Position(now)
	t.reset()
	clear(t.walkShunned)
	t.since, t.sinceLevel = now, s.Level
	t.log().Info("trainer: landed by gatekeeper, looking for a trainer", "class", s.ClassID,
		"x", h.landing.X, "y", h.landing.Y, "z", h.landing.Z)
}

// hopWalkAt points the errand's walk to the trainer spawn v at the ground beside
// it that the planner routes to from the landing, which is where the bot can
// talk (ground), not the spawn's own cell or the cell of its SCC nearest it,
// which no walk need reach (Visitor.WalkTo).
func (t *Training) hopWalkAt(v *errand.Visit) {
	h := &t.hop
	if h.phase != hopAway || v.WalkAt() != (Point{}) {
		return
	}
	if g, ok := t.ground(h.place.At, v.At()); ok {
		v.SetWalkAt(g)
	}
}

// hopStand gives visit v, a trainer in sight away on a hop, the stand point the
// approach would not find: the ground the planner routes to within
// errand.TalkReach of the trainer (ground), when no stand point with an open line
// to it that the walker routes to exists and the bot is not within reach already.
// The approach takes a stand point given and walks to it.
func (t *Training) hopStand(v *errand.Visit, now time.Time) {
	h, w := &t.hop, t.d.World
	o := w.Object(v.Obj())
	if h.phase != hopAway || o == nil || v.Stand() != (Point{}) {
		return
	}
	from, to := w.Self.Position(now), o.Position(now)
	if within3(from, to, errand.TalkReach) {
		return
	}
	h.left, h.capped = h.searches(), false
	if sp, ok := t.d.Walker.StandPoint(from, to, errand.TalkRange, nav.StandLine, 0); ok {
		// The graph puts platforms no walk reaches in the bot's SCC (#1411): a
		// line stand point is taken only when the walker routes to it.
		if _, routed := t.route(hopPair{from: from, to: sp}, func() (Point, bool) {
			return sp, t.routes(from, sp)
		}); routed {
			return
		}
	}
	if g, ok := t.ground(h.place.At, to); ok {
		v.SetStand(g, to, true)
	}
}

// hopReturn takes the bot home once its errand ended away from home: by the walk
// when the walker routes one (the other rules walk it), else by the gatekeeper
// trip planned for it, one teleport. A bot that is no longer near the landing (a
// restart, a GM) has no hop to undo.
func (t *Training) hopReturn(now time.Time) (Action, bool) {
	h := &t.hop
	pos := t.d.World.Self.Position(now)
	h.phase = hopNone
	if botclient.Dist2D(pos, h.landing) > float64(t.d.Persona.TrainerReach) {
		return Action{}, false
	}
	// The landing's own place and home are what the plan asked the planner about
	// (walks keeps the answers); the trip starts from it too.
	land, home := h.place, h.home
	h.left, h.capped = h.searches(), false
	if t.walks(land, home) {
		return Action{}, false
	}
	if !t.d.Trip.PlanQuery(land, now, trip.Query{
		MaxHops: 1, NoGap: true,
		Landing:  func(r trip.Label) bool { return r.Hops == 1 && t.homeLanding(r.Place, home) },
		GateWalk: t.walks,
	}) {
		t.log().Info("trainer: no way back by gatekeeper", "class", t.d.World.Self.ClassID)
		return Action{}, false
	}
	h.phase = hopBack
	a, ok, _ := t.hopTravel(now)
	return a, ok
}

// within3 reports whether p lies within rng of at in 3D.
func within3(p, at Point, rng float64) bool {
	return math.Hypot(math.Sqrt(float64(dist2(p, at))), float64(p.Z-at.Z)) <= rng
}

func toLoc(p Point) location.Location {
	return location.Location{X: int(p.X), Y: int(p.Y), Z: int(p.Z)}
}

func fromLoc(l location.Location) Point {
	return Point{X: int32(l.X), Y: int32(l.Y), Z: int32(l.Z)}
}
