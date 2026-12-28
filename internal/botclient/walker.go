package botclient

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/geo/engine"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// Nav is the navigation data every bot of the process shares
// (docs/navigation.md, D13): the geodata engine, where the door table toggles
// the doors, the hierarchy over the nav cache, and the door table. All three
// are safe for concurrent use; each brain builds its own planner over them.
type Nav struct {
	Engine *engine.Engine
	Hier   *nav.Hierarchy
	// Doors is the door table; nil takes every door as open.
	Doors *DoorTable
	// Water is the water zones the nav cache was built with, which every
	// walker's planner keeps its segments out of; nil is none.
	Water *nav.Water
}

// DoorChanges is the door table's change count (DoorTable.Changes), zero
// without a door table: every door then stays open.
func (n *Nav) DoorChanges() uint64 {
	if n.Doors == nil {
		return 0
	}
	return n.Doors.Changes()
}

// Closed is the door state a route search reads, nil without a door table.
func (n *Nav) Closed() func(door int) bool {
	if n.Doors == nil {
		return nil
	}
	return n.Doors.Closed
}

// Walker timing and limits (docs/navigation.md, "Walker").
const (
	// navEmax bounds the gap between two of the server's position updates:
	// N0 measured 141 ms at most on the live server, and the walker takes a
	// margin over it. Lmax, the longest step (the first one too: the server
	// times it from the move request), is the run speed times navEmax.
	navEmax = 200 * time.Millisecond
	// positionTick is the server's position update interval: the walker
	// waits one past a segment's modeled arrival before the next goes out.
	positionTick = 100 * time.Millisecond
	// walkAnswerWait is how long a segment waits for the server's
	// MoveToLocation before the watchdog counts it as failed (a refused
	// move gets ActionFailed and no MoveToLocation).
	walkAnswerWait = 2 * time.Second
	// walkForeignWait is how long a click of another rule counts as
	// unanswered to a segment sent after it (walker.foreignPending): its
	// answer is on the wire in a moment, and later only when the bot's
	// process stalled; a click the server rejects sends none.
	walkForeignWait = 10 * walkAnswerWait
	// walkSlack is the time a segment may run past its modeled arrival
	// before the watchdog counts it as failed.
	walkSlack = 2 * time.Second
	// walkMaxBlocked, walkMaxDesync and walkMaxWatchdog are the failures of
	// each kind one route takes before it ends unreachable; walkMaxDoor
	// bounds the door replans, which never end it as blocked or desync.
	walkMaxBlocked  = 3
	walkMaxDesync   = 3
	walkMaxWatchdog = 3
	walkMaxDoor     = 8
	// walkPinnedWalks is how many walks in a row ending blocked where the
	// server holds the bot, no step of theirs taken (walker.pinned), end the
	// next in /unstuck (#972): three walks, each walkMaxBlocked refused
	// segments, one walkRetry or a new destination apart.
	walkPinnedWalks = 3
	// walkBudget caps the cells one route search expands: the budget the
	// water measurement of #161 routed up to 8000 units with. The 6800
	// units from the human start point to Talking Island's trainers take
	// more than 60000.
	walkBudget = 400000
	// swimBreath is how long one stretch of a route may swim for every
	// walk but a follower's, and for a follower whose HP is unknown: half
	// the shortest base breath, 60 s times the dwarf's 0.8 (acis_golang
	// network/taskeffects.go breathTime, model/actor/player/race.go
	// BreathMultiplier). The bot cannot see a Breath stat change, so the
	// margin is wide. A follower's swim is budgeted on what drowning leaves
	// it (swimBudget, docs/navigation.md, "Swimming").
	swimBreath = 24 * time.Second
	// walkSwimNear is how close to the box a walk spans a water zone must
	// lie for a walk the hierarchy cannot route to try the swimming cell
	// planner: the hierarchy keeps out of water.
	walkSwimNear = 1000
	// swimDetourRatio and swimDetourMin are how much longer than the swim a
	// follower's dry route must be, both at once, for the follower to swim
	// instead (walker.swimAcross, #942): a swim is slower than a run and
	// spends the breath, so a short or near-straight detour stays dry.
	// Lengths are horizontal, the swim's dives not counted.
	swimDetourRatio = 1.5
	swimDetourMin   = 3000
	// swimReweigh is how far the bot or its leader moves from where a
	// follower's swim search last kept the dry route before the follower
	// searches a swim again (walker.keptDry): a moving leader's follower
	// plans again every segment, and a swim past one breath costs two cell
	// searches of up to walkBudget cells each.
	swimReweigh = 1000
	// swimRegrow is how much a follower's swim limit may have grown since a
	// search kept the dry route before that search runs again.
	swimRegrow = 1.25
	// walkRetry is how long a walk that ended unreachable stays so for the
	// same destination and purpose: a consumer asking again after it
	// gives up gets a fresh walk.
	walkRetry = time.Minute
	// talkWait bounds how long a talk click's answer is waited for: the
	// straight approach of a click from within visitArrive.
	talkWait = 10 * time.Second
	// movingSegment caps a segment of a walk toward a destination that
	// moves (walkPurpose.segmentCap): a segment in flight cannot be cut
	// short, so a follower of a leader that moves, a melee approach or a
	// flight commits to at most this much toward a point gone stale
	// (docs/walking.md, "Follower and moving destinations"). A follower of
	// a leader that stands still takes the planner's long segments
	// (walkFollowStill, #344). A constant, not a persona knob: a persona's
	// Repath must not shrink melee or flee walks.
	movingSegment = 500
	// walkSameDest is how far a consumer's destination may move without
	// a new route: the server rounds, a stand point snaps.
	walkSameDest = 32
	// walkSlop is how far from a segment's end the server may answer or
	// stop and still count as that end: one geodata cell.
	walkSlop = 16
	// walkDropCells is how far around one-way-out ground, in cells, the
	// walker looks for the abstract SCC it drops into.
	walkDropCells = 32
	// defaultCollisionHeight is a walker's collision height before its
	// UserInfo reports one.
	defaultCollisionHeight = 23
)

// walkStatus is where a walk stands after a decision.
type walkStatus uint8

const (
	walkWalking walkStatus = iota
	walkArrived
	walkUnreachable
)

// Unreachable reasons a walk ends with, shown in the status snapshot.
const (
	reasonBlocked  = "blocked"
	reasonDesync   = "desync"
	reasonDoor     = "door"
	reasonWatchdog = "watchdog"
	reasonNoRoute  = "no route"
	reasonBudget   = "route budget"
	reasonIsolated = "isolated"
	reasonNoNav    = "no nav"
)

// walkPurpose is what a walk is for.
type walkPurpose uint8

const (
	walkPlace walkPurpose = iota
	walkTalk
	walkMelee
	walkPickup
	walkRanged
	// walkFollow is a follower's walk to its slot behind a leader that
	// moves, and back to the leader after a death; walkFollowStill is the
	// same walk toward a leader that stands still (ruleFollow,
	// followState.still). walkFlee and walkIdle are a run away from an
	// attacker and an idle drift.
	walkFollow
	walkFlee
	walkIdle
	walkFollowStill
)

// follows reports whether a walk for p follows the leader, moving or not.
func (p walkPurpose) follows() bool { return p == walkFollow || p == walkFollowStill }

// drops reports whether a walk for p may take a one-way drop toward its
// destination: only following the leader does (docs/navigation.md,
// "Queries"), and never down to isolated ground only /unstuck leaves.
func (p walkPurpose) drops() bool { return p.follows() }

// segmentCap is the longest segment a walk for p plans: movingSegment
// toward a destination that moves (the slot behind a leader that moves, a
// monster closed in on, away from an attacker), zero (the planner's
// navSegment) toward a fixed one, the slot behind a leader that stands
// still included (#344).
func (p walkPurpose) segmentCap() float64 {
	switch p {
	case walkFollow, walkMelee, walkFlee:
		return movingSegment
	}
	return 0
}

// segment is one move the walker sent: from the server-confirmed standstill
// from to to, both on their floor. A click-ahead's from is the previous
// segment's end until its answer, then the answer's origin.
type segment struct {
	from, to Point
	sentAt   time.Time
	// answered is set by the server's MoveToLocation for it; deadline is
	// the watchdog's limit from then; origin is that answer's origin, where
	// the server's line starts. Its arrival is the bot's own move's modeled
	// end (SelfState.arrival).
	answered bool
	deadline time.Time
	origin   Point
	door     bool
	// ahead marks a click-ahead (walker_ahead.go): sent while the previous
	// segment still walked, from a point of the stretch fan0 to fan1 of
	// that segment. noAhead is set once no click-ahead may follow this
	// segment: its fan failed or its own answer missed its fan.
	ahead, noAhead bool
	fan0, fan1     Point
}

// walkLags is how many recent segments' answer latencies A is the
// maximum of (docs/walking.md, "One arrival model").
const walkLags = 8

