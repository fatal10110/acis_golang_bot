package trip

import (
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// Point, Action and Destination are botclient's, named here for the
// signatures.
type (
	Point       = botclient.Point
	Action      = botclient.Action
	Destination = botclient.Destination
)

const (
	// DepartTimeout is how long the teleport link waits for the bot's own
	// TeleportToLocation. The server refuses a trip in silence but for a system
	// message (adena short, a besieged castle).
	DepartTimeout = 10 * time.Second

	// noLinkShunFor is how long a gatekeeper whose page has neither the teleport
	// list link nor the destination's link is left alone. Its page does not
	// change while the bot plays on: the scripted gatekeepers 31376 Kurfa and
	// 31383 Teranu answer a bot outside the Ketra or Varka alliance with their
	// "-no" page (server script ketraorcsupport.go and varkasilenossupport.go
	// onFirstTalk), so a short shun would walk the bot back to them over and
	// over.
	noLinkShunFor = 24 * time.Hour

	// ShunFor is how long an NPC that did not answer, or no route reached, is
	// left alone (botclient's visitShunFor).
	ShunFor = 10 * time.Minute
)

// step is where a trip stands once the gatekeeper's page is open.
type step uint8

const (
	// stepTalk walks to the gatekeeper and talks to it until a page opens.
	stepTalk step = iota
	// stepList sends the page's teleport list link.
	stepList
	// stepGo sends the destination's link of the list.
	stepGo
	// stepGone waits for the teleport the destination's link asked.
	stepGone
)

// Hooks are what the trip reads of the features above it (docs/new-brain.md
// section 5, the upward pairs of trip). Each is a fact, an event or a D71
// interface of the feature that owns it, set by the kernel when that feature is
// on and read when it is called, not when the trip is wired: a feature above
// the trip is wired after it. A nil one is the feature off, and its comment
// gives the answer then.
type Hooks struct {
	// Regrouping reports whether the leader, landed from a trip with bot
	// members, holds at the landing for them before it hunts (party's
	// regrouping, a fact; it reads RegroupUntil and ends it with EndRegroup):
	// false.
	Regrouping func(now time.Time) bool
	// GatherHold reports whether a leader holds the destination's link for a bot
	// member behind (party's gatherHold, a fact): since is when the hold began,
	// zero while none is, and the hold writes it. False.
	GatherHold func(since *time.Time, now time.Time) bool
	// FareHold reports whether the leader, its trip planned, holds it for the
	// fares of its carried members (party's fareHold, D71 row 29; the call's
	// record is Fare, and a call that failed ends the trip with End): false.
	FareHold func(now time.Time) bool
	// CannotFollow answers a member that cannot take its leader's trip (party's
	// cannotFollowTrip, an event): nothing.
	CannotFollow func(why string, fee int32)
	// LeaderTeleported reports whether the bot's leader was seen teleporting
	// (the leader watch's teleported, death's and party's fact): false.
	LeaderTeleported func() bool
	// PlanHop plans a town hop when one is due (townhops' planHop, a fact the
	// rule reads; it starts the trip with Begin) and reports whether it did:
	// false.
	PlanHop func(now time.Time) bool
	// SignsEnters reports whether the bot asks the dungeon gatekeeper of seal in
	// at now (sevensigns' signsEnters, a fact), and SignsRefused notes that the
	// gatekeeper of seal turned the bot away (signsRefused, an event): false,
	// and nothing.
	SignsEnters  func(seal botclient.Seal, now time.Time) bool
	SignsRefused func(seal botclient.Seal, now time.Time)

	// The supply trip's goal town (escape.go): its cause, whether it walks, and
	// the goal and the walk it writes are the supply trip's, the three towns
	// are the gear goal's, the sale's (project's saleTown, D71 row 30) and the
	// market's (buyTown).

	// SupplyCause is what the supply trip's goal town is planned for
	// (supplyTrip.cause, a fact): CauseNone.
	SupplyCause func() Cause
	// SupplyWalk reports whether the supply trip walks to the town instead of
	// reading a Scroll of Escape (supplyTrip.walk, a fact): false.
	SupplyWalk func() bool
	// SetGoal sets the supply trip's goal town and SetWalk turns the trip into
	// a walk (supplyTrip.goal and .walk, events): nothing.
	SetGoal func(town Point)
	SetWalk func()
	// GearTown, SaleTown and BuyTown are the goal towns of the three causes
	// (gear's gearTown, saleTown, market's buyTown): the zero point. The market sets SaleTown for
	// the customer sale's items, and the project's, above it, for the scrolls too (Market.SaleTownWith).
	GearTown func() Point
	SaleTown func(now time.Time) Point
	BuyTown  func(now time.Time) Point
}

// Cause is what the supply trip's goal town is planned for: the three causes
// that have one. The other causes end the trip in the town it starts from.
type Cause uint8

const (
	// CauseNone is a cause with no goal town.
	CauseNone Cause = iota
	// CauseGear is the gear goal's town (Hooks.GearTown).
	CauseGear
	// CauseSale is the town the run-out, potions, load, stash and sale causes
	// sell in (Hooks.SaleTown).
	CauseSale
	// CauseBuy is the market's buy town (Hooks.BuyTown).
	CauseBuy
)

// Fare is the record of the leader's call for its carried members' fares
// (party's fareHold): when the call was made, when a giver last held a debt
// or paid one, how many debts it called and how many it saw paid. It is the
// trip's, so that it ends with it.
type Fare struct {
	At, Idle    time.Time
	Calls, Paid int
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg holds the travel map (Cfg.Travel), the spot registry and the party
	// slot's link. A brain with no travel map plans no trip.
	Cfg *botclient.BrainConfig
	// Walker is the brain's walker, which places a point on the navigation;
	// without one no trip is planned.
	Walker *walk.Walker
	// Spots and Status are the packages below: the spots' fit and walk helpers
	// and the town nearest a point. Either may be nil (a feature that is off);
	// without Spots no trip is planned.
	Spots  *spots.Spots
	Status *status.Status
	// Visitor takes the visit to the gatekeeper on to its page and Recorder
	// records a give-up (errand's).
	Visitor  *errand.Visitor
	Recorder *errand.Recorder
	Log      *slog.Logger
}

// Trip is the bot's trip by gatekeeper. It is owned by the brain's goroutine.
type Trip struct {
	d     Deps
	hooks Hooks

	v    errand.Visit
	step step
	// gk is the gatekeeper's index in the travel map and dest the destination
	// the trip heads for.
	gk   int
	dest Destination
	// link is the dungeon gatekeeper's link read from its page
	// (Destination.Cmd), empty for a standard gatekeeper's trip.
	link string
	// endedAt is when the last trip ended, zero before one.
	endedAt time.Time
	// onward is how many teleports the planned path takes after this trip's: on
	// landing the next plan, which may take at most that many, is due at once
	// rather than after TravelPolicy.Gap (PlanTrip).
	onward int
	// shunned are the gatekeepers that took the bot nowhere, by index in the
	// travel map, until a time.
	shunned kit.Holds[int]
	// follow marks a member's trip on its leader's gatekeeper teleport, or on a
	// player leader to its town: refused, it cannot follow (CannotFollow).
	follow bool
	// gatherSince is when the leader, its destination's link ready, began to
	// hold it for a bot member behind (the gather gate), zero while none is;
	// regroupUntil is when its hold at the landing for its bot members ends,
	// zero for none.
	gatherSince, regroupUntil time.Time
	// price is the planned path's fees, all its teleports', 0 for a trip
	// planned otherwise, and goal where the path ends: the spot it heads for, or
	// the town. fare is the leader's call for its carried members' fares;
	// unpaidUntil is when a leader whose fare call failed may plan a trip again.
	price       int64
	goal        Point
	fare        Fare
	unpaidUntil time.Time

	strand strandCache
	fares  fareTable
}

// New is the trip of the bot d describes.
func New(d Deps) *Trip {
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	return &Trip{d: d, shunned: make(kit.Holds[int])}
}

// Hooks are the hooks the features above set: nil on a nil Trip, whose callers
// check.
func (t *Trip) Hooks() *Hooks {
	if t == nil {
		return nil
	}
	return &t.hooks
}

// on reports whether the trip can plan or run: it needs the bot, the travel
// map and the spots below it.
func (t *Trip) on() bool {
	return t != nil && t.d.World != nil && t.d.Persona != nil && t.d.Cfg != nil
}

// Active reports whether a trip is under way: its gatekeeper is chosen and not
// yet left behind.
func (t *Trip) Active() bool { return t != nil && t.v.Active() }

// Gone reports whether the trip's destination link went out and the teleport
// it asked is awaited: the gatekeeper flag the supply trip, the arena and the
// trainer's hop read of the bot's own teleport.
func (t *Trip) Gone() bool { return t.Active() && t.step == stepGone }

// Follow reports whether the trip is a member's on its leader's teleport, or
// on a player leader to its town.
func (t *Trip) Follow() bool { return t != nil && t.follow }

// Gatekeeper is the index in the travel map of the trip's gatekeeper, Dest the
// destination it heads for, Price the planned path's fees (0 for a trip
// planned otherwise) and Goal where the path ends: the spot or the town.
func (t *Trip) Gatekeeper() int {
	if t == nil {
		return 0
	}
	return t.gk
}

// Dest is the destination the trip heads for.
func (t *Trip) Dest() Destination {
	if t == nil {
		return Destination{}
	}
	return t.dest
}

// Price is the planned path's fees, all its teleports'.
func (t *Trip) Price() int64 {
	if t == nil {
		return 0
	}
	return t.price
}

// Goal is where the planned path ends.
func (t *Trip) Goal() Point {
	if t == nil {
		return Point{}
	}
	return t.goal
}

// EndedAt is when the last trip ended, the zero time before one.
func (t *Trip) EndedAt() time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.endedAt
}

