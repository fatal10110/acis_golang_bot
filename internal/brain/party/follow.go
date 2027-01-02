package party

import (
	"log/slog"
	"math"
	"math/rand/v2"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/training"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The follow side of the party: the member that follows its leader (rule
// "follow"), pulls for it and defends its mates (rules "pull", "assist"), raises
// the fallen (rule "raise"), and, in a player's party, stays with it in town and
// recalls after it (town.go). It is the port of the present brain's follow.go,
// party_pull.go, party_town.go and raise.go (party-follow, part of #1162, #1225);
// docs/new-brain/party-follow.md has the hooks, the wiring and the choices. The
// strand and the carried state are the spot side's (strand.go): Stranded and Carried.

// FollowDeps are the dependencies of the follow side (embedded in Deps). Each nil
// is that feature off, and the answer is in its comment.
type FollowDeps struct {
	// Walker walks the member to its slot and the raiser to a corpse; nil: no
	// rule of the side walks, and "follow" does not match.
	Walker *walk.Walker
	// Combat fights what the member pulls and defends, gives the support gate and
	// holds the cast in flight a raise scroll's read becomes; nil: no pull,
	// assist, defence or raise.
	Combat *combat.Combat
	// Rest says whether the party's rest gap holds a pull off; nil: never.
	Rest *rest.Rest
	// PartyBuffer gives the leader's assist target, where a mate stands and the
	// buffs due on the slot (pull's gather hold); nil: no assist, and a mate is
	// where the world last saw it.
	PartyBuffer *partybuffer.PartyBuffer
	// Stand is the brain's one sit/stand toggle; nil sends none.
	Stand *kit.SitStand
	// Rand draws the slot behind the leader and the delays; nil draws the middle
	// of each range (a slot straight behind the leader, the shortest delay).
	Rand *rand.Rand
	// Log is the bot's logger (the raise's "raise held" records, the trip to the
	// leader's town); nil logs nothing.
	Log *slog.Logger
	// Decision is the rule of the latest decision, "" for none: the record of a
	// member left behind times each (behindlog.go). Nil: none is known.
	Decision func() string
	// Build is the kernel's build fact (the SitMP a raiser rests below); nil: no
	// threshold.
	Build func() facts.Build
	// Errand is the errand fact: the kernel's, in which Town is never true with a
	// gatekeeper trip under way. Errands are the kernel's list, which "town
	// errands dropped" is the Drop of. Nil: no errand is under way, none dropped.
	Errand  func() facts.Errand
	Errands func() []errand.Errand
	// Training says whether the trainer errand's hop drives a gatekeeper trip
	// (HopDriving); the supply trip and the gear errand's step in flight are
	// theirs. Each nil is that feature off, and none of its trips or steps.
	Training   *training.Training
	SupplyTrip *supplytrip.SupplyTrip
	Gear       *gear.Gear
	// StoodAt is when the bot last stood up (the kernel's stoodAt), which an item
	// cast waits behind; nil: never.
	StoodAt func() time.Time
	// Escape is the walker's breaker of every /unstuck the bot sends (the recall's
	// /unstuck is allowed by it); nil: never open.
	Escape *walk.Breaker
}

// FollowHooks are what the follow side reads from features above (embedded in
// Hooks). A nil one is that feature off.
type FollowHooks struct {
	// BotsBehind reports whether a living bot member of the slot is farther from
	// lead than the leader's GatherRange (and no farther than FarAway): where a
	// member holds its fresh pulls the way its leader holds its farm target (the
	// gather's botsBehind, party-spots'): false, no hold.
	BotsBehind func(slot Command, lead Point, now time.Time) bool
}

// follow is the follow side's state, owned by the brain's goroutine.
type follow struct {
	d    FollowDeps
	slot followSlot
	// runToggledAt is the last walk/run toggle not yet settled (kept across
	// leaders).
	runToggledAt time.Time
	// defend is the monster last seen hitting a mate (pull.go), pull the clocks
	// of the pull's gather hold.
	defend defendPlan
	pull   pullHold
	// raise is the raiser's memory (raise.go), town the member's town leash and
	// trip (town.go).
	raise raiseState
	town  townState
	// recall is the stranded member's recall toward its bot leader's town
	// (leader_recall.go).
	recall townRecall
	// corpse is what a join member keeps of its bot leader's death (triphold.go).
	corpse corpseWatch
	// retry spaces the searches of a member whose leave is held (keepParty).
	retry time.Time
}

// newFollow is the follow side of p.
func newFollow(_ *Party, d FollowDeps) follow { return follow{d: d} }

const (
	// followArc is the widest angle off straight behind the leader a slot is
	// drawn at, either side.
	followArc = math.Pi / 3
	// followArrive is how close to its slot the bot has arrived.
	followArrive = 50
	// headingUnits is a full turn in the units of a heading.
	headingUnits = 65536
	// followStill is how long a leader in sight stands still before a follow walk
	// toward it takes long segments (walk.FollowStill, #344); followReportStill
	// is the same for a leader out of sight, whose position the server reports
	// every 12 s (PartyMemberPosition): a report that moved means the leader may
	// still be moving until the next one.
	followStill       = 3 * time.Second
	followReportStill = 13 * time.Second
	// A walk to a slot still under way is kept while its leader's shift from
	// where the slot was taken is small against the way the member still has to
	// its slot (holdsSlot, #1613): at most one followHoldShare of it and
	// followHoldMax units, no more than followFloor up or down, and for no
	// longer than followHoldFor after the slot was taken (a long route planned
	// again from farther along is often the shorter one).
	followHoldFor   = 45 * time.Second
	followHoldShare = 4
	followHoldMax   = 1000
	followFloor     = 128
)

// followSlot is the bot's slot behind its party leader.
type followSlot struct {
	// leader is the leader the slot is drawn for; angle (off straight behind) and
	// radius are drawn again for a new one.
	leader int32
	angle  float64
	radius int32
	// anchor is where the leader stood when the bot last took its slot; anchored
	// is false until the first time.
	anchor   Point
	anchored bool
	// takenAt is when the slot was last taken.
	takenAt time.Time
	// alarm is the re-path's own wake-up. Its At is when the pending re-path goes
	// out, zero for none: spending the alarm disarms it but leaves At set until
	// the re-path goes out.
	alarm kit.Alarm
	// dest is the slot the bot walks to while traveling; stuck is set once the
	// walk there ended unreachable, until the leader moves on.
	dest      Point
	traveling bool
	stuck     bool
	// seen is where the leader was at the last decision, seenOK false before the
	// first; movedAt is when the leader was last seen moving or found away from
	// seen, zero for never (still).
	seen    Point
	seenOK  bool
	movedAt time.Time
}

// still reports whether the leader has stood still long enough at now for a
// follow walk toward it to take long segments (#344): it was not seen moving, nor
// found more than walk.SameDest from where it was at the last decision, for
// followStill in sight and followReportStill out of sight. A leader never seen
// moving stands still. It records the leader's position for the next decision, so
// it runs once per decision.
func (v *followSlot) still(lead leaderView, now time.Time) bool {
	if lead.obj != nil && lead.obj.Moving(now) ||
		v.seenOK && horizontal2(lead.pos, v.seen) > walk.SameDest*walk.SameDest {
		v.movedAt = now
	}
	v.seen, v.seenOK = lead.pos, true
	wait := followStill
	if lead.obj == nil {
		wait = followReportStill
	}
	return v.movedAt.IsZero() || now.Sub(v.movedAt) >= wait
}

// leaderView is what the bot knows of its leader at a decision.
type leaderView struct {
	pos Point
	// obj is the leader while in sight, nil when pos is its last
	// PartyMemberPosition.
	obj *botclient.Object
}

// otherFloor reports whether the leader at pos stands on another floor than the
// level of p at now (walk.Walker.OtherFloor, #1672). Never while obj, the leader
// in sight, moves: its height then lies between those of its move's ends.
func (p *Party) otherFloor(obj *botclient.Object, pos, at Point, now time.Time) bool {
	return (obj == nil || !obj.Moving(now)) && p.follow.d.Walker.OtherFloor(pos, at)
}

// offSlotFloor reports whether the bot stands at now on another floor than its
// slot's. It compares the slot with where the walker says the bot stands, as the
// walker judges arrival, so a bot that arrived at its slot is never off it.
func (p *Party) offSlotFloor(now time.Time) bool {
	w := p.follow.d.Walker
	return w.OtherFloor(p.follow.slot.dest, w.Standing(now))
}

// holdsSlot reports whether the walk under way to the slot, taken with the leader
// at f.anchor, still serves at now a leader at lead, the member at from: the
// leader moved little against the way the member still has, so a new slot would
// plan the whole route again for much the same walk. The share shrinks the bound
// as the member closes in; a leader that teleported farther than the bound, or
// went more than followFloor up or down, is past it at once. The shift is
// measured from the anchor, so small steps add up.
func (f *followSlot) holdsSlot(lead, from Point, now time.Time) bool {
	shift := horizontal2(lead, f.anchor)
	rise := int64(lead.Z) - int64(f.anchor.Z)
	return f.traveling && now.Sub(f.takenAt) < followHoldFor && shift <= followHoldMax*followHoldMax &&
		shift*followHoldShare*followHoldShare <= horizontal2(from, f.dest) &&
		max(rise, -rise) <= followFloor
}

// Follow keeps a party member in its slot behind a leader other than itself, or
// any bot behind the commander a GM told it to follow (Orders.Followed): it takes
// the slot when it joins, and again only once the leader moved Repath away from
// where it stood then or stands on another floor than the slot (or the bot drifted
// farther than MaxDist+Repath from it, or off its slot's floor, after a fight),
// DelayMin to DelayMax after noticing. Another floor is another geodata layer,
// not a height a slope climbs (walk.Walker.OtherFloor, #1672). A bot with a long
// way still to its slot keeps walking to it for a while when the leader's shift
// is small against that way (holdsSlot). A bot still walking to its
// last slot when the leader moves on keeps walking there through the delay, and
// turns to the new slot once it ends (the segment in flight runs out first). It
// matches the leader's walk or run, and stands up before it moves. A leader out of
// sight is followed to its last PartyMemberPosition (sent every 12 s); a bot that
// died and came back in town walks back to it the same way. While following, the
// rule holds the turn: no farming spot, goal or idle drift pulls the bot away.
// Server-side follow (a second Action on the leader) is not used: it glues the
// bot to the leader. A member of a player's party running an errand in its
// leader's town holds the turn without a slot (townErrand), but for a visit whose
// rule runs below it (the Newbie Guide's, Seven Signs'): that one has the turn.
//
// The slot is snapped into the leader's SCC (Walker.InSCC), the leader's own
// point when that lands on another floor, and walked through the walker (D13),
// which may take one-way drops toward it: a slot across a wall is
// routed around it, a leader below a ledge is followed down, and a leader on
// ground the bot cannot climb to is not chased: the walk ends unreachable and the
// bot waits for the leader to move on. The walk takes segments of at most
// movingSegment toward a leader that moves (walk.Follow), and the planner's long
// ones toward a leader that stands still (walk.FollowStill); a leader that starts
// moving resets such a walk, which lets the segment in flight run out and replans
// from its end with the cap (#344). A route planned with the cap is kept when
// only the leader starts or stops.
//
// Pacing: each move is one walker segment (MoveBackwardToLocation) and each
// toggle one RequestActionUse, at most one per decision, through the kernel's
// frame pacer (gateNone); a toggle waits kit.ToggleSettle for the server's answer
// and the run toggle as long after the last. Off, or with no walker: no match.
func (p *Party) Follow(now time.Time) (Action, bool) {
	if !p.active() || p.follow.d.Walker == nil {
		return Action{}, false
	}
	pol, w, f := &p.p.Follow, p.w, &p.follow.slot
	id := p.orders.Followed()
	// On its leader's gatekeeper trip the member walks to that gatekeeper under
	// rule "travel" (PartyTrip).
	if !p.followsLeader() {
		f.leader = 0
		return Action{}, false
	}
	// A member stranded out of every gatekeeper's reach recalls before it walks
	// on (TripToBotLeader).
	if p.follow.recall.due {
		if a, ok := p.recallToLeader(now); ok {
			return a, true
		}
	}
	// A member of a player's party on an errand in its leader's town holds no slot
	// (#941): it goes back to one once the errand ends.
	if p.townErrand(now) {
		f.leader = 0
		// A visit whose rule runs below "follow" takes the turn itself: holding it
		// here would freeze the member (townErrand).
		return Action{}, !p.belowOnly()
	}
	if f.leader != id {
		*f = followSlot{
			leader: id,
			angle:  (2*p.float() - 1) * followArc,
			radius: pol.MinDist + p.intn(max(pol.MaxDist-pol.MinDist, 0)+1),
		}
	}
	// A walk off cut off ground under way keeps the turn wherever the leader
	// is (#1684): the walk to it would end it on that ground again.
	if p.spots.Leaving() {
		if a, ok := p.spots.LeaveCutOff(now); ok {
			return a, true
		}
	}
	lead, ok := p.leaderOf(id, now)
	if !ok {
		return Action{}, true
	}
	// A walk to the leader that ended unreachable from cut off ground stays so
	// wherever the leader goes: the member recalls (#1678). While the recall
	// casts, a new slot's walk waits it out (walker.escaping).
	if f.stuck {
		if a, ok := p.spots.LeaveCutOff(now); ok {
			return a, true
		}
	}
	purpose := walk.Follow
	if f.still(lead, now) {
		purpose = walk.FollowStill
	}
	s := &w.Self
	if run := lead.obj == nil || lead.obj.Running; run != s.Running && now.Sub(p.follow.runToggledAt) >= kit.ToggleSettle {
		return walkRunAction(), true
	}
	from := s.Position(now)
	moved := !f.anchored ||
		(dist2(lead.pos, f.anchor) > int64(pol.Repath)*int64(pol.Repath) || p.otherFloor(lead.obj, lead.pos, f.dest, now)) &&
			!f.holdsSlot(lead.pos, from, now)
	far := max(int64(pol.MaxDist)+int64(pol.Repath), 0)
	drifted := !f.traveling && !f.stuck && !s.Moving(now) &&
		(dist2(from, lead.pos) > far*far || p.offSlotFloor(now))
	if (moved || drifted) && f.alarm.At.IsZero() {
		f.alarm = kit.Alarm{At: now.Add(p.followDelay()), Armed: true}
	}
	// A re-path pending while the bot travels keeps it walking to the old slot, so
	// its next segment goes out; the new slot resets the walk once the delay ends.
	// Only a bot standing still waits the delay out.
	if !f.alarm.At.IsZero() && !now.Before(f.alarm.At) {
		if s.Sitting {
			return p.stand(now), true
		}
		slot := offset(lead.pos, p.behind(lead, from, now)+f.angle, f.radius)
		f.dest = p.follow.d.Walker.InSCC(lead.pos, slot)
		// Stairs put two floors in one SCC: a slot drawn off a deck's edge can
		// land under it.
		if p.follow.d.Walker.OtherFloor(lead.pos, f.dest) {
			f.dest = p.follow.d.Walker.InSCC(lead.pos, lead.pos)
		}
		f.alarm, f.anchor, f.anchored, f.takenAt = kit.Alarm{}, lead.pos, true, now
		f.traveling, f.stuck = true, false
	}
	if !f.traveling {
		return Action{}, true
	}
	a, st := p.follow.d.Walker.GoTo(f.dest, followArrive, purpose, now)
	switch st {
	case walk.Arrived:
		f.traveling = false
	case walk.Unreachable:
		f.traveling, f.stuck = false, true
	}
	return a, true
}

// followsLeader reports whether rule "follow" has a leader to follow: a follow
// distance, a leader other than the bot, and no gatekeeper trip of its leader's
// (rule "travel" walks that).
func (p *Party) followsLeader() bool {
	id := p.orders.Followed()
	return p.p.Follow.MaxDist > 0 && id != 0 && id != p.w.Self.ObjectID && !p.PartyTrip()
}

// leaderOf is where the leader is: in sight, or at its last reported position;
// false before either is known.
func (p *Party) leaderOf(id int32, now time.Time) (leaderView, bool) {
	if o := p.w.Objects[id]; o != nil {
		return leaderView{pos: o.Position(now), obj: o}, true
	}
	if m := p.w.Party.Members[id]; m != nil && !m.PosAt.IsZero() {
		return leaderView{pos: m.Pos}, true
	}
	return leaderView{}, false
}

// behind is the direction from the leader to straight behind it: opposite where
// it is going, where it came from since the last slot, or the way it faces. A
// leader out of sight standing where it stood has no known front: the slot is on
// the bot's side of it.
func (p *Party) behind(lead leaderView, from Point, now time.Time) float64 {
	f, o, at := &p.follow.slot, lead.obj, lead.pos
	switch {
	case o != nil && o.Moving(now):
		to := o.Move().To()
		return math.Atan2(float64(at.Y-to.Y), float64(at.X-to.X))
	case f.anchored && (at.X != f.anchor.X || at.Y != f.anchor.Y):
		return math.Atan2(float64(f.anchor.Y-at.Y), float64(f.anchor.X-at.X))
	case o != nil:
		return float64(o.Heading)*2*math.Pi/headingUnits + math.Pi
	}
	return math.Atan2(float64(from.Y-at.Y), float64(from.X-at.X))
}

// followDelay is the wait between noticing the leader moved and moving.
func (p *Party) followDelay() time.Duration {
	f := &p.p.Follow
	return p.between(f.DelayMin, f.DelayMax)
}

// FollowSent is the hook of the sent list for an ActWalkRun: the run toggle is
// not settled until the server answers. Off: nothing.
func (p *Party) FollowSent(a Action, now time.Time) {
	if p != nil && a.Kind() == botclient.ActWalkRun {
		p.follow.runToggledAt = now
	}
}

// LeavePartySent is the hook of the sent list for an ActLeaveParty (the present
// leavePartySent): a party the bot left on its own loses it no leader, so the
// watch on the leader is reset. The withdrawal's own flag is the orders'
// (Orders.Sent). Off: nothing.
func (p *Party) LeavePartySent() {
	if p != nil {
		p.death.ResetWatch()
	}
}

// FollowDue is the time the follow's re-path alarm wakes the brain at and whether
// it still does: a wake source of the kernel's. DefendDue (pull.go) is the
// defence's.
func (p *Party) FollowDue() (time.Time, bool) {
	if p == nil {
		return time.Time{}, false
	}
	return p.follow.slot.alarm.Due()
}

// FollowSpend disarms the follow's alarm once its time is not after now.
func (p *Party) FollowSpend(now time.Time) {
	if p != nil {
		p.follow.slot.alarm.Spend(now)
	}
}

// PartyTrip reports whether the bot is on its leader's gatekeeper trip as a
// member: rules "leader" and "follow" leave it to rule "travel", and its supply
// trip does not answer the leader's teleport (the present partyTrip, which is
// Trip.Follow() && Trip.Active(), docs/new-brain.md section 5). death's and
// partybuffer's Hooks.PartyTrip are this. Off: false.
func (p *Party) PartyTrip() bool {
	return p != nil && p.trip.Follow() && p.trip.Active()
}

// walkRunAction is the walk/run toggle.
func walkRunAction() Action {
	var a Action
	a.SetKind(botclient.ActWalkRun)
	a.SetPayload(botwire.EncodeRequestActionUse(botclient.ActionWalkRun))
	return a
}

// stand is the sit/stand toggle, no action for a brain with none.
func (p *Party) stand(now time.Time) Action {
	if p.follow.d.Stand == nil {
		return Action{}
	}
	return p.follow.d.Stand.Action(now)
}

// float and intn draw from the brain's source: the middle of the range for a
// brain with none.
func (p *Party) float() float64 {
	if p.follow.d.Rand == nil {
		return 0.5
	}
	return p.follow.d.Rand.Float64()
}

func (p *Party) intn(n int32) int32 {
	if p.follow.d.Rand == nil || n <= 1 {
		return 0
	}
	return p.follow.d.Rand.Int32N(n)
}

// between is a duration between lo and hi, lo for a brain with no source.
func (p *Party) between(lo, hi time.Duration) time.Duration {
	if p.follow.d.Rand == nil {
		return lo
	}
	return lo + time.Duration(p.follow.d.Rand.Int64N(int64(max(hi-lo, 0))+1))
}

// offset is the point dist away from p in the horizontal direction angle.
func offset(p Point, angle float64, dist int32) Point {
	return Point{
		X: p.X + int32(math.Round(float64(dist)*math.Cos(angle))),
		Y: p.Y + int32(math.Round(float64(dist)*math.Sin(angle))),
		Z: p.Z,
	}
}

// dist2 is the squared horizontal distance between a and b, horizontal2 the same.
func dist2(a, b Point) int64 { return horizontal2(a, b) }

func horizontal2(a, b Point) int64 {
	dx, dy := int64(a.X)-int64(b.X), int64(a.Y)-int64(b.Y)
	return dx*dx + dy*dy
}
