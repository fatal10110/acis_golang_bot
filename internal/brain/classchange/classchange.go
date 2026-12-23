package classchange

import (
	"bytes"
	"log/slog"
	"strconv"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// Action is botclient's, named here for the signatures.
type Action = botclient.Action

// The class master's commands (classmaster/command.go): the transfer to a class
// of the menu, and noblesse. The menus of the three transfers come from
// botclient.TransferTier.
const (
	changeClassCommand = "change_class"
	becomeNobleCommand = "become_noble"
)

// ErrandName is the errand's name, which the kernel's list takes
// (errandOrder), and the status shows.
const ErrandName = "classchange"

// Hooks are what the class change reads of the features above it (docs/new-brain.md
// section 5): set by the feature that owns it when the kernel wires that feature,
// read when called. A nil field is that feature off, and its comment gives the
// answer then.
type Hooks struct {
	// NobleDue reports whether the bot takes noblesse on its master visit
	// (olympiad's nobleDue, a fact): the Olympiad on, the bot a character, not
	// noble and not asked yet (NobleAsked). False.
	NobleDue func() bool
}

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Persona is the bot's persona: the masters, the reach and the retry wait
	// are read from its ClassChange policy when the rule runs.
	Persona *botclient.Persona
	// Build is the build fact (the kernel's built): its race's professions are
	// the classes the bot takes. nil is the zero build, which takes none.
	Build func() facts.Build
	// Visitor picks the master and takes the visit on to its page.
	Visitor  *errand.Visitor
	Recorder *errand.Recorder
	// Changed tells the kernel that the class changed at now: it emits
	// facts.ClassChanged, which the trainer takes. nil tells none.
	Changed func(now time.Time)
	Log     *slog.Logger
}

// ClassChange is the class master errand of one bot, owned by the brain's
// goroutine.
type ClassChange struct {
	d     Deps
	hooks Hooks
	v     errand.Visit
	// from is the class the visit started at: a UserInfo with another class
	// ends it changed, and ends the wait (retryAt) of a visit that changed
	// nothing at it.
	from int32
	// menu is set once the visit sent the tier's menu link, asked once set when
	// a bypass went out and its answer is still awaited.
	menu, asked bool
	// nobleAsked is set once become_noble went out (one per bot: the server
	// shows it noble from then on), nobling while its page is awaited.
	nobleAsked, nobling bool
	// retryAt is when the next visit may start after one that changed nothing
	// at class from.
	retryAt time.Time
}

// New is the class change of the bot d describes.
func New(d Deps) *ClassChange { return &ClassChange{d: d} }

// Hooks are the hooks the features above set: nil on a nil ClassChange, whose
// callers check.
func (c *ClassChange) Hooks() *Hooks {
	if c == nil {
		return nil
	}
	return &c.hooks
}

// on reports whether the errand can run.
func (c *ClassChange) on() bool { return c != nil && c.d.World != nil && c.d.Persona != nil }

// Active reports whether a visit to the master runs.
func (c *ClassChange) Active() bool { return c != nil && c.v.Active() }

// NobleAsked reports whether become_noble went out: one per bot, the server
// shows it noble from then on. Olympiad's NobleDue reads it.
func (c *ClassChange) NobleAsked() bool { return c != nil && c.nobleAsked }

// nobleDue is Hooks.NobleDue, false when off.
func (c *ClassChange) nobleDue() bool { return c.hooks.NobleDue != nil && c.hooks.NobleDue() }

// build is the build fact, the zero build without one.
func (c *ClassChange) build() facts.Build {
	if c.d.Build == nil {
		return facts.Build{}
	}
	return c.d.Build()
}

// giveUp records that the visit stopped at s, and why.
func (c *ClassChange) giveUp(s errand.Step, why errand.Reason) {
	c.d.Recorder.GiveUp(errand.Class, s, why)
}

// backOff ends the visit, changing nothing, and leaves the masters alone for d
// while the class stays from.
func (c *ClassChange) backOff(now time.Time, d time.Duration) {
	c.v, c.menu, c.asked, c.nobling, c.retryAt = errand.Visit{}, false, false, false, now.Add(d)
}

// Sent records a packet of the visit that went out at now (the sent hook
// classSent): a bypass to the master awaits its answer, and become_noble's
// notes the noblesse asked.
func (c *ClassChange) Sent(a Action, now time.Time) {
	if !c.on() || !c.v.Active() {
		return
	}
	if a.Kind() == botclient.ActBypass && a.Object() != 0 && a.Object() == c.v.Obj() {
		c.asked = true
		if bytes.Equal(a.Payload(), botwire.EncodeRequestBypassToServer(errand.NPCBypass(c.v.Obj(), becomeNobleCommand))) {
			c.nobleAsked, c.nobling = true, true
		}
	}
	c.v.Sent(a, now)
}