// Onward is how many teleports the planned path takes after this trip's, and
// SetOnward restores a count a failed plan took (the planners set it to 0 and
// give it back when they plan nothing). EndOnward is the derived event of a
// spot claimed after a landing: the path the trip was on ends.
func (t *Trip) Onward() int {
	if t == nil {
		return 0
	}
	return t.onward
}

// SetOnward sets the onward count.
func (t *Trip) SetOnward(n int) {
	if t != nil {
		t.onward = n
	}
}

// EndOnward ends the path the trip was on.
func (t *Trip) EndOnward() {
	if t != nil {
		t.onward = 0
	}
}

// UnpaidUntil is when a leader whose fare call failed may plan a trip again,
// the zero time before one; Unpaid sets it.
func (t *Trip) UnpaidUntil() time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.unpaidUntil
}

// Unpaid sets when the leader may plan a trip again after a fare call that
// failed.
func (t *Trip) Unpaid(until time.Time) {
	if t != nil {
		t.unpaidUntil = until
	}
}

// Fare is the record of the leader's call for its carried members' fares. The
// zero Fare is no call; it is reset when the trip ends. Nil on a nil Trip.
func (t *Trip) Fare() *Fare {
	if t == nil {
		return nil
	}
	return &t.fare
}

// RegroupUntil is when the leader's hold at the landing for its bot members
// ends, zero for none; EndRegroup ends it.
func (t *Trip) RegroupUntil() time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.regroupUntil
}

