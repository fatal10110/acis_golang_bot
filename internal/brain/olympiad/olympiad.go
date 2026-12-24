package olympiad

import (
	"bytes"
	"log/slog"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/classchange"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Action is botclient's, named here for the signatures.
type Action = botclient.Action

// The Olympiad's system messages (serverpackets/olympiad_match.go,
// systemmessage_olympiad.go; network/olympiad_manager.go registerOlympiad,
// sendUnregisterResult), copies of botclient's (pvp_olympiad.go). S1 is a number
// for 1492, 1495 and 1499, a name for 1497; 1657 and 1658 carry a name, then the
// points.
const (
	msgStadiumInS1Seconds  = 1492
	msgOpponentEndedGame   = 1493
	msgOpponentUnfit       = 1494
	msgGameStarted         = 1496
	msgS1WonTheGame        = 1497
	msgGameEndedInTie      = 1498
	msgS1GainedS2Points    = 1657
	msgS1LostS2Points      = 1658
	msgRegisteredClassed   = 1503
	msgRegisteredNoClass   = 1504
	msgUnregistered        = 1505
	msgNotOnWaitingList    = 1506
	msgOlympiadNotRunning  = 1651
	msgAlreadyOnClassList  = 1689
	msgAlreadyOnNoClass    = 1690
	msgOlympiadNoblesse    = 1674
	msgCantJoinOnSubclass  = 1500
	msgOnlyNoblesJoin      = 1501
	msgAlreadyInEventList  = 1502
	msgInventoryTooFull    = 1691
	msgCantJoinCursed      = 1750
	msgRequestCannotBeMade = 1803
)

// The Olympiad's figures, copies of botclient's (pvp_olympiad.go).
const (
	// callLimit bounds the call to a stadium (1492) without the stadium's
	// ExOlympiadMode: the teleport comes about 30 s after the first 1492
	// (olympiad/stadium.go arenaCountdown), and a match cancelled before it
	// (1493, 1494) sends none.
	callLimit = 2 * time.Minute
	// matchLimit bounds a match from its call to ExOlympiadMatchEnd: about 30 s
	// to the teleport, 61 s of wait, the fight (OlyBattle, 6 min on the owner's
	// server) and 40 s to the town.
	matchLimit = 15 * time.Minute
	// links bounds the links one manager visit follows to the registration
	// (noble_main, Chat 10, Chat 12, OlympiadNoble 5).
	links = 4
)

// The manager's commands (data/html/olympiad): the registration for classed games
// on noble_12.htm, reached from noble_main.htm by Chat 10 and Chat 12, and the
// unregistration on noble_main.htm (folk_olympiad.go olympiadNobleCommand;
// olympiad_manager.go olympiadNobleBypass). The bot never sends choice 4
// (non-classed, the larger draw), 10 (points for passes) or anything at a
// Monument of Heroes.
const (
	register   = "OlympiadNoble 5"
	unregister = "OlympiadNoble 1"
)

// registerPath is the manager's links to the registration, the registration
// first: on each page the visit follows the first it has.
var registerPath = []string{register, "Chat 12", "Chat 10"}

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Persona is the bot's persona: the mode (PvP.Olympiad) and the policy
	// (Olympiad), read when a rule runs.
	Persona *botclient.Persona
	// Visitor picks the manager and takes the visit on to its page.
	Visitor  *errand.Visitor
	Recorder *errand.Recorder
	// Combat plays the fight and Pvp's reaction time answers an event; ClassChange
	// is whom noblesse is asked of (NobleAsked); Shots is told of the shots the
	// stadium's strip turned off. Each nil is that feature off: no fight, no
	// reaction, noblesse not asked yet, no shot to mark.
	Combat      *combat.Combat
	Pvp         *pvp.Pvp
	ClassChange *classchange.ClassChange
	Shots       *shots.Shots
	// Stand is the brain's one sit/stand toggle, nil for none.
	Stand *kit.SitStand
	Log   *slog.Logger
}