// walker walks the bot along routes it checked on its own geodata
// (docs/navigation.md, "Walker"; D13). It is owned by the brain goroutine.
// The zero walker has no geodata: every walk is unreachable (reasonNoNav),
// which only non-walking personas run with (D13a).
type walker struct {
	nav  *Nav
	plan nav.Planner
	pins nav.Pins

	// dest, arrive and purpose are the walk asked for; status and reason
	// where it stands.
	dest    Point
	arrive  int32
	purpose walkPurpose
	status  walkStatus
	reason  string
	// endedAt is when a decision first saw the walk unreachable.
	endedAt time.Time
	// route is the rest of the route: route[0] is the next segment's end.
	route []Point
	// planned is the route take took, its start first; route is a tail of
	// it while the walk keeps to that route. checked is what its plan
	// verified (walker.verified).
	planned []Point
	checked planCheck
	// checks counts the segment checks walkStep ran (segmentOK); a segment
	// the plan verified goes out with none (#566).
	checks int
	// next is the segment the last decision returned, seg the one in
	// flight (seg.sentAt zero for none), prev the one a click-ahead in
	// flight followed, until the click's answer.
	next, seg, prev segment
	// late holds the segments the watchdog gave up unanswered, oldest
	// first, walkMaxWatchdog of them at most: an answer to one may still be
	// on its way (walker.lateAnswer). It outlives a reset.
	late []segment
	// stale is the given-up segment whose start the server's move already
	// answered (late, or before its deadline ran out) and whose blocked
	// correction may still follow, ahead of the answer of the segment in
	// flight (Brain.earlierStop); sentAt zero for none.
	stale segment
	// foreignAt is when the last click of another rule (a move, an attack, a
	// talk) went out, zero for none pending, foreignMove whether it was a
	// move, whose start frame the server always answers with a
	// MoveToLocation. An answer to it may be on its way ahead of the answer
	// of a segment sent after it (walker.foreignPending). Both outlive a
	// reset.
	foreignAt   time.Time
	foreignMove bool
	// floor is the standstill the last segment arrived at, on its floor:
	// the server's answer carries the click's height plus the collision
	// height (network/movement.go moveLivePlayer).
	floor Point
	// The failures of the route so far.
	blocked, desync, watchdog, doors int
	// held is set by a desync or door replan, and by a move of the bot's
	// the walker did not click (#502), until the server's own move stands
	// confirmed (Brain.holdEnd, a StopMove, a blocked correction or a
	// teleport): the server may still be walking the route it answered with,
	// and a click sent before its next leg arrives takes that leg for its
	// answer (#501). It outlives a reset: the server's route does not end
	// with the walk.
	held bool
	// talkTo is where the NPC stood when the bot's last talk click went
	// out, talkAt when (zero for none pending); talkFailed is set when the
	// server's blocked correction ended that click's straight approach short
	// of talking range, so the visit walks to a new stand point.
	talkTo     Point
	talkAt     time.Time
	talkFailed bool
	// escaping is set from the /unstuck the walker asked until its landing
	// or the wait for its recall cast runs out; escapeAt is when the last
	// went out (the brain's escapeBreaker counts them). escapeRefused is set
	// by the server's petition refusal of the walker's ask, which asking
	// again does not change, until the bot is teleported.
	escaping      bool
	escapeAt      time.Time
	escapeRefused bool
	// scrollAt is when the Scroll of Escape the bot read in water with no
	// landing in reach went out (Brain.leaveWater), zero before it and
	// after the bot's next teleport.
	scrollAt time.Time
	// pinned is where the server held the bot when its last walk ended
	// blocked without moving it (its last refused segment stopped at its
	// start, the server's stop == start, #972), and how many walks in a row
	// did so there. It outlives a reset: walkPinnedWalks of them end the
	// last in /unstuck. A segment the server walks, or the bot's teleport,
	// clears it.
	pinned struct {
		at    Point
		walks int
	}
	// shut is the places the walks to a place ended for a closed door
	// toward (Brain.shutIn, #1622). It outlives a reset; a walk to a place
	// that finds a route, or the bot's teleport, clears it.
	shut shutRun
	// swamFrom is the standing point of the last swim ashore past one
	// breath logged (Brain.swimOut), so a pick and the walk from the same
	// point log it once.
	swamFrom location.Location
	// out is the standing point of the last swimOut search run with no
	// avoided columns, what it looked for and its route, nil when it found
	// no landing, set when ok (Brain.swimOut): from the same point its route
	// is taken again for any land that takes its landing, and its failure
	// for the same swimFor only.
	out struct {
		from  location.Location
		want  swimFor
		route []location.Location
		ok    bool
	}
	// meter measures the walk for the walking-efficiency metrics.
	meter walkMeter
	// weighed is the dry and the swim route length the last plan weighed
	// for a follower (walker.swimAcross), zero when it weighed none: the
	// follow plan's log line shows them.
	weighed struct{ dry, swim float64 }
	// keptDry is the standing point and destination of the last follow
	// plan whose swim search kept the dry route (walker.swimAcross), set
	// when ok. A new walk keeps it: a moving leader's every move starts one.
	keptDry struct {
		from, to location.Location
		// swim is the plan's swim limit the search ran with: a limit that
		// has grown since (the bot healed) searches again.
		swim float64
		ok   bool
	}
	// breath is one breath's swim in world units, plan.Swim of every walk
	// but a follower's: what a straight click may swim (wetLine).
	breath float64
	// wet is where the bot stood in water as of its last stops (trackWet):
	// since is when its stay in water began, zero when it stands dry, dry
	// the time of its last stop in the dry.
	wet struct{ since, dry time.Time }
	// swimMobs is the monsters in water in sight at the last plan of a
	// follow (swimMonsters).
	swimMobs int
	// swimRefused is set by a follow plan whose swim was refused with water
	// near the way (swimRoute); wetGiveUp is set from the first follow plan
	// that ended unreachable because of water until a follow plan finds a
	// route, so the give-up is counted and logged once per episode.
	swimRefused, wetGiveUp bool
	// asked is set when a decision called goTo, cleared at the start of
	// each decision; wokeAt is when the walk wake last fired (walkWake).
	asked  bool
	wokeAt time.Time
	// lags are the answer latencies of the recent segments, lagAt the
	// next slot to fill.
	lags  [walkLags]time.Duration
	lagAt int
}

func newWalker(n *Nav) walker {
	w := walker{nav: n}
	if n != nil {
		w.plan = nav.Planner{Engine: n.Engine, Budget: walkBudget, Water: n.Water}
		if n.Hier != nil {
			// The swim and drop searches weigh covered ground as the nav
			// cache was built, as the hierarchy's legs do (#698).
			w.plan = n.Hier.Planner(w.plan)
		}
	}
	return w
}

// reset starts a new walk to dest; a segment in flight runs out first.
func (w *walker) reset(dest Point, arrive int32, purpose walkPurpose) {
	w.dest, w.arrive, w.purpose = dest, arrive, purpose
	w.status, w.reason, w.endedAt = walkWalking, "", time.Time{}
	w.route = nil
	w.blocked, w.desync, w.watchdog, w.doors = 0, 0, 0, 0
	w.plan.Avoid.Clear()
	w.meter = walkMeter{}
}

// unreachable ends the walk with reason.
func (w *walker) unreachable(reason string) {
	w.status, w.reason, w.route = walkUnreachable, reason, nil
}

// failed reports the walk's reason when it ended unreachable, "" otherwise:
// the status snapshot shows it.
func (w *walker) failed() string {
	if w.status != walkUnreachable {
		return ""
	}
	return "unreachable: " + w.reason
}

// goTo is the next packet of a walk to dest: done once the bot stands within
// arrive of it (horizontally), unreachable when no route there holds. Each
// segment goes out from standstill, one position tick after the previous
// one's modeled arrival (SelfState.arrival; the walk wake runs the decision
// then, Brain.walkWake), never during the bot's own swing or cast, and only
// after CanMove and the step-chain check pass from where the bot stands;
// or, at a checked corner, as a click-ahead before the previous one's end
// (#308, Brain.clickAhead): only when every line from the stretch the server
// can take the click on to the next waypoint passes the checks. The bot
// stands up first.
//
// Pacing: one MoveBackwardToLocation per segment through the frame pacer
// (gateNone); a segment waits for the previous one's answer plus its arrival
// and one tick, or its answer and its arrival less A and one tick for a
// click-ahead, so at most 10 walker moves a second (16-unit segments) and
// about one a second typically, far below the server's 80 frames/s.
// /unstuck (RequestUserCommand) has no server gate (client_ingame.go
// handleRequestUserCommand): where no route leaves (planRoute: isolated
// ground, water it cannot swim out of, a pinned standing point) or the bot
// is shut in by closed doors (Brain.shutIn) the walker
// asks it at least escapeRetry apart while no recall cast runs, and at most
// escapeTries times in escapeEvery.
//
// A walk that ended unreachable stays so for walkRetry, then a goTo to the
// same place starts afresh; a new destination or purpose, or the bot's own
// teleport, starts afresh at once.
func (b *Brain) goTo(dest Point, arrive int32, purpose walkPurpose, now time.Time) (Action, walkStatus) {
	a, st := b.walkStep(dest, arrive, purpose, now)
	if w := &b.walk; st == walkUnreachable && w.endedAt.IsZero() {
		w.endedAt = now
	}
	return a, st
}