// EndRegroup ends the leader's hold at the landing.
func (t *Trip) EndRegroup() {
	if t != nil {
		t.regroupUntil = time.Time{}
	}
}

// Shunned reports whether gatekeeper gi is left alone at now, and Shun leaves
// it alone until a time.
func (t *Trip) Shunned(gi int, now time.Time) bool { return t != nil && t.shunned.Held(gi, now) }

// Shun leaves gatekeeper gi alone until until.
func (t *Trip) Shun(gi int, until time.Time) {
	if t != nil {
		t.shunned.Set(gi, until)
	}
}

// Begin starts a trip to destination d of gatekeeper gi of the travel map: the
// walk to it, the talk, the two links. The planners above this package start
// one (the town hop); the paths PlanPath finds start theirs. Nothing on a nil
// Trip or an index the map lacks.
func (t *Trip) Begin(gi int, d Destination) {
	if !t.on() || t.d.Cfg.Travel == nil || gi < 0 || gi >= t.d.Cfg.Travel.Gates() {
		return
	}
	g := t.d.Cfg.Travel.Gate(gi)
	t.v = errand.NewVisit(g.NPCID(), g.At())
	t.step, t.gk, t.dest = stepTalk, gi, d
}

// BeginFollow starts a member's trip on its leader's teleport, or a player
// leader's, to destination d of gatekeeper gi: Begin, the onward count none and
// the trip a follower's.
func (t *Trip) BeginFollow(gi int, d Destination) {
	if !t.Valid(gi) {
		return
	}
	t.Begin(gi, d)
	t.onward, t.follow = 0, true
}

// FollowTrip marks the trip under way as a member's, as its leader's trip: the trip
// PlanPath planned to the town a player's party leader stands in (the party's
// tripToLeaderTown), which rules "leader" and "follow" leave to rule "travel".
// Nothing on a nil Trip or with none under way.
func (t *Trip) FollowTrip() {
	if t.Active() {
		t.follow = true
	}
}