// match is the bot's Olympiad match, from the call to a stadium to
// ExOlympiadMatchEnd. The zero match is none.
type match struct {
	// called is when the first 1492 (or the stadium's ExOlympiadMode) came.
	called time.Time
	// side is the bot's side from ExOlympiadMode, 0 before the stadium.
	side uint8
	// started is set from 1496 to the result (1497, 1498) or the release
	// (ExOlympiadMode none): the fight.
	started bool
	// foe is the drawn opponent, by its ExOlympiadUserInfo.
	foe int32
}

// Olympiad is the Olympiad of one bot, owned by the brain's goroutine
// (docs/pvp/olympiad.md).
type Olympiad struct {
	d     Deps
	match match
	// day is the server day tries and stopped count for.
	day   string
	tries int
	// stopped is set by a refusal: no registration again that day.
	stopped bool
	// v is the visit to a manager, links the links it followed.
	v     errand.Visit
	links int
	// asked is the OlympiadNoble command whose answer is awaited, "" for none.
	asked string
	// registered is when the server put the bot on its waiting list, zero while
	// it is not on it.
	registered time.Time
	// retryAt is when a visit that found no manager may start again.
	retryAt time.Time
	// refusedLogged is set once the third-profession refusal was logged.
	refusedLogged bool
}

// New is the Olympiad of the bot d describes.
func New(d Deps) *Olympiad { return &Olympiad{d: d} }

// on reports whether the value holds what a rule reads: a world and a persona.
func (o *Olympiad) on() bool { return o != nil && o.d.World != nil && o.d.Persona != nil }

// info logs a line of the Olympiad, none without a log.
func (o *Olympiad) info(msg string, args ...any) {
	if o.d.Log != nil {
		o.d.Log.Info(msg, args...)
	}
}

// giveUp records that the visit stopped at s, and why.
func (o *Olympiad) giveUp(s errand.Step, why errand.Reason) {
	o.d.Recorder.GiveUp(errand.Olympiad, s, why)
}

// endVisit drops the visit and the command awaited.
func (o *Olympiad) endVisit() { o.asked, o.v, o.links = "", errand.Visit{}, 0 }

// playing reports whether the bot plays Olympiad: the mode on, and below its third
// profession unless OlympiadPolicy.ThirdClass lets it.
func (o *Olympiad) playing() bool {
	if !o.on() || !o.d.Persona.PvP.Olympiad {
		return false
	}
	if botclient.ClassTier(o.d.World.Self.ClassID) >= 3 && !o.d.Persona.Olympiad.ThirdClass {
		if !o.refusedLogged {
			o.refusedLogged = true
			o.info("olympiad refused: a third-profession bot (#729)", "class", o.d.World.Self.ClassID)
		}
		return false
	}
	return true
}

// NobleDue is classchange's Hooks.NobleDue: whether the bot takes noblesse on its
// class master visit: Olympiad on, not noble, and not asked yet this run (one
// become_noble per bot: the server's UserInfo shows it noble from then on). Off:
// no.
func (o *Olympiad) NobleDue() bool {
	if !o.on() {
		return false
	}
	s := &o.d.World.Self
	return s.ObjectID != 0 && !s.Noble && !o.d.ClassChange.NobleAsked() && o.playing()
}

// current is the bot's match at now, dropped once stale: a call with no stadium
// past callLimit, a match past matchLimit.
func (o *Olympiad) current(now time.Time) *match {
	m := &o.match
	if !m.called.IsZero() {
		age := now.Sub(m.called)
		if m.side == 0 && age > callLimit || age > matchLimit {
			*m = match{}
		}
	}
	return m
}

// InOlympiad reports whether the bot is in an Olympiad match at now, from the call
// to a stadium to ExOlympiadMatchEnd (combat's and pvp's Hooks.InOlympiad). Off:
// no.
func (o *Olympiad) InOlympiad(now time.Time) bool {
	return o != nil && !o.current(now).called.IsZero()
}