func (b *Brain) walkStep(dest Point, arrive int32, purpose walkPurpose, now time.Time) (Action, walkStatus) {
	w := &b.walk
	w.asked = true
	if w.nav == nil {
		w.status, w.reason = walkUnreachable, reasonNoNav
		return Action{}, walkUnreachable
	}
	if w.dest == (Point{}) || horizontal2(w.dest, dest) > walkSameDest*walkSameDest || w.purpose != purpose ||
		w.status == walkUnreachable && !w.endedAt.IsZero() && now.Sub(w.endedAt) >= walkRetry {
		w.reset(dest, arrive, purpose)
	}
	w.arrive = arrive
	if w.status == walkUnreachable {
		return Action{}, walkUnreachable
	}
	s := &b.world.Self
	if w.seg.sentAt != (time.Time{}) {
		if a, ok := b.clickAhead(now); ok {
			return a, walkWalking
		}
		if !w.segmentDone(now, s.Arrival()) {
			return Action{}, w.status
		}
		if w.status == walkUnreachable {
			return Action{}, walkUnreachable
		}
	}
	if w.held {
		if now.Before(b.holdEnd()) {
			return Action{}, walkWalking
		}
		w.held = false
	}
	if w.escaping {
		if s.Casting(now) || now.Sub(escapeWait(w.escapeAt, s.castEnd)) < escapeRetry {
			return Action{}, walkWalking
		}
		// The /unstuck was refused or its recall cut short: the bot stands
		// where it stood, and the walk plans (and asks) again.
		w.escaping = false
	}
	pos := b.standing(now)
	if horizontal2(pos, w.dest) <= int64(arrive)*int64(arrive) && !s.Moving(now) {
		w.status, w.route = walkArrived, nil
		b.meterArrived(now)
		return Action{}, walkArrived
	}
	w.status = walkWalking
	if s.Moving(now) || s.Casting(now) || s.Swinging(now) {
		return Action{}, walkWalking
	}
	if s.Sitting {
		return b.toggle(now), walkWalking
	}
	b.trackWet(now)
	b.walker()
	if len(w.route) == 0 {
		if a, ok := b.planWalk(pos, now); !ok {
			return a, w.status
		}
	}
	to := w.route[0]
	if !w.verified(pos) && !w.checkSegment(pos, to) {
		// The door state or the bot's position changed since the route
		// was planned: plan again from here next decision.
		w.route = nil
		if w.watchdog++; w.watchdog >= walkMaxWatchdog {
			w.unreachable(reasonWatchdog)
			return Action{}, walkUnreachable
		}
		return Action{}, walkWalking
	}
	w.next = segment{from: pos, to: to}
	a := moveAction(to, pos)
	a.walk = true
	return a, walkWalking
}

// holdEnd is when the hold after a desync or door replan ends (walker.held):
// one position tick plus A past the modeled end of the last leg of the
// server's move received. The server sends each next leg of a route it
// answered with at the end of the one before (move/creature.go
// finishLocked, controller.go segmentAdvanced), and every leg received
// moves the modeled end, so the hold ends only once no leg came within
// that time.
func (b *Brain) holdEnd() time.Time {
	s := &b.world.Self
	return s.Arrival().Add(positionTick + s.Lag())
}

// walker is the bot's walker with its checks sized for the bot as it is
// now: the longest later step is the bot's speed times Emax, and the
// collision height its own. Every check of a segment or a straight line
// goes through it. Its routes take segments up to the current walk's cap
// (walkPurpose.segmentCap).
func (b *Brain) walker() *walker {
	s, w := &b.world.Self, &b.walk
	w.plan.Lmax = float64(max(s.RunSpeed, s.WalkSpeed)) * navEmax.Seconds()
	w.plan.CollisionHeight = cmpOr(s.CollisionHeight, defaultCollisionHeight)
	w.breath = float64(s.SwimSpeed) * swimBreath.Seconds()
	w.plan.Swim = w.breath
	if w.purpose.follows() && w.nav != nil {
		// Never under one breath: the step checks of a swim leg need a swim
		// limit above zero, and a bot already in water must swim ashore.
		w.plan.Swim = max(w.breath, b.followSwim(b.clock.Now()))
	}
	w.plan.MaxSegment = w.purpose.segmentCap()
	return w
}

// standing is where the bot stands at now, on its floor: the end of the
// last segment it arrived at when the server's position agrees, else the
// server's position snapped to the layer nearest it. It is the origin of a
// segment sent from standstill only (walkStep sends none while the bot
// moves); a click-ahead's origin is its fan (Brain.clickAhead).
func (b *Brain) standing(now time.Time) Point {
	w, pos := &b.walk, b.world.Self.Position(now)
	if w.floor.X == pos.X && w.floor.Y == pos.Y {
		return w.floor
	}
	if b.walker().nav == nil {
		return pos
	}
	if c, ok := w.plan.Locate(toLoc(pos)); ok {
		pos.Z = int32(c.Z)
	}
	return pos
}

// planCheck is what a route's plan verified: every segment of a hierarchy
// route passed CanMove over the shared engine, doors included, and the
// step-chain check (nav.Planner.pull, the checks segmentOK makes) with the
// planner's step and collision height, the door table's change count read
// before the search (Nav.doorChanges). A route from any other planner
// (a drop, a swim) has ok unset.
type planCheck struct {
	ok           bool
	doors        uint64
	lmax, height float64
}

// verified reports whether the segment from pos to route[0] is one the plan
// verified, so walkStep sends it without checking it again (#566): route
// is still the tail of the planned route, pos is exactly the waypoint before
// route[0] (the plan's start, or the end of the segment the bot arrived at:
// standing re-snaps any other position), no door changed since the plan,
// and the planner checks with the step and collision height it planned
// with. A door toggled while the plan ran counts as changed. Any other
// segment is checked as before.
func (w *walker) verified(pos Point) bool {
	c, k := &w.checked, len(w.planned)-len(w.route)
	return c.ok && k >= 1 && len(w.route) > 0 && &w.planned[k] == &w.route[0] && w.planned[k-1] == pos &&
		c.doors == w.nav.DoorChanges() && c.lmax == w.plan.Lmax && c.height == w.plan.CollisionHeight
}

// checkSegment is segmentOK for the segment walkStep is about to send,
// counted in checks.
func (w *walker) checkSegment(from, to Point) bool {
	w.checks++
	return w.segmentOK(from, to)
}

// segmentOK reports whether the segment from from to to passes CanMove on
// the shared engine, doors included, and the step-chain check: the open
// corridor test, else the exact check.
func (w *walker) segmentOK(from, to Point) bool {
	a, b := toLoc(from), toLoc(to)
	if !w.nav.Engine.CanMove(a.X, a.Y, a.Z, b.X, b.Y, b.Z) {
		return false
	}
	return w.plan.CorridorOpen(a, b) || w.plan.StepChainOK(a, b)
}

// segmentDone reports whether the segment in flight is over at now: it was
// answered and one tick passed since end, the bot's own move's modeled
// arrival. The watchdog counts a segment unanswered past walkAnswerWait, or
// still on its way past its deadline, and ends the route after
// walkMaxWatchdog of them.
func (w *walker) segmentDone(now, end time.Time) bool {
	seg := &w.seg
	switch {
	case !seg.answered && now.Sub(seg.sentAt) >= walkAnswerWait,
		seg.answered && now.After(seg.deadline):
		if !seg.answered {
			w.late = append(w.late, *seg)
			w.late = w.late[max(len(w.late)-walkMaxWatchdog, 0):]
		} else {
			// Its start was answered, so its blocked correction may still
			// come, after the next click is sent.
			w.stale = *seg
		}
		w.seg, w.route = segment{}, nil
		if w.watchdog++; w.watchdog >= walkMaxWatchdog {
			w.unreachable(reasonWatchdog)
		}
		return true
	case !seg.answered || now.Before(end.Add(positionTick)):
		return false
	}
	w.floor = seg.to
	w.meter.arrivedAt = end
	w.seg = segment{}
	if len(w.route) > 0 {
		w.route = w.route[1:]
	}
	return true
}

// lateAnswer reports whether the bot's move toward dest, one that is no
// blocked correction, is the late answer of a segment the watchdog gave up
// unanswered rather than the answer of the segment in flight, and that
// segment's end (the segment itself). The server takes the bot's clicks in the order it receives
// them (network/movement.go startLiveMove) and the move carries no click's
// number, so such an answer reaches the bot ahead of the one in flight; it
// does when the bot's process stalls past walkAnswerWait (#1274). A dest the
// segment in flight clicked is its own answer. Any other move means the
// server is past the given-up clicks: they are forgotten, and with them the
// blocked correction one may have left (walker.stale). A late answer leaves
// its segment as walker.stale: the server blocks a walk after its start
// frame, before it takes the click after it (#1309). The next leg of that
// segment's route, if the server routes it, is a move toward elsewhere that
// cannot be told from the segment in flight's own desync: it is read as that
// (docs/navigation.md, "Answers of earlier clicks").
func (w *walker) lateAnswer(dest Point) (givenUp segment, late bool) {
	inFlight := !w.seg.sentAt.IsZero() && !w.seg.answered
	if !inFlight || horizontal2(dest, w.seg.to) > walkSlop*walkSlop {
		for i, seg := range w.late {
			if horizontal2(dest, seg.to) <= walkSlop*walkSlop {
				w.late = w.late[i+1:]
				if inFlight {
					w.stale = seg
				}
				return seg, inFlight
			}
		}
	}
	w.late, w.stale = nil, segment{}
	return segment{}, false
}

