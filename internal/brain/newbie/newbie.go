package newbie

import (
	"log/slog"
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Action is botclient's, named here for the signatures.
type Action = botclient.Action

// supportMagicBypass is the Newbie Guide page's link that asks for the newbie
// buffs (data/html/script/feature/NewbieHelper/30598.htm; the NewbieHelper
// script's SupportMagic event). It is no npc_<object id>_ bypass: it goes out
// with the guide as its object.
const supportMagicBypass = "Quest NewbieHelper SupportMagic"

// ErrandName is the errand's name, which the kernel's list takes
// (errandOrder).
const ErrandName = "newbie"

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Persona is the bot's persona: the window and the guides are read from
	// its Newbie policy when the rule runs.
	Persona *botclient.Persona
	// Cfg holds the travel map the spawns of the guides are read from (nil:
	// no guide is walked to out of sight).
	Cfg *botclient.BrainConfig
	// Visitor takes the visit on to the guide's page. Its Following and Party
	// stay unset: they gate Pick, which this package does not call.
	Visitor  *errand.Visitor
	Recorder *errand.Recorder
	Log      *slog.Logger
}

// Newbie is the Newbie Guide errand of one bot, owned by the brain's goroutine.
type Newbie struct {
	d Deps
	v errand.Visit
	// doneLevel is the level the bot last asked at, 0 before it asked.
	doneLevel int32
	// shunned are the guides, by template id, that buffed the bot nothing,
	// until a time.
	shunned kit.Holds[int32]
}

// New is the Newbie Guide errand of the bot d describes.
func New(d Deps) *Newbie {
	return &Newbie{d: d, shunned: make(kit.Holds[int32])}
}

// on reports whether the errand can run.
func (n *Newbie) on() bool { return n != nil && n.d.World != nil && n.d.Persona != nil }

// Active reports whether a visit to a guide runs.
func (n *Newbie) Active() bool { return n != nil && n.v.Active() }

// shun ends the visit and leaves its guide alone for errand.ShunFor.
func (n *Newbie) shun(now time.Time) {
	n.shunned.Set(n.v.NPCID(), now.Add(errand.ShunFor))
	n.v = errand.Visit{}
}

// giveUp records that the visit stopped at s, and why.
func (n *Newbie) giveUp(s errand.Step, why errand.Reason) {
	n.d.Recorder.GiveUp(errand.Newbie, s, why)
}

// Sent records a packet of the visit that went out at now (the sent hook
// newbieSent): the buff link ends the visit for the level the bot has at the
// send, every other click or bypass moves the visit's wait on.
func (n *Newbie) Sent(a Action, now time.Time) {
	if !n.on() || !n.v.Active() {
		return
	}
	if a.Kind() == botclient.ActBypass && a.Object() != 0 && a.Object() == n.v.Obj() {
		n.doneLevel, n.v = n.d.World.Self.Level, errand.Visit{}
		return
	}
	n.v.Sent(a, now)
}

// Page moves the visit on with the guide's page (the handler newbiePage).
func (n *Newbie) Page(ev botclient.NpcHtmlMessage, _ time.Time) {
	if n.Active() {
		n.v.Page(ev)
	}
}

// Rule is rule "newbie", a town errand: once per level in the persona's
// window, the bot walks to a Newbie Guide, talks to it and sends its buff
// link; the server casts the buffs. A guide whose page has no buff link, or
// that is not at its spawn or that no route reaches, is shunned. The bypass
// passes the bypass gate; legs and clicks the frame pacer, a visit spending at
// most the visit clicks.
func (n *Newbie) Rule(now time.Time) (Action, bool) {
	if !n.on() {
		return Action{}, false
	}
	w := n.d.World
	if w.Self.InCombat || (!n.v.Active() && !n.start(now)) {
		return Action{}, false
	}
	v := &n.v
	if v.Opened() {
		if w.Dialog.Has(supportMagicBypass) {
			return errand.BypassTo(v.Obj(), supportMagicBypass), true
		}
		// The guide's page has no buff link.
		n.giveUp(errand.StepPage, errand.ReasonNoLink)
		n.shun(now)
		return Action{}, false
	}
	a, ok := n.d.Visitor.Approach(v, now)
	if !ok {
		n.giveUp(errand.StepTalk, v.Why())
		n.shun(now)
		return Action{}, false
	}
	return a, true
}

// start starts a visit when one is due: at the nearest guide in sight, else at
// the nearest guide spawn within Reach, reporting whether it did. A guide in
// sight beats a spawn whichever is nearer, and a guide is left alone while it
// is shunned.
func (n *Newbie) start(now time.Time) bool {
	w, p := n.d.World, &n.d.Persona.Newbie
	s := &w.Self
	if p.MaxLevel == 0 || s.Level < p.MinLevel || s.Level > p.MaxLevel || s.Level == n.doneLevel {
		return false
	}
	from := s.Position(now)
	var best errand.Visit
	var bestObj int32
	bestDist := int64(math.MaxInt64)
	for _, npcID := range p.Guides {
		if n.shunned.Held(npcID, now) {
			continue
		}
		if id := view.NearestNPC(w, npcID, from, now); id != 0 {
			at := w.Objects[id].Position(now)
			if d := horizontal2(from, at); d < bestDist || bestObj == 0 {
				best, bestObj, bestDist = errand.NewVisit(npcID, at), id, d
			}
			continue
		}
		if n.d.Cfg == nil || n.d.Cfg.Travel == nil || bestObj != 0 {
			continue
		}
		reach := int64(p.Reach) * int64(p.Reach)
		for _, at := range n.d.Cfg.Travel.Spawns()[npcID] {
			if d := horizontal2(from, at); d <= reach && d < bestDist {
				best, bestDist = errand.NewVisit(npcID, at), d
			}
		}
	}
	if !best.Active() {
		return false
	}
	// The visit finds its guide in sight by the guide's own position at the
	// first approach (errand.Visitor.Approach), the same object as bestObj.
	n.v = best
	return true
}

// horizontal2 is the squared horizontal distance between a and b.
func horizontal2(a, b botclient.Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}