// Valid reports whether gi is a gatekeeper of the travel map.
func (t *Trip) Valid(gi int) bool {
	return t.on() && t.d.Cfg.Travel != nil && gi >= 0 && gi < t.d.Cfg.Travel.Gates()
}

// End ends the trip at now; a positive shunFor leaves its gatekeeper alone for
// that long.
func (t *Trip) End(now time.Time, shunFor time.Duration) {
	if t == nil {
		return
	}
	if shunFor > 0 {
		t.shunned.Set(t.gk, now.Add(shunFor))
	}
	t.v, t.step, t.dest, t.link, t.endedAt, t.onward = errand.Visit{}, stepTalk, Destination{}, "", now, 0
	t.follow, t.gatherSince, t.price, t.goal = false, time.Time{}, 0, Point{}
	t.fare = Fare{}
}

// Unplan drops a trip just planned and never walked: End with no record of a
// trip, so no Travel.Gap follows it and the last trip's end stands.
func (t *Trip) Unplan() {
	if t == nil {
		return
	}
	t.v, t.step, t.dest, t.link, t.onward = errand.Visit{}, stepTalk, Destination{}, "", 0
	t.follow, t.gatherSince, t.price, t.goal = false, time.Time{}, 0, Point{}
	t.fare = Fare{}
}

// Sent records a packet of the trip that went out at now (the sent hook
// tripSent): the click or bypass acting on the gatekeeper moves its visit's
// wait on, and the destination's link starts the wait for the teleport.
func (t *Trip) Sent(a Action, now time.Time) {
	if !t.Active() {
		return
	}
	t.v.Sent(a, now)
	if a.Kind() == botclient.ActBypass && a.Object() == t.v.Obj() && t.step == stepGo {
		t.step = stepGone
		t.v.Await(now.Add(DepartTimeout))
	}
}

// Warped ends the trip on the bot's own loading-screen teleport (the handler
// tripWarp of the derived event OwnWarp): its arrival, or a teleport of another
// cause that left the gatekeeper behind. The spot rule picks again at once, and
// plans the path's next teleport, if any, without waiting out the gap. A
// leader of bot members holds at the landing for them.
func (t *Trip) Warped(now time.Time) {
	if !t.Active() {
		return
	}
	onward := t.onward
	t.End(now, 0)
	t.onward = onward
	t.d.Spots.RetryAt(time.Time{})
	if view.LeadsBotMembers(t.d.World, view.Slot(t.d.Cfg)) {
		t.regroupUntil = now.Add(t.d.Persona.Lead.WithDefaults().GatherWait)
	}
}

// Page moves the trip on with the gatekeeper's page (the handler tripPage): its
// destination's link, else its list link; a page with neither ends the trip and
// shuns the gatekeeper for noLinkShunFor.
func (t *Trip) Page(ev botclient.NpcHtmlMessage, now time.Time) {
	if !t.Active() || t.step == stepGone || !t.v.Page(ev) {
		return
	}
	w := t.d.World
	obj := t.v.Obj()
	switch {
	case t.dest.Cmd() != "":
		// A dungeon gatekeeper: its first page links the teleport itself.
		prefix := errand.NPCBypass(obj, t.dest.Cmd())
		i := slices.IndexFunc(w.Dialog.Links, func(l string) bool { return strings.HasPrefix(l, prefix) })
		if i < 0 {
			t.giveUp(errand.StepPage, errand.ReasonNoLink)
			t.End(now, noLinkShunFor)
			return
		}
		t.link, t.step = w.Dialog.Links[i], stepGo
	case w.Dialog.Has(teleportBypass(obj, t.dest.Index())):
		t.step = stepGo
	case w.Dialog.Has(teleportListBypass(obj)):
		t.step = stepList
	default:
		t.giveUp(errand.StepPage, errand.ReasonNoLink)
		t.End(now, noLinkShunFor)
	}
}

// teleportListBypass is the gatekeeper page's link to its teleport list
// (folk_bypass.go BypassTeleportList).
func teleportListBypass(obj int32) string {
	return errand.NPCBypass(obj, "teleport_request")
}

// teleportBypass is the list page's link to destination index
// (gatekeeper.Window: npc_<object id>_teleport <index>).
func teleportBypass(obj int32, index int) string {
	return errand.NPCBypass(obj, "teleport "+strconv.Itoa(index))
}