// foreignPending reports whether the segment in flight went out while a
// click of another rule, sent before it, may be unanswered: the server
// answers the clicks in the order it takes them (network/movement.go
// startLiveMove), so what it sends for that click reaches the bot ahead of
// the segment's answer. A click older than walkForeignWait is past: a move
// the server rejects (ActionFailed) sends no answer (#1309).
func (w *walker) foreignPending() bool {
	seg := &w.seg
	return !w.foreignAt.IsZero() && !seg.sentAt.IsZero() && !seg.answered &&
		!seg.sentAt.Before(w.foreignAt) && seg.sentAt.Sub(w.foreignAt) < walkForeignWait
}

// planWalk plans the route from pos, the bot standing there, to the walk's
// destination (planRoute), and records the plan's outcome and how long it
// took on the injected clock (botmetrics.Bot.NavPlan): the one place every
// walk plans, whatever rule asked for it (#497).
func (b *Brain) planWalk(pos Point, now time.Time) (Action, bool) {
	w := &b.walk
	// A karma bot's walk keeps karmaClear from towns and guards (its karma
	// route, docs/pvp/karma.md); none without karma. Every walk keeps out
	// of the running battlefields it does not fight in (docs/pvp/siege.md
	// "Not taking part").
	karma, siege := b.karmaArea(pos, w.dest), b.siegeArea(pos, w.dest, now)
	// A follower's swim is budgeted on the monsters in water too.
	if w.swimMobs = 0; w.purpose.follows() {
		w.swimMobs = b.swimMonsters(now)
	}
	b.walker()
	w.plan.Avoid.Area = joinAreas(karma, siege)
	start := b.clock.Now()
	a, ok := b.planRoute(pos, now)
	if !ok && siege != nil && w.status == walkUnreachable && (w.reason == reasonNoRoute || w.reason == reasonBlocked || w.reason == reasonBudget) {
		// No way around the battlefields: the walk crosses them as before,
		// and ruleSiegeLeave walks the bot out of one it enters.
		w.status, w.reason = walkWalking, ""
		w.plan.Avoid.Area = karma
		a, ok = b.planRoute(pos, now)
	}
	b.metrics.NavPlan(w.planOutcome(ok), b.clock.Now().Sub(start))
	if ok && w.purpose == walkPlace {
		// The bot can walk to a place: it is not shut in.
		w.shut.n = 0
	}
	if w.purpose.follows() {
		b.logFollowPlan(pos, ok)
		b.followWater(pos, ok, now)
	} else {
		w.wetGiveUp = false
	}
	return a, ok
}

// logFollowPlan logs, at debug, how a follower's plan from pos that just ran
// ended (#942): the route's kind (dry or swim), its horizontal length and
// its ratio to the straight line to the leader, with the dry and swim
// lengths it weighed (walker.swimAcross); else unreachable with the reason,
// or the /unstuck asked on isolated ground.
func (b *Brain) logFollowPlan(pos Point, ok bool) {
	if !b.log.Enabled(context.Background(), slog.LevelDebug) {
		return
	}
	w := &b.walk
	line := math.Sqrt(float64(horizontal2(pos, w.dest)))
	args := []any{"from", pos, "to", w.dest, "straight", int(math.Round(line))}
	switch {
	case ok:
		route := make([]location.Location, len(w.planned))
		for i, p := range w.planned {
			route[i] = toLoc(p)
		}
		kind := "dry"
		if w.plan.LongestSwim(route) > 0 {
			kind = "swim"
		}
		n := routeLength(route)
		args = append(args, "kind", kind, "length", int(math.Round(n)))
		if line > 0 {
			args = append(args, "ratio", math.Round(100*n/line)/100)
		}
		if w.weighed.dry > 0 {
			args = append(args, "weighed_dry", int(math.Round(w.weighed.dry)), "weighed_swim", int(math.Round(w.weighed.swim)))
		}
	case w.status == walkUnreachable:
		args = append(args, "kind", "unreachable", "reason", w.reason, "swim", int(w.plan.Swim))
	default:
		args = append(args, "kind", "unstuck")
	}
	b.log.Debug("follow plan", args...)
}

// joinAreas is the planner area holding the columns a or c holds, nil when
// both are.
func joinAreas(a, c func(x, y int) bool) func(x, y int) bool {
	switch {
	case a == nil:
		return c
	case c == nil:
		return a
	}
	return func(x, y int) bool { return a(x, y) || c(x, y) }
}

// planOutcome is how the plan that just ran ended: ok with a route, else
// the walk's unreachable reason; a plan that neither found a route nor
// ended the walk asked /unstuck, for closed doors (door) or else counted as
// isolated ground.
func (w *walker) planOutcome(ok bool) botmetrics.PlanOutcome {
	switch {
	case ok:
		return botmetrics.PlanOK
	case w.status != walkUnreachable && w.reason != reasonDoor:
		return botmetrics.PlanIsolated
	}
	switch w.reason {
	case reasonBudget:
		return botmetrics.PlanBudget
	case reasonDoor:
		return botmetrics.PlanDoor
	case reasonBlocked:
		return botmetrics.PlanBlocked
	case reasonIsolated:
		return botmetrics.PlanIsolated
	case reasonNoNav:
		return botmetrics.PlanNoNav
	}
	return botmetrics.PlanNoRoute
}

// planRoute plans the route from pos, the bot standing there, to the walk's
// destination. Isolated ground takes /unstuck, asked again while the recall
// does not land the bot, under the breaker, and so does the standing point
// walkPinnedWalks walks in a row ended blocked at (walker.pinned, #972), and
// so does a bot shut in by closed doors (Brain.shutIn, #1622), once the
// search still found no way but through one;
// one-way-out ground first drops into the nearest abstract SCC it reaches.
// It reports false with the packet to send (none, or the /unstuck) when
// there is no route to walk yet.
func (b *Brain) planRoute(pos Point, now time.Time) (Action, bool) {
	w := &b.walk
	if w.pinned.walks >= walkPinnedWalks && horizontal2(pos, w.pinned.at) <= walkSlop*walkSlop {
		// Every way the planner finds from here the server ends at its
		// start: its step differs from every check the planner makes (a
		// bot held over water under a deck, acis_golang#5637).
		return b.walkEscape(pos, reasonBlocked, "walks end blocked where it stands", now)
	}
	h := w.nav.Hier
	from := toLoc(pos)
	cell, ok := w.plan.Locate(from)
	if !ok {
		w.unreachable(reasonNoNav)
		return Action{}, false
	}
	cur, err := h.Locate(cell, &w.pins)
	if err != nil {
		w.unreachable(reasonNoNav)
		return Action{}, false
	}
	w.pins.Current = cur
	w.weighed.dry, w.weighed.swim = 0, 0
	w.swimRefused = false
	// The door count is read before the search reads the door state, so a
	// door toggled while it runs leaves the route's segments to be checked.
	doors := w.nav.DoorChanges()
	hier := false
	var route []location.Location
	switch cur.Kind() {
	case nav.Isolated:
		// The hierarchy keeps out of water, so a bot in water stands on
		// ground it calls isolated: it swims out, to the destination when
		// one breath's swim reaches it, else to the nearest landing however
		// far (swimOut), and plans on from there once it lands. The server
		// swims it only while the zone holds the height it holds the bot
		// at (move/creature.go, the swim flag at the leg's origin): one held
		// above the zone's top over a floor in water steps as on ground,
		// from that height, which the floor-snapped plan does not model
		// (#972, acis_golang#5637).
		why := "isolated ground"
		if w.nav.Water.Contains(from.X, from.Y, from.Z) {
			why = "held above the water"
			if w.nav.Water.Contains(from.X, from.Y, int(b.world.Self.Position(now).Z)) {
				if route, ok := w.swimRoute(from); ok {
					w.take(route)
					return Action{}, true
				}
				if route, ok := b.swimOut(from, w.swimFor(), w.landsFor()); ok {
					w.take(route)
					return Action{}, true
				}
				why = "in water, no landing in reach"
			}
		}
		// No abstract SCC is reachable from here (a closed pit, the restart
		// area of acis_golang#5412): only /unstuck leaves it.
		return b.walkEscape(pos, reasonIsolated, why, now)
	default:
		to, same, ok := w.target(w.dest)
		switch {
		case cur.Kind() == nav.OneWayOut:
			// Drop into an abstract SCC first, whatever the destination:
			// the next plan routes from there with the hierarchy.
			route, err = w.drop(from, cur)
		case ok && !same:
			// A one-way drop toward the destination: the hierarchy routes
			// across it over the SCCs between, so a far leader costs no
			// more cells than one in the bot's SCC.
			route, err = h.RouteOneWay(&w.plan, from, to, w.nav.Closed())
			hier = true
		case ok:
			route, err = h.Route(&w.plan, from, to, w.nav.Closed())
			hier = true
		default:
			if route, ok = w.swimRoute(from); !ok {
				w.unreachable(reasonNoRoute)
				return Action{}, false
			}
		}
	}
	if errors.Is(err, nav.ErrWater) || errors.Is(err, nav.ErrUnreachable) || errors.Is(err, nav.ErrBudget) {
		if r, ok := w.swimRoute(from); ok {
			route, err, hier = r, nil, false
		}
	}
	if hier && err == nil {
		if r, ok := w.swimAcross(from, route); ok {
			route, hier = r, false
		}
	}
	switch {
	case errors.Is(err, nav.ErrDoor):
		if b.shutIn() {
			return b.walkEscape(pos, reasonDoor, "shut in by closed doors", now)
		}
		w.unreachable(reasonDoor)
		return Action{}, false
	case errors.Is(err, nav.ErrBudget):
		w.unreachable(reasonBudget)
		return Action{}, false
	case errors.Is(err, nav.ErrUnreachable) && w.plan.Avoid.Len() > 0:
		// The refused segments' columns cut every way left.
		w.unreachable(reasonBlocked)
		return Action{}, false
	case err != nil || len(route) < 2:
		w.unreachable(reasonNoRoute)
		return Action{}, false
	}
	w.take(route)
	if hier {
		w.checked = planCheck{ok: true, doors: doors, lmax: w.plan.Lmax, height: w.plan.CollisionHeight}
	}
	return Action{}, true
}