// Rule is rule "classchange", an errand (D15): with the build's next
// profession due at the bot's level, the bot walks to a class master, talks to
// it, follows the page's link to the tier's menu and the menu's change_class
// link to the build's profession. A bypass unanswered within errand.ReplyWait, a
// page with neither link, or a master not found ends the visit for RetryAfter.
// Bypasses pass the bypass gate; legs and clicks the frame pacer, a visit
// spending at most the visit clicks.
func (c *ClassChange) Rule(now time.Time) (Action, bool) {
	if !c.on() {
		return Action{}, false
	}
	w, p := c.d.World, &c.d.Persona.ClassChange
	if c.v.Active() && w.Self.ClassID != c.from {
		c.changed(now)
	}
	if w.Self.InCombat || (!c.v.Active() && !c.start(now)) {
		return Action{}, false
	}
	v := &c.v
	if c.asked {
		if v.Waiting(now) {
			return Action{}, true
		}
		// Unanswered: the server refused the transfer in silence.
		c.giveUp(errand.StepLink, errand.ReasonUnanswered)
		c.backOff(now, p.RetryAfter)
		return Action{}, false
	}
	if v.Opened() {
		if cmd, ok := c.link(); ok {
			return errand.BypassTo(v.Obj(), cmd), true
		}
		c.giveUp(errand.StepPage, errand.ReasonNoLink)
		c.backOff(now, p.RetryAfter)
		return Action{}, false
	}
	a, ok := c.d.Visitor.Approach(v, now)
	if !ok {
		c.giveUp(errand.StepTalk, v.Why())
		c.backOff(now, p.RetryAfter)
		return Action{}, false
	}
	return a, true
}

// link is the link of the master's last page the visit follows: the become_noble
// link of a bot whose noblesse is due, else the change_class link of the
// build's profession on the menu, else the tier's menu link once. A page with
// none offers the bot nothing.
func (c *ClassChange) link() (string, bool) {
	w := c.d.World
	obj := c.v.Obj()
	if cmd := errand.NPCBypass(obj, becomeNobleCommand); c.nobleDue() && w.Dialog.Has(cmd) {
		return cmd, true
	}
	want := c.build().Race.Professions[w.Self.ClassID]
	if cmd := errand.NPCBypass(obj, changeClassCommand+" "+strconv.Itoa(int(want))); w.Dialog.Has(cmd) {
		return cmd, true
	}
	if _, tier := botclient.TransferTier(w.Self.ClassID); !c.menu {
		if cmd := errand.NPCBypass(obj, tier); w.Dialog.Has(cmd) {
			c.menu = true
			return cmd, true
		}
	}
	return "", false
}

// changed ends the visit of a bot whose class changed and tells the kernel,
// which makes a trainer visit due at once: the new class learns its own skills
// there, even at the level the last visit was at.
func (c *ClassChange) changed(now time.Time) {
	c.v, c.menu, c.asked = errand.Visit{}, false, false
	if c.d.Changed != nil {
		c.d.Changed(now)
	}
}

// start starts a visit when the build's next profession is due at the bot's
// level, or noblesse is (NobleDue), at a master nearby (Visitor.Pick), reporting
// whether it did. The wait after a visit that changed nothing holds only at the
// class it was taken at: a new class (the GM's //set class, which hides the
// world for the server's adminRespawnDelay and so fails a visit then running,
// #883) has its own links on the master's pages.
func (c *ClassChange) start(now time.Time) bool {
	s, p := &c.d.World.Self, &c.d.Persona.ClassChange
	if now.Before(c.retryAt) && s.ClassID == c.from || !c.professionDue() && !c.nobleDue() {
		return false
	}
	best, ok := c.d.Visitor.Pick(p.Masters, p.Reach, now)
	if !ok {
		return false
	}
	c.v, c.from, c.menu, c.asked = best, s.ClassID, false, false
	return true
}

// professionDue reports whether the build's next profession is due at the bot's
// level.
func (c *ClassChange) professionDue() bool {
	s := &c.d.World.Self
	if c.build().Race.Professions[s.ClassID] == 0 {
		return false
	}
	level, _ := botclient.TransferTier(s.ClassID)
	return s.Level >= level
}

// Page moves the visit on with the master's page (the handler classPage). The
// page answering become_noble has no link (classmaster/dialog.go NoblePage,
// 50000-6.htm): a visit with a profession due talks to the master again for its
// main page, else it is over.
func (c *ClassChange) Page(ev botclient.NpcHtmlMessage, _ time.Time) {
	if !c.on() || !c.v.Active() || !c.v.Page(ev) {
		return
	}
	c.asked = false
	if c.nobling {
		c.nobling = false
		if c.professionDue() {
			c.v.Reopen(false)
		} else {
			c.v, c.menu = errand.Visit{}, false
		}
	}
}