// giveUp records that the trip stopped at s, and why.
func (t *Trip) giveUp(s errand.Step, why errand.Reason) {
	t.d.Recorder.GiveUp(errand.Trip, s, why)
}

// Rule is rule "travel", an errand ahead of the spot rule: on a trip another
// feature planned, or a town hop townhops plans when one is due, the bot walks
// to the gatekeeper, talks to it, opens its teleport list and sends the
// destination's link; its own teleport ends the trip and the spot rule picks
// again where it lands. A gatekeeper that takes it nowhere is shunned, and so
// is one no route reaches. A leader with bot members holds the destination's
// link for them (GatherHold) and, landed, holds for them there before it hunts
// (Regrouping); a member on its leader's trip the server refuses leaves the
// party (CannotFollow). Bypasses pass the bypass gate; legs and clicks the
// frame pacer, a trip spending at most the visit's clicks.
func (t *Trip) Rule(now time.Time) (Action, bool) {
	if !t.on() || t.d.Visitor == nil {
		return Action{}, false
	}
	w, v := t.d.World, &t.v
	if w.Self.InCombat {
		return Action{}, false
	}
	if !v.Active() {
		// Regrouping, the leader plans no hop and the spot rule no trip; a trip
		// another rule planned (supply, arena) goes on.
		if t.regrouping(now) {
			return Action{}, true
		}
		if t.hooks.PlanHop == nil || !t.hooks.PlanHop(now) {
			return Action{}, false
		}
	}
	if t.step == stepGone {
		if v.Waiting(now) {
			return Action{}, true
		}
		// No teleport: the server refused the trip (adena short, a besieged
		// castle, a dungeon gatekeeper's verdict).
		if g := t.d.Cfg.Travel.Gate(t.gk); g.Seal() != 0 && t.hooks.SignsRefused != nil {
			t.hooks.SignsRefused(g.Seal(), now)
		}
		follow, fee := t.follow, t.dest.Price()
		t.giveUp(errand.StepRequest, errand.ReasonUnanswered)
		t.End(now, ShunFor)
		// A trip to a player leader's town followed no teleport of the
		// leader's: refused, it is only shunned.
		if follow && t.hooks.CannotFollow != nil && (view.InBotParty(w, view.Slot(t.d.Cfg)) || t.leaderTeleported()) {
			t.hooks.CannotFollow("its leader's gatekeeper trip refused", fee)
		}
		return Action{}, false
	}
	if t.step != stepTalk {
		if v.Waiting(now) {
			return Action{}, true
		}
		cmd := teleportListBypass(v.Obj())
		switch {
		case t.step == stepGo && t.dest.Cmd() != "":
			cmd = t.link
		case t.step == stepGo:
			cmd = teleportBypass(v.Obj(), t.dest.Index())
		}
		if !v.Awaiting() && w.Dialog.Has(cmd) {
			if t.step == stepGo && t.gatherHeld(now) {
				return Action{}, true
			}
			return errand.BypassTo(v.Obj(), cmd), true
		}
		// Unanswered, or another page replaced the gatekeeper's: the server
		// would refuse the link, so talk again.
		t.step = stepTalk
		v.Await(time.Time{})
	}
	// A leader carrying a stranded member waits for its fare before it walks to
	// the gatekeeper (#970); a call that failed ended the trip.
	if t.hooks.FareHold != nil && t.hooks.FareHold(now) {
		return Action{}, true
	}
	if !v.Active() {
		return Action{}, false
	}
	a, ok := t.d.Visitor.Approach(v, now)
	if !ok {
		t.giveUp(errand.StepTalk, v.Why())
		t.End(now, ShunFor)
		return Action{}, false
	}
	return a, true
}

// regrouping is Hooks.Regrouping, false when off.
func (t *Trip) regrouping(now time.Time) bool {
	return t.hooks.Regrouping != nil && t.hooks.Regrouping(now)
}

// gatherHeld reports whether a leader of bot members holds the destination's
// link for a member behind.
func (t *Trip) gatherHeld(now time.Time) bool {
	return t.hooks.GatherHold != nil && view.LeadsBotMembers(t.d.World, view.Slot(t.d.Cfg)) &&
		t.hooks.GatherHold(&t.gatherSince, now)
}

// leaderTeleported is Hooks.LeaderTeleported, false when off.
func (t *Trip) leaderTeleported() bool {
	return t.hooks.LeaderTeleported != nil && t.hooks.LeaderTeleported()
}