// walkEscape asks /unstuck for the walk from pos, which no route leaves
// (why), unless the server refused it for good or the breaker is open: then
// the walk ends unreachable with reason. Between two asks the walker waits
// escapeRetry from the ask, or from the end of the recall cast when one ran
// (walkStep). Each ask logs one INFO line, so at most escapeTries in
// escapeEvery.
func (b *Brain) walkEscape(pos Point, reason, why string, now time.Time) (Action, bool) {
	w := &b.walk
	if w.escapeRefused || b.escape.open(now) {
		w.unreachable(reason)
		return Action{}, false
	}
	// The plan's outcome reads why the walk asked (planOutcome).
	w.reason = reason
	w.escaping = true
	b.log.Info("walk asks /unstuck", "at", logPoint(pos), "why", why, "blocked_walks", w.pinned.walks)
	a := escapeAction()
	a.walk = true
	return a, false
}

// A bot is shut in by closed doors once its walks to a place ended for a
// closed door toward walkShutPlaces places, each walkShutApart from the
// others, with no walk to a place finding a route between them (#1622,
// docs/walking.md "Shut in by closed doors"). One place behind a door, asked
// again every walkRetry, never counts twice, and a player who moves about a
// closed room stays one place.
const (
	walkShutPlaces = 6
	walkShutApart  = 1000
)

// shutRun is the places of the run so far. It outlives a reset.
type shutRun struct {
	at [walkShutPlaces]Point
	n  int
}

// add takes a walk toward dest that ended for a closed door and reports
// whether the run holds walkShutPlaces places.
func (r *shutRun) add(dest Point) bool {
	near := func(p Point) bool { return horizontal2(p, dest) < walkShutApart*walkShutApart }
	if r.n < len(r.at) && !slices.ContainsFunc(r.at[:r.n], near) {
		r.at[r.n] = dest
		r.n++
	}
	return r.n == len(r.at)
}

// shutIn takes the walk whose plan found no way but through a closed door and
// reports whether it may leave by /unstuck. Only a walk to a place counts: a
// mob, a pickup or a leader behind a door says nothing of the bot. A member
// of a party it does not lead, a bot whose clan holds a clan hall (the bot
// knows no hall's ground, and the siegable halls are where bots get shut in)
// and one taking part in a siege keep their place.
func (b *Brain) shutIn() bool {
	w := &b.walk
	if w.purpose != walkPlace {
		return false
	}
	if p := &b.world.Party; p.In() && !b.leading() || b.world.Clan.HallID != 0 || b.siegeOn() {
		w.shut.n = 0
		return false
	}
	return w.shut.add(w.dest)
}

// take makes route, from the bot's standing point on, the walk's route,
// verified by no check of its plan (planRoute records a hierarchy plan's).
func (w *walker) take(route []location.Location) {
	w.planned = w.planned[:0]
	for _, l := range route {
		w.planned = append(w.planned, fromLoc(l))
	}
	w.route = w.planned[1:]
	w.checked = planCheck{}
}

// swimRoute is the swimming cell planner's route from from to the walk's
// destination, for a walk the hierarchy cannot route: the hierarchy keeps
// out of water, so a destination only water reaches, or a bot in water, has
// no hierarchy route (docs/navigation.md, "Swimming"). It tries only with a
// breath to swim on and water near the way, as a failed search spends up
// to walkBudget cells. Only a follower swims to a destination in water,
// after a leader who went there: a bot left standing in water drowns once
// its breath runs out, so any other place in water (a farming spot on the
// sea floor) stays unreachable.
func (w *walker) swimRoute(from location.Location) ([]location.Location, bool) {
	to := toLoc(w.dest)
	if !w.nav.Water.Near(from, to, walkSwimNear) {
		return nil, false
	}
	if w.plan.Swim <= 0 {
		w.swimRefused = w.purpose.follows()
		return nil, false
	}
	if c, ok := w.plan.Locate(to); ok && !w.purpose.follows() && w.nav.Water.Contains(to.X, to.Y, int(c.Z)) {
		return nil, false
	}
	route, err := w.plan.Route(from, to)
	if err != nil || len(route) < 2 {
		w.swimRefused = w.purpose.follows()
		return nil, false
	}
	return route, true
}

// swimAcross is the swimming planner's route for a follower whose dry route
// dry goes far around water to the leader, a river with a far bridge: the
// hierarchy keeps out of water, so it finds a dry way of any length first.
// The swim wins when one breath covers each stretch of it (Planner.Route,
// swimRoute) and dry is both swimDetourRatio times and swimDetourMin units
// longer than it (swimPays), lengths measured horizontally. A swim is never
// shorter than the straight line, so a dry route that does not pay against
// the straight line skips the swim search: a moving leader's follower
// plans again every segment, and a failed search spends walkBudget cells;
// nor is it searched again near where one kept the dry route (keptDry).
// Any other walk keeps its dry route (docs/navigation.md, "Swimming").
func (w *walker) swimAcross(from location.Location, dry []location.Location) ([]location.Location, bool) {
	if !w.purpose.follows() || len(dry) < 2 {
		return nil, false
	}
	d := routeLength(dry)
	if !swimPays(d, horizontalDist(dry[0], dry[len(dry)-1])) {
		return nil, false
	}
	to, k := toLoc(w.dest), &w.keptDry
	if k.ok && horizontalDist(k.from, from) < swimReweigh && horizontalDist(k.to, to) < swimReweigh && w.plan.Swim <= swimRegrow*k.swim {
		return nil, false
	}
	swim, ok := w.swimRoute(from)
	// Past one breath the planner falls back to a dry cell route: no swim.
	if ok && w.plan.LongestSwim(swim) > 0 {
		s := routeLength(swim)
		w.weighed.dry, w.weighed.swim = d, s
		if swimPays(d, s) {
			k.ok = false
			return swim, true
		}
	}
	k.from, k.to, k.swim, k.ok = from, to, w.plan.Swim, true
	return nil, false
}

// swimPays reports whether a dry route dry units long is long enough past a
// swim swim units long for a follower to swim (walker.swimAcross).
func swimPays(dry, swim float64) bool {
	return dry >= swimDetourRatio*swim && dry-swim >= swimDetourMin
}

// routeLength is the horizontal length of route.
func routeLength(route []location.Location) float64 {
	var n float64
	for i := 1; i < len(route); i++ {
		n += horizontalDist(route[i-1], route[i])
	}
	return n
}

// horizontalDist is the horizontal distance from a to b.
func horizontalDist(a, b location.Location) float64 {
	return math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
}

// swimFor is what the walk's swimOut search looks for (landsFor depends on
// the destination and on whether the walk may take one-way drops).
func (w *walker) swimFor() swimFor {
	return swimFor{walk: true, dest: w.dest, drops: w.purpose.drops()}
}

// landsFor is the landing a walk swimming out (Brain.swimOut) takes: one the
// walk's next plan routes on to its destination from, in the destination's
// SCC, or reaching it one way for a walk that may take one-way drops
// (walker.target); any when the destination is in no abstract SCC (a
// follower's leader in water).
func (w *walker) landsFor() func(navPoint) bool {
	h := w.nav.Hier
	c, ok := w.plan.Locate(toLoc(w.dest))
	if !ok {
		return func(navPoint) bool { return true }
	}
	dest, err := h.Locate(c, nil)
	if err != nil || dest.Kind() != nav.InSCC {
		return func(navPoint) bool { return true }
	}
	return func(land navPoint) bool {
		return h.SameSCC(land.m, dest) || w.purpose.drops() && h.Reachable(land.m, dest)
	}
}

