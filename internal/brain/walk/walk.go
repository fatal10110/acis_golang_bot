package walk

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// Hooks are what the walker reads from features above it (docs/new-brain.md
// section 5, the up-calls of walk). Each is set by the kernel from the
// feature that owns it; a nil one means that feature is off.
type Hooks struct {
	// Stand is the sit/stand toggle that stands the bot up (kit.SitStand's
	// Action): a sitting bot walks only after it. Nil: no toggle goes out.
	Stand func(now time.Time) botclient.Action
	// KarmaArea is the columns a karma bot's walk from pos to dest keeps out
	// of (towns and guards, docs/pvp/karma.md); nil, or a nil result, is
	// none.
	KarmaArea func(pos, dest botclient.Point) func(x, y int) bool
	// SiegeArea is the columns of the running battlefields the bot does not
	// fight in (docs/pvp/siege.md "Not taking part"); a walk with no way
	// around them crosses them.
	SiegeArea func(pos, dest botclient.Point, now time.Time) func(x, y int) bool
	// StoodAt is when the bot's last stand-up from a sit went out (the
	// kernel's stoodAt record): the server queues an item cast behind it.
	StoodAt func() time.Time
	// InSiege reports whether the bot takes part in its clan's siege, which a
	// bot shut in by closed doors does not leave (walker.staysPut).
	InSiege func() bool
	// Dry is called when LeaveWater finds the bot out of water: a pick that
	// found no landing in reach (spotState.adrift) is over.
	Dry func()
	// WayFrom reports whether dry ground p has a way out: a gatekeeper or a
	// spot reachable from it. Nil: every ground does.
	WayFrom func(p NavPoint) bool
	// GateFrom reports whether a gatekeeper is reachable from dry ground p:
	// where the walk off ground with no way lands (Walker.LeaveGround). Nil:
	// no such walk.
	GateFrom func(p NavPoint) bool
}

// Constants of botclient the walker shares; each is a second copy of the
// unexported original, named in its comment.
const (
	// escapeRetry is how long after an /unstuck whose recall cast is not
	// running (refused, or cut short) the bot asks again (death.go).
	escapeRetry = 30 * time.Second
	// msgNoUnstuckPetition is the server's refusal of /unstuck where the bot
	// cannot use it (SystemMessageNoUnstuckPleaseSendPetition; death.go).
	msgNoUnstuckPetition int32 = 1043
	// userCommandEscape is the /unstuck user command (network/usercommand.go
	// userCommandEscape): a five-minute recall cast to the nearest town
	// (death.go).
	userCommandEscape int32 = 52
	// scrollOfEscape is the Scroll of Escape's template id (usemeter.go).
	scrollOfEscape int32 = 736
	// storeStandSettle is how long an item cast waits behind a stand-up from
	// a private store (store.go).
	storeStandSettle = 3 * time.Second
	// visitTalkRange is how near an NPC the server lets the bot talk (visit.go).
	visitTalkRange = 150
	// pickupStand is how near an item the server picks it up without a walk
	// (loot.go).
	pickupStand = 30
)

// SameDest and Slop are the walker's tolerances the features share: how far a
// consumer's destination may move without a new route, and how far from a
// segment's end the server may stop and still count as that end.
const (
	SameDest = walkSameDest
	Slop     = walkSlop
)

// Reads is the event kinds Observe's switch reads, for the kernel's test that
// holds the lists to the declarations; Observe itself is a template entry,
// run on every kind (the talk click's expiry).
var Reads = []botclient.Event{
	botclient.MoveToLocation{},
	botclient.StopMove{},
	botclient.NpcHtmlMessage{},
	botclient.TeleportToLocation{},
	botclient.SystemMessage{},
	botclient.MagicSkillUse{},
	botclient.MagicSkillCanceled{},
}

// moveAction is one MoveBackwardToLocation from from to to.
func moveAction(to, from botclient.Point) botclient.Action {
	var a botclient.Action
	a.SetKind(botclient.ActMove)
	a.SetPayload(botwire.EncodeMoveBackwardToLocation(to, from))
	return a
}

// escapeAction asks for /unstuck.
func escapeAction() botclient.Action {
	var a botclient.Action
	a.SetKind(botclient.ActUserCommand)
	a.SetPayload(botwire.EncodeRequestUserCommand(userCommandEscape))
	return a
}

// useItemAction uses it.
func useItemAction(it botclient.Item) botclient.Action {
	var a botclient.Action
	a.SetKind(botclient.ActUseItem)
	a.SetPayload(botwire.EncodeUseItem(it.ObjectID))
	a.SetItem(it.TemplateID)
	return a
}

// stand is the toggle that stands the bot up, none without Hooks.Stand.
func (w *Walker) stand(now time.Time) botclient.Action {
	if w.hooks.Stand == nil {
		return botclient.Action{}
	}
	return w.hooks.Stand(now)
}