// OlympiadFoe is the drawn opponent the bot may attack at now (MayFight rule 0), 0
// outside the fight: the server refuses an attack on a competitor before 1496
// (attackable/playable.go PlayableRefuses) and needs no force between the two of
// a started match (character_social.go SameActiveOlympiadMatch). It is combat's
// and pvp's Hooks.OlympiadFoe. Off: none.
func (o *Olympiad) OlympiadFoe(now time.Time) int32 {
	if o == nil {
		return 0
	}
	m := o.current(now)
	if !m.started || m.side == 0 {
		return 0
	}
	return m.foe
}

// Wake keeps the Olympiad state with ev, received at now, and reports when the
// PvP reaction to it is due: the source pvp's world model takes (AddWake). Off:
// zero.
func (o *Olympiad) Wake(ev botclient.Event, now time.Time) time.Time {
	if !o.on() {
		return time.Time{}
	}
	m := o.current(now)
	switch e := ev.(type) {
	case botclient.SystemMessage:
		return o.message(e, now)
	case botclient.ExOlympiadMode:
		switch e.Mode {
		case botwire.OlympiadModeSide1, botwire.OlympiadModeSide2:
			if m.called.IsZero() {
				m.called = now
			}
			m.side = e.Mode
			o.drawn()
		case botwire.OlympiadModeNone:
			m.started, m.foe = false, 0
		default:
			return time.Time{}
		}
		return o.d.Pvp.React(now)
	case botclient.ExOlympiadUserInfo:
		if m.side != 0 && e.ObjectID != o.d.World.Self.ObjectID {
			m.foe = e.ObjectID
		}
	case botclient.ExOlympiadMatchEnd:
		if !m.called.IsZero() {
			*m = match{}
			return o.d.Pvp.React(now)
		}
	case botclient.ExAutoSoulShot:
		// The stadium's strip turned the bot's automatic shots off
		// (network/olympiad_match.go stripCompetitor): rule "shots" turns them on
		// again, as after its own toggle.
		if !e.Enabled && m.side != 0 {
			o.d.Shots.Disabled(e.TemplateID)
		}
	}
	return time.Time{}
}

// message moves the match and the registration on with system message e.
func (o *Olympiad) message(e botclient.SystemMessage, now time.Time) time.Time {
	m := o.current(now)
	switch e.ID {
	case msgStadiumInS1Seconds:
		if m.called.IsZero() {
			m.called = now
			o.drawn()
			o.info("olympiad: called to a stadium", "in", e.Number)
		}
		return o.d.Pvp.React(now)
	case msgOpponentEndedGame, msgOpponentUnfit:
		if m.side == 0 {
			*m = match{}
		}
	case msgGameStarted:
		if m.side != 0 {
			m.started = true
			return o.d.Pvp.React(now)
		}
	case msgS1WonTheGame, msgGameEndedInTie:
		m.started, m.foe = false, 0
	case msgS1GainedS2Points, msgS1LostS2Points:
		o.info("olympiad: match over", "won", e.ID == msgS1GainedS2Points, "points", e.Number)
	}
	if o.asked != "" {
		o.answer(e.ID, now)
	}
	return time.Time{}
}

// drawn ends the registration of a bot drawn for a match: the server took it off
// its waiting list.
func (o *Olympiad) drawn() {
	o.registered = time.Time{}
	o.endVisit()
}

// answer takes system message id as the answer to the awaited OlympiadNoble
// command. A refusal stops the registrations for the day; it is logged with its
// message id. Unregistered, the bot farms for OlympiadPolicy.Wait before its next
// try.
func (o *Olympiad) answer(id int32, now time.Time) {
	switch o.asked {
	case register:
		switch id {
		case msgRegisteredClassed, msgRegisteredNoClass, msgAlreadyOnClassList, msgAlreadyOnNoClass:
			o.registered = now
			o.info("olympiad: registered", "msg", id)
		case msgOlympiadNotRunning, msgRequestCannotBeMade, msgOnlyNoblesJoin, msgCantJoinOnSubclass,
			msgCantJoinCursed, msgInventoryTooFull, msgAlreadyInEventList:
			o.stopped = true
			o.info("olympiad: registration refused", "msg", id)
			o.giveUp(errand.StepLink, errand.ReasonRefused)
		default:
			return
		}
	case unregister:
		switch id {
		case msgUnregistered, msgNotOnWaitingList:
		case msgOlympiadNotRunning, msgOlympiadNoblesse:
			o.info("olympiad: unregistration refused", "msg", id)
			o.giveUp(errand.StepLink, errand.ReasonRefused)
		default:
			return
		}
		// Off the list it farms a Wait before its next try.
		o.registered, o.retryAt = time.Time{}, now.Add(o.d.Persona.Olympiad.Wait)
	}
	o.endVisit()
}