// target is dest on walkable ground in the bot's SCC: dest itself, or the
// walkable cell nearest it within the walk's arrive radius. A walk that may
// take one-way drops (walkPurpose.drops) also takes ground the bot only
// reaches one way, unless that ground is isolated; same is false for it.
func (w *walker) target(dest Point) (to location.Location, same, ok bool) {
	at := toLoc(dest)
	h := w.nav.Hier
	try := func(c nav.Cell) (location.Location, bool, bool) {
		m, err := h.Locate(c, &w.pins)
		if err != nil {
			return location.Location{}, false, false
		}
		same := h.SameSCC(w.pins.Current, m)
		if !same && (!w.purpose.drops() || m.Kind() == nav.Isolated || !h.Reachable(w.pins.Current, m)) {
			return location.Location{}, false, false
		}
		w.pins.Destination = m
		return location.Location{X: at.X, Y: at.Y, Z: int(c.Z)}, same, true
	}
	if c, ok := w.plan.Locate(at); ok {
		if l, same, ok := try(c); ok {
			return l, same, true
		}
	}
	c, ok := w.plan.NearestWalkable(at, float64(max(w.arrive, walkSlop)))
	if !ok {
		return location.Location{}, false, false
	}
	l, same, ok := try(c)
	if ok {
		l.X, l.Y = engine.WorldX(c.X), engine.WorldY(c.Y)
	}
	return l, same, ok
}

// openClear is how far over a point a layer of its geodata cell may lie
// with the point still in the open (walker.open): more than a step's climb,
// less than a storey.
const openClear = 64

// open reports whether p, on its cell's layer, is in the open: no layer of
// the cell lies more than openClear over it, so no roof, upper floor or
// deck covers it. Every point is open without geodata.
func (w *walker) open(p Point) bool {
	if w.nav == nil {
		return true
	}
	var buf [block.MaxLayers]block.Cell
	for _, c := range w.nav.Engine.AppendLayers(buf[:0], engine.GeoX(int(p.X)), engine.GeoY(int(p.Y))) {
		if int32(c.Height) > p.Z+openClear {
			return false
		}
	}
	return true
}

// inSCC is p moved toward at onto ground of at's SCC: the first point of the
// line from p to at, a cell apart, whose cell (on the layer nearest at's
// height) shares at's SCC; at itself when none does or at has no member, p
// as it is without geodata. A follow slot drawn behind the leader across a
// wall or down a ledge, or a flee or drift point past a wall's far side,
// becomes ground the walker plans to.
func (w *walker) inSCC(at, p Point) Point {
	if w.nav == nil {
		return p
	}
	h := w.nav.Hier
	ac, ok := w.plan.Locate(toLoc(at))
	if !ok {
		return p
	}
	am, err := h.Locate(ac, nil)
	if err != nil {
		return p
	}
	n := int(math.Sqrt(float64(horizontal2(at, p))) / walkSlop)
	for i := range n {
		f := float64(i) / float64(n)
		q := Point{
			X: p.X + int32(math.Round(float64(at.X-p.X)*f)),
			Y: p.Y + int32(math.Round(float64(at.Y-p.Y)*f)),
			Z: at.Z,
		}
		c, ok := w.plan.Locate(toLoc(q))
		if !ok {
			continue
		}
		if m, err := h.Locate(c, nil); err == nil && h.SameSCC(am, m) {
			q.Z = int32(c.Z)
			return q
		}
	}
	at.Z = int32(ac.Z)
	return at
}

// drop is the one checked route from one-way-out ground at from into an
// abstract SCC its member cur reaches: one search (Planner.RouteToNearest)
// for the cheapest landing by path cost on a cell of such an SCC inside the
// box of walkDropCells around from. The way down may leave the box; only
// the landing is bounded by it. When no cell of the box at the bot's height
// is in such an SCC, there is no search: ErrUnreachable.
func (w *walker) drop(from location.Location, cur nav.Member) ([]location.Location, error) {
	h := w.nav.Hier
	cx, cy := engine.GeoX(from.X), engine.GeoY(from.Y)
	lands := func(c nav.Cell) bool {
		m, err := h.Locate(c, nil)
		return err == nil && m.Kind() == nav.InSCC && h.Reachable(cur, m)
	}
	if !w.dropInBox(from, lands) {
		return nil, nav.ErrUnreachable
	}
	return w.plan.RouteToNearest(from, func(c nav.Cell) bool {
		return abs(c.X-cx) <= walkDropCells && abs(c.Y-cy) <= walkDropCells && lands(c)
	})
}

// dropInBox reports whether a cell of the box of walkDropCells around from,
// on the layer nearest from's height, is one lands takes. It scans rings of
// cells outward from from, so a landing near the bot ends it early.
func (w *walker) dropInBox(from location.Location, lands func(nav.Cell) bool) bool {
	cx, cy := engine.GeoX(from.X), engine.GeoY(from.Y)
	for r := 1; r <= walkDropCells; r++ {
		for dx := -r; dx <= r; dx++ {
			for dy := -r; dy <= r; dy++ {
				if max(abs(dx), abs(dy)) != r {
					continue
				}
				c, ok := w.plan.Locate(location.Location{X: engine.WorldX(cx + dx), Y: engine.WorldY(cy + dy), Z: from.Z})
				if ok && lands(c) {
					return true
				}
			}
		}
	}
	return false
}

// sent records the walker's packet that went out at now. Any packet but a
// talk click ends the wait for a talk click's answer: its answer can no
// longer be told from the new action's.
func (w *walker) sent(a Action, now time.Time) {
	if a.kind != ActTalk {
		w.talkAt = time.Time{}
	}
	switch {
	case a.kind == ActMove && a.walk:
		w.prev = segment{}
		if w.next.ahead {
			// The segment in flight runs on until the server takes the
			// click; the route goes on from its end.
			w.prev = w.seg
			w.route = w.route[1:]
		}
		w.seg = w.next
		w.seg.sentAt = now
		w.seg.door = w.nav.Doors != nil && w.nav.Doors.Crosses(w.seg.from, w.seg.to)
	case a.kind == ActMove, a.kind == ActAttack, a.kind == ActTalk:
		// Another rule moved the bot (or clicked, which may walk it): the
		// route no longer starts where the bot stands. The server answers
		// the click ahead of the next segment's, and past the given-up
		// segments' (walker.foreignPending, walker.stale).
		w.seg, w.route = segment{}, nil
		w.meter = walkMeter{}
		w.stale = segment{}
		w.foreignAt, w.foreignMove = now, a.kind == ActMove
	case a.kind == ActUserCommand && a.walk:
		w.escapeAt = now
	case a.kind == ActUseItem && a.walk:
		w.scrollAt = now
	}
}