// karma and siege are the avoided areas of the hooks, nil when off.
func (w *Walker) karma(pos botclient.Point) func(x, y int) bool {
	if w.hooks.KarmaArea == nil {
		return nil
	}
	return w.hooks.KarmaArea(pos, w.dest)
}

func (w *Walker) siege(pos botclient.Point, now time.Time) func(x, y int) bool {
	if w.hooks.SiegeArea == nil {
		return nil
	}
	return w.hooks.SiegeArea(pos, w.dest, now)
}

// stoodAt is Hooks.StoodAt, the zero time when off.
func (w *Walker) stoodAt() time.Time {
	if w.hooks.StoodAt == nil {
		return time.Time{}
	}
	return w.hooks.StoodAt()
}

// BeginDecision starts a decision: the walk wake offers a time only after a
// decision called GoTo (the kernel calls it before the rules run).
func (w *Walker) BeginDecision() { w.asked = false }

// Sent is the walker's entry of the kernel's sent list: the walker's packet
// that went out at now, after the pacer and the writer took it. Every
// /unstuck counts against the shared breaker, the walker's or not; a segment
// or a talk click counts NavSegment, and a segment is metered before the
// walker takes it as the one in flight.
func (w *Walker) Sent(a botclient.Action, now time.Time) {
	kind := a.Kind()
	if kind == botclient.ActUserCommand {
		w.escape.Asked(now, a.Walk())
	}
	if kind == botclient.ActMove && a.Walk() || kind == botclient.ActTalk {
		w.metrics.NavSegment()
	}
	if kind == botclient.ActMove && a.Walk() {
		w.meterSegment(now)
	}
	w.sent(a, now)
}

// Escape is the one breaker of every /unstuck the bot sends: the walker's,
// the leader rule's and the death flow's.
func (w *Walker) Escape() *Breaker { return &w.escape }

// Dest is the destination of the walk asked for, the zero point for none.
func (w *Walker) Dest() botclient.Point { return w.dest }

// Purpose is what the walk is for.
func (w *Walker) Purpose() Purpose { return w.purpose }

// Status is where the walk stands after the last decision.
func (w *Walker) Status() Status { return w.status }

// Failed is "unreachable: <reason>" once the walk ended unreachable, else
// "": the status snapshot shows it.
func (w *Walker) Failed() string { return w.failed() }

// EndedAt is when a decision first saw the walk unreachable, zero for none.
func (w *Walker) EndedAt() time.Time { return w.endedAt }

// TalkFailed reports whether the server's blocked correction ended the last
// talk click's straight approach short of talking range.
func (w *Walker) TalkFailed() bool { return w.talkFailed }

// ClearTalkFailed ends the failed talk approach TalkFailed reports: the NPC
// visit that took the news plans a new stand point (errand's closeIn).
func (w *Walker) ClearTalkFailed() { w.talkFailed = false }

// Nav is the navigation the walker walks on, nil without.
func (w *Walker) Nav() *botclient.Nav { return w.nav }

// Plan is the walker's planner, sized for the bot by the last decision.
func (w *Walker) Plan() *nav.Planner { return &w.plan }

// Breath is one breath's swim in world units (what a straight click may swim).
func (w *Walker) Breath() float64 { return w.breath }

// Size sizes the walker's checks for the bot as it is now and returns it: the
// longest later step is the bot's speed times Emax, and the collision height
// its own. A feature calls it before the checks (LineOpen, SightOpen, ...)
// where the walker has not run since the bot changed.
func (w *Walker) Size() *Walker { return w.size() }

// EdgeCross is the first frame after now at which the walk of the arena
// opponent watched brings it within the swing margin of the arena edge, or out
// of the arena, as held tells for the frame's time; zero when it walks nowhere
// near. watched is the opponent the bot's attack intention reads (nil for none,
// pvp's edgeWatched), held its edge rule at a time (pvp's edgeHeld with the
// swing length). The margin is fixed while the edge distance shrinks, so a
// walk that starts outside it crosses it on the way: without this wake the stop
// would wait for the regular tick while the server keeps swinging on the
// intention. The walk ends by its motion's arrival, so the frames sampled are
// bounded by its length. The kernel's Brain.edge, run after the decision frame.
func EdgeCross(now time.Time, watched *botclient.Object, held func(t time.Time) bool) time.Time {
	if watched == nil || !watched.Moving(now) {
		return time.Time{}
	}
	frame := time.Second / botclient.FrameRate
	end := watched.Move().End().Add(frame)
	for t := now.Add(frame); !t.After(end); t = t.Add(frame) {
		if held(t) {
			return t
		}
	}
	return time.Time{}
}
