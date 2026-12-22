package errand

import (
	"strconv"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// NPC visit timing, shared by the gatekeeper and Newbie Guide errands. Each
// is a second copy of botclient's (visit.go), the one the present brain keeps.
const (
	// visitArrive is how close to an NPC's spawn the bot walks looking for
	// it: there and still out of sight, the NPC is not there. It is also
	// how close to an NPC in sight the bot walks before it clicks.
	visitArrive = 300
	// visitClicks is how many clicks (selections and talks) a visit spends
	// before it leaves the NPC alone for ShunFor.
	visitClicks = 6
	// ShunFor is how long an errand leaves an NPC alone after its visit
	// gave up on it.
	ShunFor = 10 * time.Minute
	// visitLook is how long after the bot appeared at a landing point a
	// visit there waits for the NPC to come in sight before it calls the
	// NPC absent: a loading-screen teleport empties the world, and the
	// server shows the objects around the landing point only once the
	// client reports Appearing.
	visitLook = 3 * time.Second
	// TalkWait is how long a click on the selected NPC waits for its page
	// (trainer.go trainerTalkTimeout), ReplyWait how long a bypass waits for
	// its answer (trainerReplyTimeout): the waits Visit.Sent starts. An
	// errand whose answer takes longer sets its own with Visit.Await.
	TalkWait  = 20 * time.Second
	ReplyWait = 5 * time.Second
	// visitTalkRange is how far from an NPC a visit's stand point may lie:
	// the server's interaction distance (network/targeting.go
	// interactionDistance).
	visitTalkRange = 150
	// talkReach is how far from an NPC a stand point with no open line to
	// it may lie: the server's interaction distance less the walk's slop at
	// the stand point and the approach's last position update.
	talkReach = visitTalkRange - 2*walk.Slop
)

// Visit walks to an NPC's spawn, then selects and talks to the NPC until its
// page opens: the way in of the gatekeeper and Newbie Guide errands, and of
// every errand that visits an NPC. It is owned by the brain goroutine. The
// zero Visit is no visit.
type Visit struct {
	// npcID is the NPC template visited, standing at at.
	npcID int32
	at    botclient.Point
	// obj is the NPC's object id once it is in sight, 0 before.
	obj int32
	// opened is set when the NPC's page came back for the last click.
	opened bool
	// waitUntil, when set, is when the answer to the last click or bypass
	// of the visit is given up on.
	waitUntil time.Time
	clicks    int
	// stand is the stand point the visit walks to before it clicks the NPC
	// in sight, standFor where the NPC stood when it was chosen; both zero
	// before one.
	stand, standFor botclient.Point
	// noLine is set when the stand point offers no open line to the NPC
	// (a talk point).
	noLine bool
	// failedAt is the walker's EndedAt of the last unreachable walk to a
	// talk point a click was spent on; zero before one.
	failedAt time.Time
	// walkAt is where the walk toward the spawn heads: at, or the bot's
	// ground nearest it; zero before the walk.
	walkAt botclient.Point
	// why is why the approach, or the walk, last failed.
	why Reason
}

// NewVisit is a visit to NPC template npcID standing at at.
func NewVisit(npcID int32, at botclient.Point) Visit { return Visit{npcID: npcID, at: at} }

// Active reports whether a visit runs.
func (v *Visit) Active() bool { return v != nil && v.npcID != 0 }

// NPCID is the NPC template visited, 0 for no visit.
func (v *Visit) NPCID() int32 {
	if v == nil {
		return 0
	}
	return v.npcID
}

// At is where the NPC stood when the visit was chosen.
func (v *Visit) At() botclient.Point {
	if v == nil {
		return botclient.Point{}
	}
	return v.at
}

// Obj is the NPC's object id once it is in sight, 0 before.
func (v *Visit) Obj() int32 {
	if v == nil {
		return 0
	}
	return v.obj
}

// Opened reports whether the NPC's page came back for the last click.
func (v *Visit) Opened() bool { return v != nil && v.opened }

// Reopen sets the page open or not: an errand that followed a link on the
// page leaves it closed until the next page.
func (v *Visit) Reopen(opened bool) {
	if v != nil {
		v.opened = opened
	}
}

// Clicks is how many clicks the visit has spent.
func (v *Visit) Clicks() int {
	if v == nil {
		return 0
	}
	return v.clicks
}

// Why is why the approach, or the walk, last failed.
func (v *Visit) Why() Reason {
	if v == nil {
		return ReasonNone
	}
	return v.why
}

// Stand is the stand point the visit walks to before it clicks, zero before
// one.
func (v *Visit) Stand() botclient.Point {
	if v == nil {
		return botclient.Point{}
	}
	return v.stand
}

// WalkAt is where the walk toward the spawn heads, zero before the walk.
func (v *Visit) WalkAt() botclient.Point {
	if v == nil {
		return botclient.Point{}
	}
	return v.walkAt
}

// Waiting reports whether the answer to the visit's last click or bypass is
// still awaited at now.
func (v *Visit) Waiting(now time.Time) bool { return v != nil && now.Before(v.waitUntil) }

// InFlight reports whether a step of the visit is in flight at now: its page
// is open or the answer to a click or bypass is awaited (the party's
// townStep).
func (v *Visit) InFlight(now time.Time) bool {
	return v.Active() && (v.opened || now.Before(v.waitUntil))
}

// Await has the visit give up on an answer at until: the deadline of a
// request the errand sent itself. The zero time ends the wait.
func (v *Visit) Await(until time.Time) {
	if v != nil {
		v.waitUntil = until
	}
}

// Sent records a packet of the visit that went out at now: a click or a
// bypass acting on the visited NPC. A click that talks starts a TalkWait, a
// bypass a ReplyWait.
func (v *Visit) Sent(a botclient.Action, now time.Time) {
	if v == nil || v.obj == 0 || a.Object() != v.obj {
		return
	}
	switch a.Kind() {
	case botclient.ActSelect:
		v.clicks++
	case botclient.ActTalk:
		v.clicks++
		v.opened, v.waitUntil = false, now.Add(TalkWait)
	case botclient.ActBypass:
		v.opened, v.waitUntil = false, now.Add(ReplyWait)
	}
}

// Page moves the visit on with page ev, reporting whether it is the visited
// NPC's.
func (v *Visit) Page(ev botclient.NpcHtmlMessage) bool {
	if v == nil || v.obj == 0 || ev.ObjectID != v.obj {
		return false
	}
	v.opened, v.waitUntil = true, time.Time{}
	return true
}

// NPCBypass is the bypass of command cmd on the page npc obj opened
// (bypass.go bypassNpc: npc_<object id>_<command>).
func NPCBypass(obj int32, cmd string) string {
	return "npc_" + strconv.Itoa(int(obj)) + "_" + cmd
}

// BypassTo is the action that sends bypass command cmd, a link of the page
// npc obj opened.
func BypassTo(obj int32, cmd string) botclient.Action {
	a := botclient.BypassAction(cmd)
	a.SetObject(obj)
	return a
}

// selectAction is a click that selects NPC id from from, and talkAction one
// that talks to the NPC selected: copies of botclient's (combat_rules.go,
// trainer.go).
func selectAction(id int32, from botclient.Point) botclient.Action {
	return clickAction(botclient.ActSelect, id, from)
}

func talkAction(id int32, from botclient.Point) botclient.Action {
	return clickAction(botclient.ActTalk, id, from)
}

func clickAction(kind botclient.ActionKind, id int32, from botclient.Point) botclient.Action {
	var a botclient.Action
	a.SetKind(kind)
	a.SetPayload(botwire.EncodeAction(id, from))
	a.SetObject(id)
	return a
}

// horizontal2 and dist2 are the squared horizontal distance between a and b:
// copies of the ones view, kit and walk keep.
func horizontal2(a, b botclient.Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}

// Awaiting reports whether the visit holds a deadline for an answer, however
// long past: the zero time is no wait at all, which an expired one is not
// (the gatekeeper trip talks again after an unanswered link, and sends the
// next one only when none was asked).
func (v *Visit) Awaiting() bool { return v != nil && !v.waitUntil.IsZero() }