// observeWalk reads the server's answers to the walker's own segments
// (docs/navigation.md, "Server answers to its own moves"). The server ends a
// move whose step fails with its blocked correction, a MoveToLocation whose
// origin is its destination (move/controller.go blocked,
// BroadcastBlockedCorrection): before or after it answered the segment,
// short of the segment's end that is a blocked stop. An answer toward
// another destination is a desync (a door replan when the segment crosses
// a door). With no segment in flight, the blocked correction of a talk
// click's straight approach short of talking range is a blocked stop of the
// talk approach (targeting.go onPlayerArrivedBlocked; in range the server
// sends StopMove and opens the page). Any other move of the bot the walker
// did not send, a StopMove mid-segment (a stun, a stop) and a teleport drop
// the route; a teleport also starts the next walk afresh. Such a move that
// goes somewhere holds the walker as a desync does (walker.held). ActionFailed is no
// navigation signal.
//
// A move toward the end of a segment the watchdog gave up unanswered,
// ahead of the one in flight, is that segment's late answer (walker.lateAnswer).
// While the segment in flight is unanswered, a blocked correction away from
// where it started is an earlier click's, the given-up segment's or another
// rule's (Brain.earlierStop), and a move toward elsewhere after a click of
// another rule sent before the segment is a leg of that click's route
// (#1309): neither is the segment's answer.
//
// While a click-ahead is unanswered, a blocked correction or StopMove is the
// previous segment's (Brain.staleStop), and the click's answer is checked
// against its fan (Brain.aheadAnswered). A blocked correction at the end of
// an answered segment is its arrival: after a catch-up into a closed line
// the server's block stays set through the retarget and ends the walk as
// blocked where it arrives (creature.go moveToLocationLocked,
// arrivalHookLocked).
func (b *Brain) observeWalk(ev Event, now time.Time) {
	w, s := &b.walk, &b.world.Self
	if !w.talkAt.IsZero() && now.Sub(w.talkAt) > talkWait {
		w.talkAt = time.Time{}
	}
	switch e := ev.(type) {
	case MoveToLocation:
		if e.ObjectID != s.ObjectID {
			return
		}
		still := e.Origin.X == e.Dest.X && e.Origin.Y == e.Dest.Y
		seg := &w.seg
		if !still {
			if givenUp, late := w.lateAnswer(e.Dest); late {
				// Apply moves the bot as the server does; the segment in
				// flight waits for its own answer.
				b.log.Info("nav late answer", "to", logPoint(seg.to), "given_up", logPoint(givenUp.to),
					"server_origin", logPoint(e.Origin), "server_dest", logPoint(e.Dest))
				return
			}
			if w.foreignPending() && horizontal2(e.Dest, seg.to) > walkSlop*walkSlop {
				// A leg of the route of a click of another rule, sent before
				// the segment in flight: no answer to it, no desync (#1309).
				// The server sends every leg of a routed walk as a move, an
				// attack or talk approach's too.
				b.log.Info("nav foreign answer", "to", logPoint(seg.to), "move_click", w.foreignMove,
					"server_origin", logPoint(e.Origin), "server_dest", logPoint(e.Dest))
				if !w.foreignMove {
					// Such a click answers with a move only when routed; a
					// move that is the segment's own desync looks the same.
					// Drop the segment and hold, as a desync does, with no
					// counter.
					w.seg, w.route, w.foreignAt, w.held = segment{}, nil, time.Time{}, true
				}
				// A move click keeps its place while the segment waits: the
				// next legs of its route come the same way, and the
				// segment's own answer ends it.
				return
			}
		} else if b.earlierStop(e.Dest) {
			return
		}
		if !seg.answered && !(seg.ahead && still) {
			// The server is past the clicks sent before the segment in
			// flight: its own answer, or no segment's.
			w.stale, w.foreignAt = segment{}, time.Time{}
		}
		switch {
		case seg.ahead && !seg.answered && still:
			b.staleStop(e.Dest)
		case !seg.sentAt.IsZero() && !seg.answered:
			seg.answered = true
			seg.origin = e.Origin
			w.prev = segment{}
			w.answered(now.Sub(seg.sentAt), s)
			switch {
			case still:
				b.walkBlocked(e.Dest)
			case horizontal2(e.Dest, seg.to) > walkSlop*walkSlop:
				b.walkDesync(e)
			default:
				if seg.ahead {
					b.aheadAnswered(e.Origin)
				}
				w.pinned.walks = 0
				// The arrival model Apply builds from this answer next.
				end := s.Moved(now, e.Origin, e.Dest).End()
				seg.deadline = end.Add(end.Sub(now)/2 + walkSlack)
			}
		case !seg.sentAt.IsZero() && still:
			if horizontal2(e.Dest, seg.to) > walkSlop*walkSlop {
				b.walkBlocked(e.Dest)
				return
			}
			// Stopped on the segment's end: it arrived (Apply stands the
			// bot there at now).
			seg.deadline = now.Add(walkSlack)
		case still && !w.talkAt.IsZero():
			if horizontal2(e.Dest, w.talkTo) > visitTalkRange*visitTalkRange {
				b.talkBlocked()
			}
			w.talkAt = time.Time{}
			w.route = nil
		default:
			// Another rule's move, or the next leg of a route the server
			// answered a segment with: no answer to a click of the walker's.
			// Either may be a leg of a route the server walks, the other
			// rule's click routed as a segment's would be, whose next leg
			// reaches the bot about when it models this one's end: the
			// walker holds as after a desync (#502). A blocked correction
			// ends the server's move where it stands.
			w.seg, w.route = segment{}, nil
			w.held = !still
		}
	case StopMove:
		if e.ObjectID != s.ObjectID {
			return
		}
		// A talk click's approach in range: the page follows. The server's
		// own move stopped: a hold ends.
		w.talkAt = time.Time{}
		w.held = false
		end := w.seg.to
		if w.seg.ahead && !w.seg.answered {
			// The previous segment's stop, sent before the server took the
			// click: at its end it arrived.
			end = w.prev.to
		}
		if !w.seg.sentAt.IsZero() && horizontal2(e.Pos, end) > walkSlop*walkSlop {
			w.seg, w.route = segment{}, nil
		}
	case NpcHtmlMessage:
		w.talkAt = time.Time{}
	case TeleportToLocation:
		if e.ObjectID == s.ObjectID {
			// A recall the walker asked landed: if the landing is isolated
			// ground too (the restart area of acis_golang#5412), asking again
			// only repeats the five-minute cast, so the breaker opens for
			// escapeEvery from the landing.
			if w.escaping {
				b.escape.landed(now)
			}
			w.seg, w.route, w.escaping, w.held = segment{}, nil, false, false
			w.late, w.stale, w.foreignAt = nil, segment{}, time.Time{}
			w.escapeRefused, w.scrollAt, w.pinned.walks = false, time.Time{}, 0
			w.shut.n = 0
			w.dest = Point{}
		}
	case SystemMessage:
		// The server refuses /unstuck in the olympiad, observer mode, the
		// festival, jail and boss zones (network/usercommand.go
		// userCommandEscape): the walker stops asking until a teleport. A
		// refusal of rule "leader"'s ask is that rule's own (#335).
		if e.ID == msgNoUnstuckPetition && b.escape.walker && !w.escapeRefused {
			w.escaping, w.escapeRefused = false, true
			b.log.Warn("unstuck refused: the walker asks no more until a teleport")
		}
	}
}

// earlierStop takes a blocked correction received while the segment in flight
// is unanswered, when a click sent before it may own it. The server sends a
// click's start frame first, and its blocked correction after it, never
// with it (move/controller.go; blocked runs from a timer step), and takes the
// next click after that; so such a correction comes before the segment's
// own start frame. A segment's own first step closed at once is a start
// frame at its from, the standstill it was clicked from: a correction
// farther than walkSlop from there is no answer of the segment, and one at
// it cannot be told from one (the segment is charged, as before #1309). It
// belongs to the given-up segment whose start was answered (walker.stale),
// charged to it as to a click-ahead's previous segment (staleStop), or else
// to a click of another rule pending (walker.foreignPending), which charges
// nothing: the segment in flight keeps waiting for its own answer. It
// reports whether it took the correction.
func (b *Brain) earlierStop(stop Point) bool {
	w := &b.walk
	seg := &w.seg
	if seg.sentAt.IsZero() || seg.answered || seg.ahead || horizontal2(stop, seg.from) <= walkSlop*walkSlop {
		return false
	}
	switch {
	case !w.stale.sentAt.IsZero():
		stale := w.stale
		w.stale = segment{}
		b.chargeStale(stale, stop)
		b.log.Info("nav given-up segment's blocked correction", "to", logPoint(seg.to),
			"given_up", logPoint(stale.to), "server_stop", logPoint(stop))
	case w.foreignPending():
		w.foreignAt = time.Time{}
		b.log.Info("nav foreign blocked correction", "to", logPoint(seg.to), "server_stop", logPoint(stop))
	default:
		return false
	}
	return true
}

// walkBlocked takes a blocked stop at stop of the segment in flight: the
// step chain differed from the walker's check. It replans from the stop
// point, and every plan of this walk keeps out of the columns of the refused
// part of the segment: from the stop point one step and a cell on, then to
// the end of the next stretch only the exact check passed, or to the
// segment's end from a stop inside one (nav.Planner.BlockedEnd;
// docs/navigation.md, "Server answers to its own moves").
func (b *Brain) walkBlocked(stop Point) {
	b.chargeBlocked(b.walk.seg, stop)
	b.walk.seg = segment{}
}

// chargeBlocked takes a blocked stop at stop of seg (walkBlocked): it counts
// it, avoids the refused part of seg and drops the route. The walk's
// walkMaxBlocked-th ends it unreachable, unless it is the walkPinnedWalks-th
// walk in a row to end so where the server holds the bot (walker.pinned):
// that one plans again, into /unstuck (planRoute, #972).
func (b *Brain) chargeBlocked(seg segment, stop Point) {
	w := &b.walk
	b.metrics.NavBlocked()
	w.plan.Avoid.AddLine(toLoc(stop), w.plan.BlockedEnd(toLoc(seg.from), toLoc(seg.to), toLoc(stop)))
	w.route = nil
	if w.blocked++; w.blocked < walkMaxBlocked {
		return
	}
	switch {
	case horizontal2(stop, seg.from) > walkSlop*walkSlop:
		w.pinned.walks = 0
	case w.pinned.walks > 0 && horizontal2(stop, w.pinned.at) <= walkSlop*walkSlop:
		w.pinned.walks++
	default:
		w.pinned.at, w.pinned.walks = stop, 1
	}
	if w.pinned.walks < walkPinnedWalks {
		w.unreachable(reasonBlocked)
	}
}

// walkDesync takes the server's answer to the segment in flight toward
// another destination: it routed or truncated, so the bot's geodata or door
// state differs from the server's. A desync off a door logs the segment and
// the server's answer, so a run names the leg its check got wrong
// (docs/navigation.md, "Server answers to its own moves"). The walker
// holds until the server's move, every leg of its route, stands confirmed
// (walker.held), then replans: a routed answer cannot be told from a
// truncated one on the wire, so a door replan holds too.
func (b *Brain) walkDesync(answer MoveToLocation) {
	w := &b.walk
	seg := w.seg
	w.seg, w.route, w.held = segment{}, nil, true
	if seg.door {
		b.metrics.NavDoorReplan()
		if w.doors++; w.doors >= walkMaxDoor {
			w.unreachable(reasonDoor)
		}
		return
	}
	b.metrics.NavDesync()
	b.log.Warn("nav desync", "from", logPoint(seg.from), "to", logPoint(seg.to),
		"server_origin", logPoint(answer.Origin), "server_dest", logPoint(answer.Dest))
	if w.desync++; w.desync >= walkMaxDesync {
		w.unreachable(reasonDesync)
	}
}

// answered records lag, the answer latency of the segment in flight, and
// gives the bot's own move A, the maximum over the recent segments.
func (w *walker) answered(lag time.Duration, s *SelfState) {
	w.lags[w.lagAt] = lag
	w.lagAt = (w.lagAt + 1) % walkLags
	s.answerLag = slices.Max(w.lags[:])
}

// logPoint is p as a log value: x,y,z.
func logPoint(p Point) string { return fmt.Sprintf("%d,%d,%d", p.X, p.Y, p.Z) }