// Page moves the manager visit on with page ev (the handler olympiadPage). A page
// answering an OlympiadNoble command is a refusal (noble_cant_*.htm, or
// noble_nopoints1.htm for a bot with no points left): no registration again that
// day. Off: nothing.
func (o *Olympiad) Page(ev botclient.NpcHtmlMessage, now time.Time) {
	if !o.on() || !o.v.Active() || !o.v.Page(ev) || o.asked == "" {
		return
	}
	if o.asked == register {
		o.stopped = true
		o.info("olympiad: registration refused by a page")
	} else {
		o.registered = time.Time{}
	}
	o.giveUp(errand.StepLink, errand.ReasonRefused)
	o.endVisit()
}

// Sent records a packet of the manager visit that went out at now (the sent hook
// olympiadSent): an OlympiadNoble command awaits its answer, a registration
// counts a try. Off: nothing.
func (o *Olympiad) Sent(a Action, now time.Time) {
	if !o.on() || !o.v.Active() {
		return
	}
	if a.Kind() == botclient.ActBypass && a.Object() != 0 && a.Object() == o.v.Obj() {
		for _, cmd := range []string{register, unregister} {
			if bytes.Equal(a.Payload(), botwire.EncodeRequestBypassToServer(errand.NPCBypass(o.v.Obj(), cmd))) {
				o.asked = cmd
				if cmd == register {
					o.tries++
				}
			}
		}
		o.links++
	}
	o.v.Sent(a, now)
}

// mayRegister reports whether the bot registers at now: inside the window and
// OlympiadPolicy's closing before its end, under its daily tries and not stopped
// that day, and passing every check the server makes (registration.go Register,
// folk_olympiad.go olympiadNobleCommand) the bot can see itself: a noble of a
// third profession on its base class, not overweight (the third weight band, or
// its inventory 80 % full), alive, and in no party (the stadium's strip takes it
// out of its party).
func (o *Olympiad) mayRegister(now time.Time) bool {
	p, s := &o.d.Persona.Olympiad, &o.d.World.Self
	if o.stopped || o.tries >= p.Tries || now.Before(o.retryAt) || !p.Open(now) {
		return false
	}
	full := s.InvLimit > 0 && 5*int32(len(o.d.World.Inventory.Items)) >= 4*s.InvLimit
	return s.Noble && botclient.ClassTier(s.ClassID) >= 3 && s.ClassID == s.BaseClass && !s.Dead &&
		!o.d.World.Party.In() && view.WeightBand(s.Load, s.MaxLoad) <= view.SlowBand && !full
}

// waiting reports whether the bot waits on the waiting list at now, short of
// OlympiadPolicy.Wait.
func (o *Olympiad) waiting(now time.Time) bool {
	r := o.registered
	return !r.IsZero() && now.Sub(r) < o.d.Persona.Olympiad.Wait
}

// toggle is the sit/stand toggle of the kernel, nothing without one.
func (o *Olympiad) toggle(now time.Time) Action {
	if o.d.Stand == nil {
		return Action{}
	}
	return o.d.Stand.Action(now)
}

