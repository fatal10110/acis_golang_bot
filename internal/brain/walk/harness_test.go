package walk

import (
	"encoding/binary"
	"log/slog"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The ported tests name botclient's types as the present brain's tests do.
type (
	Point              = botclient.Point
	Action             = botclient.Action
	Event              = botclient.Event
	MoveToLocation     = botclient.MoveToLocation
	StopMove           = botclient.StopMove
	NpcHtmlMessage     = botclient.NpcHtmlMessage
	TeleportToLocation = botclient.TeleportToLocation
	SystemMessage      = botclient.SystemMessage
	ValidateLocation   = botclient.ValidateLocation
	UserInfo           = botclient.UserInfo
	NPCInfo            = botclient.NPCInfo
	CharInfo           = botclient.CharInfo
	StatusUpdate       = botclient.StatusUpdate
	Item               = botclient.Item
	ItemList           = botclient.ItemList
	MagicSkillUse      = botclient.MagicSkillUse
	ActionFailed       = botwire.ActionFailed
	ActionKind         = botclient.ActionKind
	SelfState          = botclient.SelfState
)

const (
	ActMove        = botclient.ActMove
	ActHold        = botclient.ActHold
	ActUserCommand = botclient.ActUserCommand
	ActUseItem     = botclient.ActUseItem
	ActTalk        = botclient.ActTalk
	ActAttack      = botclient.ActAttack
	ActSitStand    = botclient.ActSitStand
	StatusHP       = botclient.StatusHP
	FrameRate      = botclient.FrameRate
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID = int32(0x10000001)
	npcID  = int32(0x20000001)
	pcID   = int32(0x20000002)
)

// fakeClock is a botclient.Clock that moves only when a test sets it; the
// walker reads Now only.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("walk: the walker sets no timer") }

// recordSender keeps the frames a rig sent.
type recordSender struct{ frames [][]byte }

// newTestWorld is a world whose self (selfID, running at 100 units per
// second) stands at the origin, with an NPC and a player in sight.
func newTestWorld(tb testing.TB) *botclient.World {
	tb.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Apply(NPCInfo{ObjectID: npcID, NPCID: 20001, Attackable: true, Pos: Point{X: 1000}, RunSpeed: 200, WalkSpeed: 50, Running: true}, t0)
	w.Apply(CharInfo{ObjectID: pcID, Name: "other", Pos: Point{Y: 1000}, RunSpeed: 100, Running: true}, t0)
	return w
}

// rig is the kernel's order around a walker, as the brain runs it: an event
// reaches the walker's answer before World.Apply, a packet passes the frame
// pacer before the walker is told it went out. It holds nothing the brain's
// rules own.
type rig struct {
	t     testing.TB
	walk  *Walker
	world *botclient.World
	nav   *botclient.Nav
	doors *botclient.DoorReporter
	pace  botclient.Pacer
	out   *recordSender
	clock *fakeClock
	// nextTick and reactAt are the decision gate's two clocks, as the brain
	// keeps them; tick is the regular tick's length.
	nextTick, reactAt time.Time
	tick              time.Duration
}

// newRig is a walker at t0 on n, the bot standing at pos, its counters in a
// registry of its own.
func newRig(t testing.TB, n *botclient.Nav, pos Point) (*rig, *recordSender, *botmetrics.Registry) {
	t.Helper()
	w := newTestWorld(t)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 100, 100
	w.Apply(TeleportToLocation{ObjectID: selfID, Pos: pos, Fast: true}, t0)
	if n != nil {
		// As the brain's constructor sets the world up for walking.
		w.SetGround(n.Engine)
		w.SetWater(n.Water)
	}
	reg := botmetrics.NewRegistry()
	r := &rig{t: t, world: w, nav: n, pace: botclient.NewPacer(t0), out: &recordSender{}, clock: &fakeClock{now: t0}}
	hooks := Hooks{Stand: func(time.Time) Action {
		var a Action
		a.SetKind(ActSitStand)
		return a
	}}
	if n != nil && n.Doors != nil {
		r.doors = botclient.NewDoorReporter(n.Doors)
	}
	r.tick, r.nextTick = time.Minute, t0.Add(time.Minute)
	r.walk = New(w, r.clock, nil, reg.NewBot(), n, hooks)
	return r, r.out, reg
}

// handle applies a batch of events received at now: the walker's answer first
// (before World.Apply), the door table's observation, then the world.
func (r *rig) handle(batch []Event, now time.Time) error {
	for _, ev := range batch {
		r.walk.Observe(ev, now)
		if r.doors != nil {
			r.doors.Observe(ev)
		}
		r.world.Apply(ev, now)
	}
	return nil
}

// send passes a through the frame pacer and, when it goes, records it and
// tells the walker, as the kernel's send does.
func (r *rig) send(a Action, now time.Time) (bool, error) {
	g := a.Gate()
	if !r.pace.Allow(g, now) {
		return false, nil
	}
	r.out.frames = append(r.out.frames, slices.Clone(a.Payload()))
	r.pace.Sent(g, now)
	r.walk.Sent(a, now)
	return true, nil
}

// moveOrigin is the origin of a MoveBackwardToLocation payload.
func moveOrigin(p []byte) Point {
	i := func(off int) int32 { return int32(binary.LittleEndian.Uint32(p[off:])) }
	return Point{X: i(13), Y: i(17), Z: i(21)}
}

// moveTarget is the target of a MoveBackwardToLocation payload.
func moveTarget(p []byte) Point {
	i := func(off int) int32 { return int32(binary.LittleEndian.Uint32(p[off:])) }
	return Point{X: i(1), Y: i(5), Z: i(9)}
}

// segAnswer is the server's MoveToLocation for the bot's segment from origin to
// dest: the click's height plus the collision height, as moveLivePlayer
// answers an open straight click.
func segAnswer(origin, dest Point) MoveToLocation {
	dest.Z += defaultCollisionHeight
	return MoveToLocation{ObjectID: selfID, Origin: origin, Dest: dest}
}

// runFor is the time a segment from a to b takes at the test speed, plus
// one position tick.
func runFor(a, b Point) time.Duration {
	return time.Duration(float64(time.Second)*math.Sqrt(float64(horizontal2(a, b)))/100) + positionTick
}

// segRun is how long after now the walker of b sends its next segment: one
// position tick past the modeled end of the bot's own move (the walk wake).
func segRun(b *rig, now time.Time) time.Duration {
	return b.world.Self.Arrival().Add(positionTick).Sub(now)
}

// handleOne is handle of one event.
func (r *rig) handleOne(tb testing.TB, ev Event, now time.Time) {
	tb.Helper()
	if err := r.handle([]Event{ev}, now); err != nil {
		tb.Fatal(err)
	}
}

// stopAt stands the bot at p at now, as a correction in place does.
func (r *rig) stopAt(p Point, now time.Time) {
	r.world.Apply(TeleportToLocation{ObjectID: selfID, Pos: p, Fast: true}, now)
}

// castUntil has the bot's own cast hit at end, as its MagicSkillUse at now.
func (r *rig) castUntil(now, end time.Time) {
	r.world.Apply(MagicSkillUse{CasterID: selfID, SkillID: 1, HitTime: end.Sub(now)}, now)
}

// talkAction is a click on the NPC id from from, as the visits send it.
func talkAction(id int32, from Point) Action {
	var a Action
	a.SetKind(ActTalk)
	a.SetPayload(botwire.EncodeAction(id, from))
	a.SetObject(id)
	return a
}

// attackAction is an attack click on id.
func attackAction(id int32) Action {
	var a Action
	a.SetKind(ActAttack)
	a.SetObject(id)
	return a
}

func discardLog() *slog.Logger { return slog.New(slog.DiscardHandler) }

// decisionAt is when the next decision is due: the regular tick or the
// reaction delay, whichever the brain holds, or the walk wake when sooner
// (the kernel's decision gate takes the earliest wake source).
func (r *rig) decisionAt() time.Time {
	t := r.nextTick
	if !r.reactAt.IsZero() {
		t = r.reactAt
	}
	if at, ok := r.walk.WakeAt(); ok && at.Before(t) {
		t = at
	}
	return t
}

// wake runs a decision gate at now: once it is due the walk wake is spent, a
// decision that asks for no walk runs, and the next regular tick is set.
func (r *rig) wake(now time.Time) error {
	if now.Before(r.decisionAt()) {
		return nil
	}
	r.walk.SpendWake(now)
	r.nextTick, r.reactAt = now.Add(r.tick), time.Time{}
	r.walk.BeginDecision()
	return nil
}

// slowSwing is the swing of an unknown attack speed: 500000/200 ms
// (botclient's combat_world.go slowSwing).
const slowSwing = 2500 * time.Millisecond