// talking records the talk click about to go out on an NPC standing at
// npc at now.
func (w *walker) talking(npc Point, now time.Time) { w.talkTo, w.talkAt = npc, now }

// talkBlocked takes the blocked correction that ends a click on an NPC whose
// straight approach stopped short of talking range (targeting.go
// onPlayerArrivedBlocked): a blocked stop of the talk approach.
func (b *Brain) talkBlocked() {
	b.metrics.NavBlocked()
	w := &b.walk
	w.talkFailed = true
	if w.blocked++; w.blocked >= walkMaxBlocked {
		w.unreachable(reasonBlocked)
	}
}

// lineOpen reports whether the straight line from the bot at from to a
// target at to holds for the server's straight, un-routed walks (a click on
// a creature or NPC, MoveToPawn): CanMove and the step-chain check, and the
// line keeps out of water (wetLine). Without geodata there is nothing to
// check against: the bot acts as it would.
func (w *walker) lineOpen(from, to Point) bool {
	if w.nav == nil {
		return true
	}
	a, b := w.onFloor(from), w.onFloor(to)
	return !w.wetLine(a, b, to) && w.segmentOK(fromLoc(a), fromLoc(b))
}

// onFloor is p on the floor the plan locates under it, p as is where none.
func (w *walker) onFloor(p Point) location.Location {
	l := toLoc(p)
	if c, ok := w.plan.Locate(l); ok {
		l.Z = int(c.Z)
	}
	return l
}

// chaseWet reports whether the server's follow of an attacked target, from
// the bot at from to the target now at to, walks into water as wetLine
// tells (#884): the target stepped in after the attack went out, and the
// server's MoveToPawn chase has no breath limit. Without geodata it is false.
func (w *walker) chaseWet(from, to Point) bool {
	if w.nav == nil {
		return false
	}
	return w.wetLine(w.onFloor(from), w.onFloor(to), to)
}

// wetLine reports whether the server's straight walk from a to b, both on
// their floors, ends in water or swims longer than one breath (plan.Swim) on
// the way, the in-water part measured as LongestSwim measures a route (#884):
// the walker keeps its routes out of water but for one-breath swim legs, and
// a click the server walks straight must not take the bot further out. raw
// is the target as seen, which a swimming one holds above its floor; the
// walk ends in water when either lies in a zone. Without water it is false.
func (w *walker) wetLine(a, b location.Location, raw Point) bool {
	water := w.plan.Water
	if water == nil {
		return false
	}
	if water.Contains(b.X, b.Y, b.Z) || water.Contains(int(raw.X), int(raw.Y), int(raw.Z)) {
		return true
	}
	return w.plan.LongestSwim([]location.Location{a, b}) > w.breath
}

// sightOpen reports whether the bot at from sees a target of collision
// height height at to (CanSeeActor with both heights): a bow shot or a
// cast in range needs no walk then. Without geodata it is true.
func (w *walker) sightOpen(from, to Point, height float64) bool {
	if w.nav == nil {
		return true
	}
	return w.nav.Engine.CanSeeActor(int(from.X), int(from.Y), int(from.Z), w.plan.CollisionHeight,
		int(to.X), int(to.Y), int(to.Z), height)
}

// pickUpOpen reports whether a pick-up of the item at item may go out from
// from: the server routes the walk to an item out of range
// (network/targeting.go), so the bot sends it only when CanMove onto the
// item's raw Z and the step chain hold from where it stands. Out of
// pickupStand the server walks the bot onto the item, so the item's cell
// must also lie in the bot's SCC: a straight walk down a ledge or into a
// pit would leave it on ground its walks never climb back from (#278). An
// item whose membership the hierarchy cannot tell is left to the straight
// check. A walk onto an item in water, or one that swims past a breath on
// the way, never goes out either (wetLine, #884): the bot picks it up from a
// dry stand point within pickupStand or gives it up. Without geodata it is
// true.
func (w *walker) pickUpOpen(from, item Point) bool {
	if w.nav == nil {
		return true
	}
	a := toLoc(from)
	fc, located := w.plan.Locate(a)
	if located {
		a.Z = int(fc.Z)
	}
	if !w.segmentOK(fromLoc(a), item) {
		return false
	}
	if within3(fromLoc(a), item, pickupStand) {
		return true
	}
	ic, ok := w.plan.Locate(toLoc(item))
	end := toLoc(item)
	if ok {
		end.Z = int(ic.Z)
	}
	if w.wetLine(a, end, item) {
		return false
	}
	if !located || !ok {
		return true
	}
	h := w.nav.Hier
	cur, err := h.Locate(fc, &w.pins)
	if err != nil {
		return true
	}
	m, err := h.Locate(ic, &w.pins)
	return err != nil || h.SameSCC(cur, m)
}

// standPoint is a point within rng of target at offering mode toward it,
// the nearest to the bot at from, in the bot's SCC.
func (w *walker) standPoint(from, at Point, rng float64, mode nav.StandMode, height float64) (Point, bool) {
	return w.standPointWhere(from, at, rng, mode, height, nil)
}

// standPointWhere is standPoint skipping, like a blocked one, every point
// accept (when set) rejects.
func (w *walker) standPointWhere(from, at Point, rng float64, mode nav.StandMode, height float64, accept func(Point) bool) (Point, bool) {
	if w.nav == nil {
		return Point{}, false
	}
	t := nav.Target{At: toLoc(at), Range: rng, Mode: mode, CollisionHeight: height}
	if accept != nil {
		t.Accept = func(l location.Location) bool { return accept(fromLoc(l)) }
	}
	l, ok := w.plan.StandPoint(toLoc(from), t)
	if !ok {
		return Point{}, false
	}
	c, ok := w.plan.Locate(l)
	if !ok {
		return Point{}, false
	}
	m, err := w.nav.Hier.Locate(c, &w.pins)
	if err != nil {
		return Point{}, false
	}
	// StandPoint is not restricted to the bot's SCC: refuse a point not
	// reachable from where the bot stands.
	fc, ok := w.plan.Locate(toLoc(from))
	if !ok {
		return Point{}, false
	}
	cur, err := w.nav.Hier.Locate(fc, &w.pins)
	if err != nil {
		return Point{}, false
	}
	w.pins.Current = cur
	if cur.Kind() == nav.InSCC && !w.nav.Hier.SameSCC(cur, m) {
		return Point{}, false
	}
	return fromLoc(l), true
}

// talkPoint is where the bot at from clicks an NPC at at when no stand
// point offers an open straight line to it (an NPC behind its counter or in
// its stall): the click's straight approach ends blocked, and a blocked stop
// within the server's interaction distance still talks (targeting.go
// onPlayerArrivedBlocked). It is from itself when that lies within rng of
// the NPC (in 3D, on its floor), else groundNear.
func (w *walker) talkPoint(from, at Point, rng float64) (Point, bool) {
	if w.nav == nil {
		return Point{}, false
	}
	fl := toLoc(from)
	if c, ok := w.plan.Locate(fl); ok {
		if fl.Z = int(c.Z); within3(fromLoc(fl), at, rng) {
			return fromLoc(fl), true
		}
	}
	return w.groundNear(from, at, rng)
}

// groundNear is the walkable cell of the bot's SCC nearest at within rng
// (in 3D, on its floor), the bot standing at from: at's own cell when at
// lies on that ground.
func (w *walker) groundNear(from, at Point, rng float64) (Point, bool) {
	if w.nav == nil {
		return Point{}, false
	}
	fc, ok := w.plan.Locate(toLoc(from))
	if !ok {
		return Point{}, false
	}
	h := w.nav.Hier
	cur, err := h.Locate(fc, &w.pins)
	if err != nil {
		return Point{}, false
	}
	w.pins.Current = cur
	c, ok := w.plan.NearestWalkableFunc(toLoc(at), rng, func(c nav.Cell) bool {
		if !within3(fromLoc(c.World()), at, rng) {
			return false
		}
		m, err := h.Locate(c, &w.pins)
		return err == nil && m.Kind() != nav.Isolated && (cur.Kind() != nav.InSCC || h.SameSCC(cur, m))
	})
	if !ok {
		return Point{}, false
	}
	return fromLoc(c.World()), true
}

// within3 reports whether p lies within rng of at in 3D.
func within3(p, at Point, rng float64) bool {
	return math.Hypot(math.Sqrt(float64(horizontal2(p, at))), float64(p.Z-at.Z)) <= rng
}

func toLoc(p Point) location.Location {
	return location.Location{X: int(p.X), Y: int(p.Y), Z: int(p.Z)}
}

func fromLoc(l location.Location) Point {
	return Point{X: int32(l.X), Y: int32(l.Y), Z: int32(l.Z)}
}

// horizontal2 is the squared horizontal distance between a and b.
func horizontal2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}

func cmpOr(v, def float64) float64 {
	if v > 0 {
		return v
	}
	return def
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// escapeWait is when the wait for an /unstuck asked at asked counts from:
// the end of the recall cast when one ran after it (the server teleports
// when the cast completes, so the TeleportToLocation lands just after
// castEnd), else when it was asked.
func escapeWait(asked, castEnd time.Time) time.Time {
	if castEnd.After(asked) {
		return castEnd
	}
	return asked
}