// Rule is rule "olympiad", MayFight rule 0's fight (docs/pvp/olympiad.md "In the
// match"): from 1496 to the result the bot fights its drawn opponent with its PvP
// order, plain Action and casts, holding every rule below it: no break-off and no
// flee (leaving the stadium forfeits). Before the fight it leaves the decision to
// the rules below until "olympiad wait". Off: no match.
func (o *Olympiad) Rule(now time.Time) (Action, bool) {
	if !o.on() {
		return Action{}, false
	}
	id := o.OlympiadFoe(now)
	switch {
	case id == 0:
		return Action{}, false
	case !o.d.Combat.MayFight(id, now):
		return Action{}, true
	case o.d.World.Self.Sitting:
		return o.toggle(now), true
	}
	return o.d.Combat.Fight(id, now), true
}

// WaitRule is rule "olympiad wait": it holds every rule after the rest and buff
// rules while the bot is in a match (its wait in the stadium: rebuffed, its shots
// on again, no walk out) and while it waits on the waiting list in town for
// OlympiadPolicy.Wait: no farming, no trip out of the town, no dungeon, which
// would forfeit a draw. Off: no match.
func (o *Olympiad) WaitRule(now time.Time) (Action, bool) {
	if !o.on() {
		return Action{}, false
	}
	return Action{}, o.InOlympiad(now) || o.playing() && o.waiting(now)
}

// EntryRule is rule "olympiad entry", a rule 9 errand (docs/pvp/olympiad.md
// "Registering"): with registration open and every check passed (mayRegister) the
// bot walks to an Olympiad manager, talks to it, follows the page's links to the
// registration for classed games and registers once; OlympiadPolicy.Wait later it
// goes back and unregisters (OlympiadNoble 1). The answer is a system message; a
// refusal, a refusal page, a page without the link or no answer within
// errand.ReplyWait stops the registrations for the day. Bypasses pass the bypass
// gate (gateBypass), at most OlympiadPolicy.Tries registrations and as many
// unregistrations a day; legs and clicks the frame pacer, a visit spending at most
// the visit clicks. Off: no match.
func (o *Olympiad) EntryRule(now time.Time) (Action, bool) {
	if !o.on() || o.d.Visitor == nil {
		return Action{}, false
	}
	p := &o.d.Persona.Olympiad
	if !o.playing() || o.InOlympiad(now) || o.d.World.Self.InCombat {
		return Action{}, false
	}
	if day := p.Day(now); day != o.day {
		o.day, o.tries, o.stopped = day, 0, false
	}
	v := &o.v
	if o.asked != "" {
		if v.Waiting(now) {
			return Action{}, true
		}
		// Unanswered: the server refused in silence.
		o.info("olympiad: no answer", "command", o.asked)
		o.giveUp(errand.StepLink, errand.ReasonUnanswered)
		if o.asked == register {
			o.stopped = true
		} else {
			o.registered = time.Time{}
		}
		o.endVisit()
		return Action{}, false
	}
	path := registerPath
	switch {
	case !o.registered.IsZero():
		if o.waiting(now) {
			return Action{}, false
		}
		path = []string{unregister}
	case !o.mayRegister(now):
		o.v, o.links = errand.Visit{}, 0
		return Action{}, false
	}
	if !v.Active() {
		best, ok := o.d.Visitor.Pick(p.Managers, p.Reach, now)
		if !ok {
			o.retryAt = now.Add(errand.ShunFor)
			return Action{}, false
		}
		o.v, o.links = best, 0
	}
	if v.Opened() {
		for _, cmd := range path {
			if link := errand.NPCBypass(v.Obj(), cmd); o.links < links && o.d.World.Dialog.Has(link) {
				return errand.BypassTo(v.Obj(), link), true
			}
		}
		// A page offering neither: the manager takes nothing from the bot.
		o.info("olympiad: the manager's page has no link", "want", path[0])
		o.giveUp(errand.StepPage, errand.ReasonNoLink)
		if o.registered.IsZero() {
			o.stopped = true
		}
		o.registered, o.v, o.links = time.Time{}, errand.Visit{}, 0
		return Action{}, false
	}
	a, ok := o.d.Visitor.Approach(v, now)
	if !ok {
		o.giveUp(errand.StepTalk, v.Why())
		o.v, o.links, o.retryAt = errand.Visit{}, 0, now.Add(errand.ShunFor)
		return Action{}, false
	}
	return a, true
}
