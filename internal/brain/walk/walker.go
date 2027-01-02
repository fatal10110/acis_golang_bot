package walk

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
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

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
	// unanswered to a segment sent after it (Walker.foreignPending): its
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
	// moves (Purpose.segmentCap): a segment in flight cannot be cut
	// short, so a follower of a leader that moves, a melee approach or a
	// flight commits to at most this much toward a point gone stale
	// (docs/walking.md, "Follower and moving destinations"). A follower of
	// a leader that stands still takes the planner's long segments
	// (FollowStill, #344). A constant, not a persona knob: a persona's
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

// Status is where a walk stands after a decision.
type Status uint8

const (
	Walking Status = iota
	Arrived
	Unreachable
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

// Purpose is what a walk is for.
type Purpose uint8

const (
	Place Purpose = iota
	Talk
	Melee
	Pickup
	Ranged
	// Follow is a follower's walk to its slot behind a leader that
	// moves, and back to the leader after a death; FollowStill is the
	// same walk toward a leader that stands still (ruleFollow,
	// followState.still). Flee and Idle are a run away from an
	// attacker and an idle drift.
	Follow
	Flee
	Idle
	FollowStill
	// Leave is the walk off ground with no way, by water (Walker.LeaveGround).
	Leave
)

// follows reports whether a walk for p follows the leader, moving or not.
func (p Purpose) follows() bool { return p == Follow || p == FollowStill }

// drops reports whether a walk for p may take a one-way drop toward its
// destination: only following the leader does (docs/navigation.md,
// "Queries"), and never down to isolated ground only /unstuck leaves.
func (p Purpose) drops() bool { return p.follows() }

// segmentCap is the longest segment a walk for p plans: movingSegment
// toward a destination that moves (the slot behind a leader that moves, a
// monster closed in on, away from an attacker), zero (the planner's
// navSegment) toward a fixed one, the slot behind a leader that stands
// still included (#344).
func (p Purpose) segmentCap() float64 {
	switch p {
	case Follow, Melee, Flee:
		return movingSegment
	}
	return 0
}

// segment is one move the walker sent: from the server-confirmed standstill
// from to to, both on their floor. A click-ahead's from is the previous
// segment's end until its answer, then the answer's origin.
type segment struct {
	from, to botclient.Point
	sentAt   time.Time
	// answered is set by the server's MoveToLocation for it; deadline is
	// the watchdog's limit from then; origin is that answer's origin, where
	// the server's line starts. Its arrival is the bot's own move's modeled
	// end (SelfState.arrival).
	answered bool
	deadline time.Time
	origin   botclient.Point
	door     bool
	// ahead marks a click-ahead (walker_ahead.go): sent while the previous
	// segment still walked, from a point of the stretch fan0 to fan1 of
	// that segment. noAhead is set once no click-ahead may follow this
	// segment: its fan failed or its own answer missed its fan.
	ahead, noAhead bool
	fan0, fan1     botclient.Point
}

// walkLags is how many recent segments' answer latencies A is the
// maximum of (docs/walking.md, "One arrival model").
const walkLags = 8

// swimCache is the standing point of one search run with no avoided columns,
// what it looked for and its route, nil when it found no landing, set when ok
// (Walker.SwimOut): from the same point its route is taken again for any land
// that takes its landing, and its failure for the same swimFor only.
type swimCache struct {
	from  location.Location
	want  SwimFor
	route []location.Location
	ok    bool
}

// Walker walks the bot along routes it checked on its own geodata
// (docs/navigation.md, "Walker"; D13). It is owned by the brain goroutine: it
// starts no goroutine and sends nothing itself, GoTo returns the packet and
// the kernel's one send (the pacer and the connection's writer) sends it. A
// Walker without geodata (nil Nav) has every walk unreachable (reasonNoNav),
// which only non-walking personas run with (D13a).
type Walker struct {
	// The brain's inputs, set by New and never changed.
	world   *botclient.World
	clock   botclient.Clock
	log     *slog.Logger
	metrics *botmetrics.Bot
	hooks   Hooks
	// escape is the one breaker of every /unstuck the bot sends (Escape).
	escape Breaker

	nav  *botclient.Nav
	plan nav.Planner
	pins nav.Pins
	// last is the last hierarchy route searched (HierRoute), searches how many it ran.
	last     lastRoute
	searches int

	// dest, arrive and purpose are the walk asked for; status and reason
	// where it stands.
	dest    botclient.Point
	arrive  int32
	purpose Purpose
	status  Status
	reason  string
	// endedAt is when a decision first saw the walk unreachable.
	endedAt time.Time
	// route is the rest of the route: route[0] is the next segment's end.
	route []botclient.Point
	// planned is the route take took, its start first; route is a tail of
	// it while the walk keeps to that route. checked is what its plan
	// verified (walker.verified).
	planned []botclient.Point
	checked planCheck
	// routeCap is the segment cap the route was planned with, zero for the
	// planner's long segments (keepsRoute).
	routeCap float64
	// checks counts the segment checks walkStep ran (SegmentOK); a segment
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
	// flight (Walker.earlierStop); sentAt zero for none.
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
	floor botclient.Point
	// The failures of the route so far.
	blocked, desync, watchdog, doors int
	// held is set by a desync or door replan, and by a move of the bot's
	// the walker did not click (#502), until the server's own move stands
	// confirmed (Walker.HoldEnd, a StopMove, a blocked correction or a
	// teleport): the server may still be walking the route it answered with,
	// and a click sent before its next leg arrives takes that leg for its
	// answer (#501). It outlives a reset: the server's route does not end
	// with the walk.
	held bool
	// talkTo is where the NPC stood when the bot's last talk click went
	// out, talkAt when (zero for none pending); talkFailed is set when the
	// server's blocked correction ended that click's straight approach short
	// of talking range, so the visit walks to a new stand point.
	talkTo     botclient.Point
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
	// landing in reach went out (Walker.LeaveWater), zero before it and
	// after the bot's next teleport.
	scrollAt time.Time
	// recalled is what the walker knows of its own recall casts, leaving its
	// walk off ground with no way (#1684), ways and gates the verdicts of
	// Hooks.WayFrom and Hooks.GateFrom by abstract SCC.
	recalled recalls
	leaving  leaving
	ways     verdicts
	gates    verdicts
	// pinned is where the server held the bot when its last walk ended
	// blocked without moving it (its last refused segment stopped at its
	// start, the server's stop == start, #972), and how many walks in a row
	// did so there. It outlives a reset: walkPinnedWalks of them end the
	// last in /unstuck. A segment the server walks, or the bot's teleport,
	// clears it.
	pinned struct {
		at    botclient.Point
		walks int
	}
	// shut is the places the walks to a place ended for a closed door
	// toward (walker.shutIn, #1622). It outlives a reset; a walk to a place
	// that finds a route, or the bot's teleport, clears it.
	shut shutRun
	// swamFrom is the standing point of the last swim ashore past one
	// breath logged (Walker.SwimOut), so a pick and the walk from the same
	// point log it once.
	swamFrom location.Location
	// out and off are the last swim out search and the last search for the way
	// off ground with no way (Walker.SwimOut), apart so that neither drops the
	// other's failure.
	out, off swimCache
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
	// gateWait and searched are how long the swim searches since the last
	// TakeSwimTimes waited for the process's swim-out gate and ran under it.
	gateWait, searched time.Duration
	// lags are the answer latencies of the recent segments, lagAt the
	// next slot to fill.
	lags  [walkLags]time.Duration
	lagAt int
	// cause is why the next route plan is made, as far as the walk has seen
	// (planWalk counts it): reset sets it for a new or refused goal
	// (resetCause), and a dropped route under the same goal keeps the first
	// cause (replanFor).
	cause botmetrics.PlanCause
	// far is the last failed swim search of a follow plan to a far goal
	// (walker.swimFailed), swimSearches how many swim searches ran.
	far          farFailure
	swimSearches int
	// cells counts the cells the planner's searches expanded (Cells).
	cells int
}

// New is the walker of the bot whose world is world, walking on n (nil: no
// navigation). The clock times the plans (NavPlan) and the follower's swim
// budget; a nil log discards, a nil metrics counts nothing, and a zero Hooks
// is every feature absent.
func New(world *botclient.World, clock botclient.Clock, log *slog.Logger, metrics *botmetrics.Bot, n *botclient.Nav, hooks Hooks) *Walker {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	w := &Walker{world: world, clock: clock, log: log, metrics: metrics, hooks: hooks, nav: n}
	if n != nil {
		w.plan = nav.Planner{Engine: n.Engine, Budget: walkBudget, Water: n.Water}
		if n.Hier != nil {
			// The swim and drop searches weigh covered ground as the nav
			// cache was built, as the hierarchy's legs do (#698).
			w.plan = n.Hier.Planner(w.plan)
		}
		w.plan.Expanded = &w.cells
	}
	return w
}

// reset starts a new walk to dest; a segment in flight runs out first.
func (w *Walker) reset(dest botclient.Point, arrive int32, purpose Purpose) {
	w.dest, w.arrive, w.purpose = dest, arrive, purpose
	w.status, w.reason, w.endedAt = Walking, "", time.Time{}
	w.route = nil
	w.blocked, w.desync, w.watchdog, w.doors = 0, 0, 0, 0
	w.plan.Avoid.Clear()
	w.meter = walkMeter{}
}

// resetCause sets why the walk reset is about to start plans, from the walk it
// replaces: another goal (a follow's: a new slot), or the same one again
// after it ended unreachable. A change of purpose alone leaves the cause.
func (w *Walker) resetCause(dest botclient.Point, purpose Purpose) {
	switch {
	case w.dest == (botclient.Point{}) || horizontal2(w.dest, dest) > walkSameDest*walkSameDest ||
		purpose.follows() && w.OtherFloor(dest, w.dest):
		if purpose.follows() {
			w.cause = botmetrics.CauseNewSlot
		} else {
			w.cause = botmetrics.CauseNewGoal
		}
	case w.status == Unreachable:
		w.cause = botmetrics.CauseRefusedAgain
	}
}

// replanFor notes that the route under way was dropped for c, unless a cause
// is pending: a new goal, or the drop before this one.
func (w *Walker) replanFor(c botmetrics.PlanCause) {
	if w.cause == botmetrics.CauseOther {
		w.cause = c
	}
}

// keepsRoute reports whether the route under way serves the walk's same
// destination for purpose too, so that a change of purpose alone plans nothing
// (#1613): a follower's whose leader stopped, or started again with a route
// already cut to the moving leader's segments. A route with longer segments is
// planned again once the leader moves (#344). A walk that arrived or ended
// unreachable has no route under way.
func (w *Walker) keepsRoute(purpose Purpose) bool {
	limit := purpose.segmentCap()
	return len(w.route) > 0 && w.purpose.follows() && purpose.follows() && (limit == 0 || w.routeCap == limit)
}

// unreachable ends the walk with reason.
func (w *Walker) unreachable(reason string) {
	w.status, w.reason, w.route = Unreachable, reason, nil
}

// failed reports the walk's reason when it ended unreachable, "" otherwise:
// the status snapshot shows it.
func (w *Walker) failed() string {
	if w.status != Unreachable {
		return ""
	}
	return "unreachable: " + w.reason
}

// GoTo is the next packet of a walk to dest: done once the bot stands within
// arrive of it (horizontally), unreachable when no route there holds. Each
// segment goes out from standstill, one position tick after the previous
// one's modeled arrival (SelfState.arrival; the walk wake runs the decision
// then, Walker.WakeAt), never during the bot's own swing or cast, and only
// after CanMove and the step-chain check pass from where the bot stands;
// or, at a checked corner, as a click-ahead before the previous one's end
// (#308, Walker.clickAhead): only when every line from the stretch the server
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
// is shut in by closed doors (walker.shutIn) the walker
// asks it at least escapeRetry apart while no recall cast runs, and at most
// escapeTries times in escapeEvery.
//
// A walk that ended unreachable stays so for walkRetry, then a goTo to the
// same place starts afresh; a new destination or purpose, or the bot's own
// teleport, starts afresh at once.
func (w *Walker) GoTo(dest botclient.Point, arrive int32, purpose Purpose, now time.Time) (botclient.Action, Status) {
	a, st := w.walkStep(dest, arrive, purpose, now)
	if st == Unreachable && w.endedAt.IsZero() {
		w.endedAt = now
	}
	return a, st
}

func (w *Walker) walkStep(dest botclient.Point, arrive int32, purpose Purpose, now time.Time) (botclient.Action, Status) {
	w.asked = true
	if w.nav == nil {
		w.status, w.reason = Unreachable, reasonNoNav
		return botclient.Action{}, Unreachable
	}
	if w.dest == (botclient.Point{}) || horizontal2(w.dest, dest) > walkSameDest*walkSameDest || w.purpose != purpose && !w.keepsRoute(purpose) ||
		w.status == Unreachable && !w.endedAt.IsZero() && now.Sub(w.endedAt) >= walkRetry ||
		// A follower's place on another floor is another place, however
		// near on the map (#1672).
		purpose.follows() && w.OtherFloor(dest, w.dest) {
		w.resetCause(dest, purpose)
		w.reset(dest, arrive, purpose)
	}
	w.purpose = purpose
	w.arrive = arrive
	if w.status == Unreachable {
		return botclient.Action{}, Unreachable
	}
	s := &w.world.Self
	if w.seg.sentAt != (time.Time{}) {
		if a, ok := w.clickAhead(now); ok {
			return a, Walking
		}
		if !w.segmentDone(now, s.Arrival()) {
			return botclient.Action{}, w.status
		}
		if w.status == Unreachable {
			return botclient.Action{}, Unreachable
		}
	}
	if w.held {
		if now.Before(w.HoldEnd()) {
			return botclient.Action{}, Walking
		}
		w.held = false
	}
	if w.escaping {
		if s.Casting(now) || now.Sub(escapeWait(w.escapeAt, s.CastEnd())) < escapeRetry {
			return botclient.Action{}, Walking
		}
		// The /unstuck was refused or its recall cut short: the bot stands
		// where it stood, and the walk plans (and asks) again.
		w.escaping = false
		w.noteRecall(w.Standing(now), w.escapeAt)
	}
	pos := w.Standing(now)
	// A follower under or over its destination has not arrived (#1672).
	if horizontal2(pos, w.dest) <= int64(arrive)*int64(arrive) && !s.Moving(now) &&
		!(w.purpose.follows() && w.OtherFloor(w.dest, pos)) {
		w.status, w.route, w.cause = Arrived, nil, botmetrics.CauseOther
		w.meterArrived(now)
		return botclient.Action{}, Arrived
	}
	w.status = Walking
	if s.Moving(now) || s.Casting(now) || s.Swinging(now) {
		return botclient.Action{}, Walking
	}
	if s.Sitting {
		return w.stand(now), Walking
	}
	w.trackWet(now)
	w.size()
	if len(w.route) == 0 {
		if a, ok := w.planWalk(pos, now); !ok {
			return a, w.status
		}
	}
	to := w.route[0]
	if !w.verified(pos) && !w.checkSegment(pos, to) {
		// The door state or the bot's position changed since the route
		// was planned: plan again from here next decision.
		w.route = nil
		w.replanFor(botmetrics.CauseWatchdog)
		if w.watchdog++; w.watchdog >= walkMaxWatchdog {
			w.unreachable(reasonWatchdog)
			return botclient.Action{}, Unreachable
		}
		return botclient.Action{}, Walking
	}
	w.next = segment{from: pos, to: to}
	a := moveAction(to, pos)
	a.SetWalk(true)
	return a, Walking
}

// HoldEnd is when the hold after a desync or door replan ends (walker.held):
// one position tick plus A past the modeled end of the last leg of the
// server's move received. The server sends each next leg of a route it
// answered with at the end of the one before (move/creature.go
// finishLocked, controller.go segmentAdvanced), and every leg received
// moves the modeled end, so the hold ends only once no leg came within
// that time.
func (w *Walker) HoldEnd() time.Time {
	s := &w.world.Self
	return s.Arrival().Add(positionTick + s.Lag())
}

// size is the walker with its checks sized for the bot as it is
// now: the longest later step is the bot's speed times Emax, and the
// collision height its own. Every check of a segment or a straight line
// goes through it. Its routes take segments up to the current walk's cap
// (Purpose.segmentCap).
func (w *Walker) size() *Walker {
	s := &w.world.Self
	w.plan.Lmax = float64(max(s.RunSpeed, s.WalkSpeed)) * navEmax.Seconds()
	w.plan.CollisionHeight = cmpOr(s.CollisionHeight, defaultCollisionHeight)
	w.breath = float64(s.SwimSpeed) * swimBreath.Seconds()
	w.plan.Swim = w.breath
	if w.purpose.follows() && w.nav != nil {
		// Never under one breath: the step checks of a swim leg need a swim
		// limit above zero, and a bot already in water must swim ashore.
		w.plan.Swim = max(w.breath, w.FollowSwim(w.clock.Now()))
	}
	w.plan.MaxSegment = w.purpose.segmentCap()
	return w
}

// Standing is where the bot stands at now, on its floor: the end of the
// last segment it arrived at when the server's position agrees, else the
// server's position snapped to the layer nearest it. It is the origin of a
// segment sent from standstill only (walkStep sends none while the bot
// moves); a click-ahead's origin is its fan (Walker.clickAhead).
func (w *Walker) Standing(now time.Time) botclient.Point {
	pos := w.world.Self.Position(now)
	if w.floor.X == pos.X && w.floor.Y == pos.Y {
		return w.floor
	}
	if w.size().nav == nil {
		return pos
	}
	if c, ok := w.plan.Locate(toLoc(pos)); ok {
		pos.Z = int32(c.Z)
	}
	return pos
}

// planCheck is what a route's plan verified: every segment of a hierarchy
// route passed CanMove over the shared engine, doors included, and the
// step-chain check (nav.Planner.pull, the checks SegmentOK makes) with the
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
// Standing re-snaps any other position), no door changed since the plan,
// and the planner checks with the step and collision height it planned
// with. A door toggled while the plan ran counts as changed. Any other
// segment is checked as before.
func (w *Walker) verified(pos botclient.Point) bool {
	c, k := &w.checked, len(w.planned)-len(w.route)
	return c.ok && k >= 1 && len(w.route) > 0 && &w.planned[k] == &w.route[0] && w.planned[k-1] == pos &&
		c.doors == w.nav.DoorChanges() && c.lmax == w.plan.Lmax && c.height == w.plan.CollisionHeight
}

// checkSegment is SegmentOK for the segment walkStep is about to send,
// counted in checks.
func (w *Walker) checkSegment(from, to botclient.Point) bool {
	w.checks++
	return w.SegmentOK(from, to)
}

// SegmentOK reports whether the segment from from to to passes CanMove on
// the shared engine, doors included, and the step-chain check: the open
// corridor test, else the exact check.
func (w *Walker) SegmentOK(from, to botclient.Point) bool {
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
func (w *Walker) segmentDone(now, end time.Time) bool {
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
		w.replanFor(botmetrics.CauseWatchdog)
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
func (w *Walker) lateAnswer(dest botclient.Point) (givenUp segment, late bool) {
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
func (w *Walker) foreignPending() bool {
	seg := &w.seg
	return !w.foreignAt.IsZero() && !seg.sentAt.IsZero() && !seg.answered &&
		!seg.sentAt.Before(w.foreignAt) && seg.sentAt.Sub(w.foreignAt) < walkForeignWait
}

// planWalk plans the route from pos, the bot standing there, to the walk's
// destination (planRoute), and records the plan's outcome and how long it
// took on the injected clock (botmetrics.Bot.NavPlan) and why it was made
// (NavPlanCause): the one place every walk plans, whatever rule asked for it
// (#497).
func (w *Walker) planWalk(pos botclient.Point, now time.Time) (botclient.Action, bool) {
	// A karma bot's walk keeps karmaClear from towns and guards (its karma
	// route, docs/pvp/karma.md); none without karma. Every walk keeps out
	// of the running battlefields it does not fight in (docs/pvp/siege.md
	// "Not taking part").
	karma, siege := w.karma(pos), w.siege(pos, now)
	// A follower's swim is budgeted on the monsters in water too.
	if w.swimMobs = 0; w.purpose.follows() {
		w.swimMobs = w.swimMonsters(now)
	}
	w.size()
	w.plan.Avoid.Area = joinAreas(karma, siege)
	start := w.clock.Now()
	a, ok := w.planRoute(pos, now)
	if !ok && siege != nil && w.status == Unreachable && (w.reason == reasonNoRoute || w.reason == reasonBlocked || w.reason == reasonBudget) {
		// No way around the battlefields: the walk crosses them as before,
		// and ruleSiegeLeave walks the bot out of one it enters.
		w.status, w.reason = Walking, ""
		w.plan.Avoid.Area = karma
		a, ok = w.planRoute(pos, now)
	}
	w.metrics.NavPlan(w.planOutcome(ok), w.clock.Now().Sub(start))
	w.metrics.NavPlanCause(w.cause)
	w.cause = botmetrics.CauseOther
	if ok && w.purpose == Place {
		// The bot can walk to a place: it is not shut in.
		w.shut.n = 0
	}
	if w.purpose.follows() {
		w.logFollowPlan(pos, ok)
		w.followWater(pos, ok, now)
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
func (w *Walker) logFollowPlan(pos botclient.Point, ok bool) {
	if !w.log.Enabled(context.Background(), slog.LevelDebug) {
		return
	}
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
	case w.status == Unreachable:
		args = append(args, "kind", "unreachable", "reason", w.reason, "swim", int(w.plan.Swim))
	default:
		args = append(args, "kind", "unstuck")
	}
	w.log.Debug("follow plan", args...)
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
func (w *Walker) planOutcome(ok bool) botmetrics.PlanOutcome {
	switch {
	case ok:
		return botmetrics.PlanOK
	case w.status != Unreachable && w.reason != reasonDoor:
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
// so does a bot shut in by closed doors (walker.shutIn, #1622), once the
// search still found no way but through one;
// one-way-out ground first drops into the nearest abstract SCC it reaches.
// It reports false with the packet to send (none, or the /unstuck) when
// there is no route to walk yet.
func (w *Walker) planRoute(pos botclient.Point, now time.Time) (botclient.Action, bool) {
	if w.pinned.walks >= walkPinnedWalks && horizontal2(pos, w.pinned.at) <= walkSlop*walkSlop {
		// Every way the planner finds from here the server ends at its
		// start: its step differs from every check the planner makes (a
		// bot held over water under a deck, acis_golang#5637).
		return w.walkEscape(pos, reasonBlocked, "walks end blocked where it stands", now)
	}
	h := w.nav.Hier
	from := toLoc(pos)
	cell, ok := w.plan.Locate(from)
	if !ok {
		w.unreachable(reasonNoNav)
		return botclient.Action{}, false
	}
	cur, err := h.Locate(cell, &w.pins)
	if err != nil {
		w.unreachable(reasonNoNav)
		return botclient.Action{}, false
	}
	w.pins.Current = cur
	w.weighed.dry, w.weighed.swim = 0, 0
	w.swimRefused = false
	// The door count is read before the search reads the door state, so a
	// door toggled while it runs leaves the route's segments to be checked.
	if w.purpose == Leave {
		return w.planLeave(from)
	}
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
			if w.nav.Water.Contains(from.X, from.Y, int(w.world.Self.Position(now).Z)) {
				if route, ok := w.swimRoute(from); ok {
					w.take(route)
					return botclient.Action{}, true
				}
				if route, ok := w.SwimOut(from, w.swimFor(), w.landsFor()); ok {
					w.take(route)
					return botclient.Action{}, true
				}
				// A landing on ground with no way is none (landsFor): a
				// way to better ground along the shores still is one.
				if route, ok := w.wayOff(from); ok {
					w.take(route)
					return botclient.Action{}, true
				}
				why = "in water, no landing in reach"
			}
		}
		// No abstract SCC is reachable from here (a closed pit, the restart
		// area of acis_golang#5412): only /unstuck leaves it.
		return w.walkEscape(pos, reasonIsolated, why, now)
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
			route, err = w.HierRoute(from, to)
			hier = true
		default:
			if route, ok = w.swimRoute(from); !ok {
				w.unreachable(reasonNoRoute)
				return botclient.Action{}, false
			}
		}
	}
	if errors.Is(err, nav.ErrWater) || errors.Is(err, nav.ErrUnreachable) || errors.Is(err, nav.ErrBudget) {
		// Only a plain follow plan from ground with ways keeps or repeats a
		// far failure: none with avoided columns or an area, which it cannot
		// hold.
		far := errors.Is(err, nav.ErrBudget) && w.purpose.follows() && cur.Kind() == nav.InSCC &&
			w.plan.Avoid.Len() == 0 && w.plan.Avoid.Area == nil
		if far && w.swimFailed(pos, doors, now) {
			// The swim search found no way a moment ago: it is not run again.
			w.swimRefused = true
		} else if r, ok := w.swimRoute(from); ok {
			route, err, hier = r, nil, false
		} else if far {
			w.keepFar(pos, from, doors, now)
		}
	}
	if hier && err == nil {
		if r, ok := w.swimAcross(from, route); ok {
			route, hier = r, false
		}
	}
	switch {
	case errors.Is(err, nav.ErrDoor):
		if w.shutIn() {
			return w.walkEscape(pos, reasonDoor, "shut in by closed doors", now)
		}
		w.unreachable(reasonDoor)
		return botclient.Action{}, false
	case errors.Is(err, nav.ErrBudget):
		w.unreachable(reasonBudget)
		return botclient.Action{}, false
	case errors.Is(err, nav.ErrUnreachable) && w.plan.Avoid.Len() > 0:
		// The refused segments' columns cut every way left.
		w.unreachable(reasonBlocked)
		return botclient.Action{}, false
	case err != nil || len(route) < 2:
		w.unreachable(reasonNoRoute)
		return botclient.Action{}, false
	}
	w.take(route)
	if hier {
		w.checked = planCheck{ok: true, doors: doors, lmax: w.plan.Lmax, height: w.plan.CollisionHeight}
	}
	return botclient.Action{}, true
}

// walkEscape asks /unstuck for the walk from pos, which no route leaves
// (why), unless the server refused it for good or the breaker is open: then
// the walk ends unreachable with reason. Between two asks the walker waits
// escapeRetry from the ask, or from the end of the recall cast when one ran
// (walkStep). Each ask logs one INFO line, so at most escapeTries in
// escapeEvery.
func (w *Walker) walkEscape(pos botclient.Point, reason, why string, now time.Time) (botclient.Action, bool) {
	if w.escapeRefused || w.escape.Open(now) || w.recallsNowhere(pos) {
		w.unreachable(reason)
		return botclient.Action{}, false
	}
	// The plan's outcome reads why the walk asked (planOutcome).
	w.reason = reason
	w.escaping = true
	w.log.Info("walk asks /unstuck", "at", logPoint(pos), "why", why, "blocked_walks", w.pinned.walks)
	a := escapeAction()
	a.SetWalk(true)
	return a, false
}

// take makes route, from the bot's standing point on, the walk's route,
// verified by no check of its plan (planRoute records a hierarchy plan's).
func (w *Walker) take(route []location.Location) {
	w.planned = w.planned[:0]
	for _, l := range route {
		w.planned = append(w.planned, fromLoc(l))
	}
	w.route = w.planned[1:]
	w.routeCap = w.plan.MaxSegment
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
func (w *Walker) swimRoute(from location.Location) ([]location.Location, bool) {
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
	w.swimSearches++
	route, err := w.plan.Route(from, to)
	if err != nil || len(route) < 2 || w.endsStranded(from, route[len(route)-1]) {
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
func (w *Walker) swimAcross(from location.Location, dry []location.Location) ([]location.Location, bool) {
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
func (w *Walker) swimFor() SwimFor {
	return SwimFor{walk: true, dest: w.dest, drops: w.purpose.drops()}
}

// landsFor is the landing a walk swimming out (Walker.SwimOut) takes: one the
// walk's next plan routes on to its destination from, in the destination's
// SCC, or reaching it one way for a walk that may take one-way drops
// (walker.target); any when the destination is in no abstract SCC (a
// follower's leader in water) with a gatekeeper in reach (hasGate). Never
// ground with no way (#1684).
func (w *Walker) landsFor() func(NavPoint) bool {
	h := w.nav.Hier
	c, ok := w.plan.Locate(toLoc(w.dest))
	if !ok {
		return w.hasGate
	}
	dest, err := h.Locate(c, nil)
	if err != nil || dest.Kind() != nav.InSCC {
		return w.hasGate
	}
	return func(land NavPoint) bool {
		return (h.SameSCC(land.M, dest) || w.purpose.drops() && h.Reachable(land.M, dest)) && w.hasWay(land)
	}
}

// target is dest on walkable ground in the bot's SCC: dest itself, or the
// walkable cell nearest it within the walk's arrive radius. A walk that may
// take one-way drops (Purpose.drops) also takes ground the bot only
// reaches one way, unless that ground is isolated; same is false for it.
func (w *Walker) target(dest botclient.Point) (to location.Location, same, ok bool) {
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
		// A one way drop never takes the bot to ground with no way
		// (#1684).
		if !same && !w.hasWay(NavPoint{At: botclient.Point{X: dest.X, Y: dest.Y, Z: int32(c.Z)}, M: m}) {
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
// with the point still in the open (Walker.Open): more than a step's climb,
// less than a storey.
const openClear = 64

// Open reports whether p, on its cell's layer, is in the open: no layer of
// the cell lies more than openClear over it, so no roof, upper floor or
// deck covers it. Every point is open without geodata.
func (w *Walker) Open(p botclient.Point) bool {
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

// OtherFloor reports whether a and b are on different floors: they are more
// than openClear apart in height and the geodata cell of one of them holds
// another layer toward the other's height, so that one's level runs under or
// over there. A slope or a hill, one layer in its cells, is one floor however
// high. Never without geodata.
func (w *Walker) OtherFloor(a, b botclient.Point) bool {
	if w.nav == nil || max(a.Z-b.Z, b.Z-a.Z) <= openClear {
		return false
	}
	return w.layerToward(a, b.Z) || w.layerToward(b, a.Z)
}

// layerToward reports whether p's cell holds toward height z a layer more than
// openClear from p's own.
func (w *Walker) layerToward(p botclient.Point, z int32) bool {
	x, y := engine.GeoX(int(p.X)), engine.GeoY(int(p.Y))
	own := int(w.nav.Engine.HeightNearest(x, y, int(p.Z)))
	other := int(w.nav.Engine.HeightNearest(x, y, int(z)))
	return max(own-other, other-own) > openClear
}

// InSCC is p moved toward at onto ground of at's SCC: the first point of the
// line from p to at, a cell apart, whose cell (on the layer nearest at's
// height) shares at's SCC; at itself when none does or at has no member, p
// as it is without geodata. A follow slot drawn behind the leader across a
// wall or down a ledge, or a flee or drift point past a wall's far side,
// becomes ground the walker plans to.
func (w *Walker) InSCC(at, p botclient.Point) botclient.Point {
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
		q := botclient.Point{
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
func (w *Walker) drop(from location.Location, cur nav.Member) ([]location.Location, error) {
	h := w.nav.Hier
	cx, cy := engine.GeoX(from.X), engine.GeoY(from.Y)
	lands := func(c nav.Cell) bool {
		m, err := h.Locate(c, nil)
		// Never onto ground with no way: the strip over the basin west
		// of 22_13_water2 drops into nothing else (#1684).
		return err == nil && m.Kind() == nav.InSCC && h.Reachable(cur, m) && w.hasWay(NavPoint{At: fromLoc(c.World()), M: m})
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
func (w *Walker) dropInBox(from location.Location, lands func(nav.Cell) bool) bool {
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
func (w *Walker) sent(a botclient.Action, now time.Time) {
	if a.Kind() != botclient.ActTalk {
		w.talkAt = time.Time{}
	}
	switch {
	case a.Kind() == botclient.ActMove && a.Walk():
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
	case a.Kind() == botclient.ActMove, a.Kind() == botclient.ActAttack, a.Kind() == botclient.ActTalk:
		// Another rule moved the bot (or clicked, which may walk it): the
		// route no longer starts where the bot stands. The server answers
		// the click ahead of the next segment's, and past the given-up
		// segments' (walker.foreignPending, walker.stale).
		if len(w.route) > 0 {
			w.replanFor(botmetrics.CauseAfterClick)
		}
		w.seg, w.route = segment{}, nil
		w.meter = walkMeter{}
		w.stale = segment{}
		w.foreignAt, w.foreignMove = now, a.Kind() == botclient.ActMove
	case a.Kind() == botclient.ActUserCommand && a.Walk():
		w.escapeAt = now
	case a.Kind() == botclient.ActUseItem && a.Walk():
		w.scrollAt = now
	}
}

// Observe reads the server's answers to the walker's own segments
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
// rule's (Walker.earlierStop), and a move toward elsewhere after a click of
// another rule sent before the segment is a leg of that click's route
// (#1309): neither is the segment's answer.
//
// While a click-ahead is unanswered, a blocked correction or StopMove is the
// previous segment's (Walker.staleStop), and the click's answer is checked
// against its fan (Walker.aheadAnswered). A blocked correction at the end of
// an answered segment is its arrival: after a catch-up into a closed line
// the server's block stays set through the retarget and ends the walk as
// blocked where it arrives (creature.go moveToLocationLocked,
// arrivalHookLocked).
func (w *Walker) Observe(ev botclient.Event, now time.Time) {
	s := &w.world.Self
	if !w.talkAt.IsZero() && now.Sub(w.talkAt) > talkWait {
		w.talkAt = time.Time{}
	}
	w.seeRecall(ev, now)
	switch e := ev.(type) {
	case botclient.MoveToLocation:
		if e.ObjectID != s.ObjectID {
			return
		}
		still := e.Origin.X == e.Dest.X && e.Origin.Y == e.Dest.Y
		seg := &w.seg
		if !still {
			if givenUp, late := w.lateAnswer(e.Dest); late {
				// Apply moves the bot as the server does; the segment in
				// flight waits for its own answer.
				w.log.Info("nav late answer", "to", logPoint(seg.to), "given_up", logPoint(givenUp.to),
					"server_origin", logPoint(e.Origin), "server_dest", logPoint(e.Dest))
				return
			}
			if w.foreignPending() && horizontal2(e.Dest, seg.to) > walkSlop*walkSlop {
				// A leg of the route of a click of another rule, sent before
				// the segment in flight: no answer to it, no desync (#1309).
				// The server sends every leg of a routed walk as a move, an
				// attack or talk approach's too.
				w.log.Info("nav foreign answer", "to", logPoint(seg.to), "move_click", w.foreignMove,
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
		} else if w.earlierStop(e.Dest) {
			return
		}
		if !seg.answered && !(seg.ahead && still) {
			// The server is past the clicks sent before the segment in
			// flight: its own answer, or no segment's.
			w.stale, w.foreignAt = segment{}, time.Time{}
		}
		switch {
		case seg.ahead && !seg.answered && still:
			w.staleStop(e.Dest)
		case !seg.sentAt.IsZero() && !seg.answered:
			seg.answered = true
			seg.origin = e.Origin
			w.prev = segment{}
			w.answered(now.Sub(seg.sentAt), s)
			switch {
			case still:
				w.walkBlocked(e.Dest)
			case horizontal2(e.Dest, seg.to) > walkSlop*walkSlop:
				w.walkDesync(e)
			default:
				if seg.ahead {
					w.aheadAnswered(e.Origin)
				}
				w.pinned.walks = 0
				// The arrival model Apply builds from this answer next.
				end := s.Moved(now, e.Origin, e.Dest).End()
				seg.deadline = end.Add(end.Sub(now)/2 + walkSlack)
			}
		case !seg.sentAt.IsZero() && still:
			if horizontal2(e.Dest, seg.to) > walkSlop*walkSlop {
				w.walkBlocked(e.Dest)
				return
			}
			// Stopped on the segment's end: it arrived (Apply stands the
			// bot there at now).
			seg.deadline = now.Add(walkSlack)
		case still && !w.talkAt.IsZero():
			if horizontal2(e.Dest, w.talkTo) > visitTalkRange*visitTalkRange {
				w.talkBlocked()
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
	case botclient.StopMove:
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
	case botclient.NpcHtmlMessage:
		w.talkAt = time.Time{}
	case botclient.TeleportToLocation:
		if e.ObjectID == s.ObjectID {
			// A recall the walker asked landed: if the landing is isolated
			// ground too (the restart area of acis_golang#5412), asking again
			// only repeats the five-minute cast, so the breaker opens for
			// escapeEvery from the landing.
			if w.escaping {
				w.escape.Landed(now)
			}
			w.seg, w.route, w.escaping, w.held = segment{}, nil, false, false
			w.late, w.stale, w.foreignAt = nil, segment{}, time.Time{}
			w.escapeRefused, w.scrollAt, w.pinned.walks = false, time.Time{}, 0
			w.shut.n = 0
			w.recalled, w.leaving = recalls{}, leaving{}
			w.dest = botclient.Point{}
		}
	case botclient.SystemMessage:
		// The server refuses /unstuck in the olympiad, observer mode, the
		// festival, jail and boss zones (network/usercommand.go
		// userCommandEscape): the walker stops asking until a teleport. A
		// refusal of rule "leader"'s ask is that rule's own (#335).
		if e.ID == msgNoUnstuckPetition && w.escape.ByWalker() && !w.escapeRefused {
			w.escaping, w.escapeRefused = false, true
			w.log.Warn("unstuck refused: the walker asks no more until a teleport")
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
func (w *Walker) earlierStop(stop botclient.Point) bool {
	seg := &w.seg
	if seg.sentAt.IsZero() || seg.answered || seg.ahead || horizontal2(stop, seg.from) <= walkSlop*walkSlop {
		return false
	}
	switch {
	case !w.stale.sentAt.IsZero():
		stale := w.stale
		w.stale = segment{}
		w.chargeStale(stale, stop)
		w.log.Info("nav given-up segment's blocked correction", "to", logPoint(seg.to),
			"given_up", logPoint(stale.to), "server_stop", logPoint(stop))
	case w.foreignPending():
		w.foreignAt = time.Time{}
		w.log.Info("nav foreign blocked correction", "to", logPoint(seg.to), "server_stop", logPoint(stop))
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
func (w *Walker) walkBlocked(stop botclient.Point) {
	w.chargeBlocked(w.seg, stop)
	w.seg = segment{}
}

// chargeBlocked takes a blocked stop at stop of seg (walkBlocked): it counts
// it, avoids the refused part of seg and drops the route. The walk's
// walkMaxBlocked-th ends it unreachable, unless it is the walkPinnedWalks-th
// walk in a row to end so where the server holds the bot (walker.pinned):
// that one plans again, into /unstuck (planRoute, #972).
func (w *Walker) chargeBlocked(seg segment, stop botclient.Point) {
	w.metrics.NavBlocked()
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
func (w *Walker) walkDesync(answer botclient.MoveToLocation) {
	seg := w.seg
	w.seg, w.route, w.held = segment{}, nil, true
	if seg.door {
		w.metrics.NavDoorReplan()
		if w.doors++; w.doors >= walkMaxDoor {
			w.unreachable(reasonDoor)
		}
		return
	}
	w.metrics.NavDesync()
	w.log.Warn("nav desync", "from", logPoint(seg.from), "to", logPoint(seg.to),
		"server_origin", logPoint(answer.Origin), "server_dest", logPoint(answer.Dest))
	if w.desync++; w.desync >= walkMaxDesync {
		w.unreachable(reasonDesync)
	}
}

// answered records lag, the answer latency of the segment in flight, and
// gives the bot's own move A, the maximum over the recent segments.
func (w *Walker) answered(lag time.Duration, s *botclient.SelfState) {
	w.lags[w.lagAt] = lag
	w.lagAt = (w.lagAt + 1) % walkLags
	s.SetAnswerLag(slices.Max(w.lags[:]))
}

// logPoint is p as a log value: x,y,z.
func logPoint(p botclient.Point) string { return fmt.Sprintf("%d,%d,%d", p.X, p.Y, p.Z) }

// Talking records the talk click about to go out on an NPC standing at
// npc at now.
func (w *Walker) Talking(npc botclient.Point, now time.Time) { w.talkTo, w.talkAt = npc, now }

// talkBlocked takes the blocked correction that ends a click on an NPC whose
// straight approach stopped short of talking range (targeting.go
// onPlayerArrivedBlocked): a blocked stop of the talk approach.
func (w *Walker) talkBlocked() {
	w.metrics.NavBlocked()
	w.talkFailed = true
	if w.blocked++; w.blocked >= walkMaxBlocked {
		w.unreachable(reasonBlocked)
	}
}

// LineOpen reports whether the straight line from the bot at from to a
// target at to holds for the server's straight, un-routed walks (a click on
// a creature or NPC, MoveToPawn): CanMove and the step-chain check, and the
// line keeps out of water (wetLine). Without geodata there is nothing to
// check against: the bot acts as it would.
func (w *Walker) LineOpen(from, to botclient.Point) bool {
	if w.nav == nil {
		return true
	}
	a, b := w.onFloor(from), w.onFloor(to)
	return !w.wetLine(a, b, to) && w.SegmentOK(fromLoc(a), fromLoc(b))
}

// onFloor is p on the floor the plan locates under it, p as is where none.
func (w *Walker) onFloor(p botclient.Point) location.Location {
	l := toLoc(p)
	if c, ok := w.plan.Locate(l); ok {
		l.Z = int(c.Z)
	}
	return l
}

// ChaseWet reports whether the server's follow of an attacked target, from
// the bot at from to the target now at to, walks into water as wetLine
// tells (#884): the target stepped in after the attack went out, and the
// server's MoveToPawn chase has no breath limit. Without geodata it is false.
func (w *Walker) ChaseWet(from, to botclient.Point) bool {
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
func (w *Walker) wetLine(a, b location.Location, raw botclient.Point) bool {
	water := w.plan.Water
	if water == nil {
		return false
	}
	if water.Contains(b.X, b.Y, b.Z) || water.Contains(int(raw.X), int(raw.Y), int(raw.Z)) {
		return true
	}
	return w.plan.LongestSwim([]location.Location{a, b}) > w.breath
}

// SightOpen reports whether the bot at from sees a target of collision
// height height at to (CanSeeActor with both heights): a bow shot or a
// cast in range needs no walk then. Without geodata it is true.
func (w *Walker) SightOpen(from, to botclient.Point, height float64) bool {
	if w.nav == nil {
		return true
	}
	return w.nav.Engine.CanSeeActor(int(from.X), int(from.Y), int(from.Z), w.plan.CollisionHeight,
		int(to.X), int(to.Y), int(to.Z), height)
}

// PickUpOpen reports whether a pick-up of the item at item may go out from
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
func (w *Walker) PickUpOpen(from, item botclient.Point) bool {
	if w.size().nav == nil {
		return true
	}
	a := toLoc(from)
	fc, located := w.plan.Locate(a)
	if located {
		a.Z = int(fc.Z)
	}
	if !w.SegmentOK(fromLoc(a), item) {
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

// StandPoint is a point within rng of target at offering mode toward it,
// the nearest to the bot at from, in the bot's SCC.
func (w *Walker) StandPoint(from, at botclient.Point, rng float64, mode nav.StandMode, height float64) (botclient.Point, bool) {
	return w.StandPointWhere(from, at, rng, mode, height, nil)
}

// StandPointWhere is standPoint skipping, like a blocked one, every point
// accept (when set) rejects.
func (w *Walker) StandPointWhere(from, at botclient.Point, rng float64, mode nav.StandMode, height float64, accept func(botclient.Point) bool) (botclient.Point, bool) {
	if w.size().nav == nil {
		return botclient.Point{}, false
	}
	t := nav.Target{At: toLoc(at), Range: rng, Mode: mode, CollisionHeight: height}
	if accept != nil {
		t.Accept = func(l location.Location) bool { return accept(fromLoc(l)) }
	}
	l, ok := w.plan.StandPoint(toLoc(from), t)
	if !ok {
		return botclient.Point{}, false
	}
	c, ok := w.plan.Locate(l)
	if !ok {
		return botclient.Point{}, false
	}
	m, err := w.nav.Hier.Locate(c, &w.pins)
	if err != nil {
		return botclient.Point{}, false
	}
	// StandPoint is not restricted to the bot's SCC: refuse a point not
	// reachable from where the bot stands.
	fc, ok := w.plan.Locate(toLoc(from))
	if !ok {
		return botclient.Point{}, false
	}
	cur, err := w.nav.Hier.Locate(fc, &w.pins)
	if err != nil {
		return botclient.Point{}, false
	}
	w.pins.Current = cur
	if cur.Kind() == nav.InSCC && !w.nav.Hier.SameSCC(cur, m) {
		return botclient.Point{}, false
	}
	return fromLoc(l), true
}

// TalkPoint is where the bot at from clicks an NPC at at when no stand
// point offers an open straight line to it (an NPC behind its counter or in
// its stall): the click's straight approach ends blocked, and a blocked stop
// within the server's interaction distance still talks (targeting.go
// onPlayerArrivedBlocked). It is from itself when that lies within rng of
// the NPC (in 3D, on its floor), else groundNear.
func (w *Walker) TalkPoint(from, at botclient.Point, rng float64) (botclient.Point, bool) {
	if w.nav == nil {
		return botclient.Point{}, false
	}
	fl := toLoc(from)
	if c, ok := w.plan.Locate(fl); ok {
		if fl.Z = int(c.Z); within3(fromLoc(fl), at, rng) {
			return fromLoc(fl), true
		}
	}
	return w.GroundNear(from, at, rng)
}

// GroundNear is the walkable cell of the bot's SCC nearest at within rng
// (in 3D, on its floor), the bot standing at from: at's own cell when at
// lies on that ground.
func (w *Walker) GroundNear(from, at botclient.Point, rng float64) (botclient.Point, bool) {
	if w.nav == nil {
		return botclient.Point{}, false
	}
	fc, ok := w.plan.Locate(toLoc(from))
	if !ok {
		return botclient.Point{}, false
	}
	h := w.nav.Hier
	cur, err := h.Locate(fc, &w.pins)
	if err != nil {
		return botclient.Point{}, false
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
		return botclient.Point{}, false
	}
	return fromLoc(c.World()), true
}

// within3 reports whether p lies within rng of at in 3D.
func within3(p, at botclient.Point, rng float64) bool {
	return math.Hypot(math.Sqrt(float64(horizontal2(p, at))), float64(p.Z-at.Z)) <= rng
}

func toLoc(p botclient.Point) location.Location {
	return location.Location{X: int(p.X), Y: int(p.Y), Z: int(p.Z)}
}

func fromLoc(l location.Location) botclient.Point {
	return botclient.Point{X: int32(l.X), Y: int32(l.Y), Z: int32(l.Z)}
}

// horizontal2 is the squared horizontal distance between a and b.
func horizontal2(a, b botclient.Point) int64 {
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
