// Package brain is the kernel of the new brain (docs/new-brain.md sections 1,
// 3 and 4; docs/composition.md NB1 to NB5 and NB9): the loop, the end of a
// session, the list of features a persona names, and the seams the event
// lists, the rule table and the send list hang on.
//
// One goroutine owns the brain: Run is that goroutine, started by the session,
// and the kernel starts no other. The world model, the facts, the record and
// every feature's value are read and written on it only. The clock and the
// sender come from the constructor; every frame goes out through the kernel's
// one send, which states its bound: the present pacer (botclient.Pacer, NB9).
//
// Nothing here is imported from the present brain's replaced files: the
// package reaches botclient only through its exported surface.
package brain

import (
	"cmp"
	"errors"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
)

// The timing defaults and fixed waits of the present brain
// (internal/botclient/brain.go, "Brain timing defaults and fixed waits"),
// which are unexported there: the same numbers, so the same arms give the same
// results. A test pins them.
const (
	defaultTick          = time.Second
	defaultTickJitter    = 500 * time.Millisecond
	defaultReactMin      = 300 * time.Millisecond
	defaultReactMax      = 1200 * time.Millisecond
	defaultPvPReactMin   = 200 * time.Millisecond
	defaultPvPReactMax   = 600 * time.Millisecond
	defaultLogoutTimeout = 15 * time.Second
	// logoutRetry is how long a bot whose Logout was refused (in combat)
	// plays on before it asks again.
	logoutRetry = 10 * time.Second
	// landingTimeout bounds the wait for the landing an Appearing asks: the
	// server answers it on the player's queue at once, so a landing not shown
	// by then is not coming and the bot decides without it.
	landingTimeout = 5 * time.Second
	// verdictQueue is how many database verdicts on the bot's commands may
	// wait for the loop; one past it is dropped.
	verdictQueue = 4
)

var (
	// errLoggedOut ends the loop after the LeaveWorld a Logout asked for: Run
	// returns nil for it. It is the kernel's own, as the present brain's is.
	errLoggedOut = errors.New("logged out")

	// ErrNoCommands answers a panel command mailed to a brain that has no
	// feature to carry it out (the orders feature is off or not written yet),
	// so the panel never waits on an answer that cannot come.
	ErrNoCommands = errors.New("the bot's brain carries out no panel commands")
)

// handler is one entry of an event list: it reads the event, the world and
// the facts, and writes the record. The features supply them; the kernel
// runs them in the lists' order on the brain's goroutine.
type handler func(ev botclient.Event, now time.Time)

// wakeSource is a deadline of a feature that pulls the next decision earlier
// and that a decision spends: the alarms of the assist, the defence, the
// follow and the chat, the whisper's reply, the walk's wake. due says when and
// whether it is armed, spend disarms it once its time has come.
type wakeSource struct {
	// name is the deadline's name in the late-wakeup line.
	name  string
	due   func() (time.Time, bool)
	spend func(now time.Time)
}

// alarm is the wake source of a kit alarm.
func alarm(a *kit.Alarm) wakeSource { return wakeSource{name: "alarm", due: a.Due, spend: a.Spend} }

// logoutState is the kernel's logout: the fact inspect reads, and the steps
// of the Logout the kernel sends for it.
type logoutState struct {
	facts.Logout
	// refused is set when the server answered the pending Logout with an
	// ActionFailed.
	refused bool
	// deadline is when the pending Logout's wait ends.
	deadline time.Time
	// retryAt is when the next Logout may go out.
	retryAt time.Time
	// giveUpAt, when set, ends the loop with ErrLogoutTimeout
	// (BrainConfig.LogoutLimit).
	giveUpAt time.Time
}

// Brain is one session's brain. Run plays it; New builds it.
type Brain struct {
	world *botclient.World
	queue *botclient.Events
	out   botclient.Sender
	clock botclient.Clock
	rng   *rand.Rand
	cfg   botclient.BrainConfig
	log   *slog.Logger

	metrics *botmetrics.Bot
	// pace is the present pacer's bucket and gates, the bound of every frame
	// the kernel sends.
	pace botclient.Pacer

	// mailbox is the bot's panel mailbox, nil with no link: a nil channel is
	// never ready.
	mailbox <-chan botclient.Mail
	// verdicts takes the authority's answers to the bot's commands; the
	// orders feature hands the channel to the authority's checks.
	verdicts chan botclient.Verdict

	logout logoutState
	// nextTick, reactAt and landingUntil time the decisions: the regular
	// tick, the reaction to an event (zero for none), and the landing an
	// Appearing asked, which holds the next decision until it shows or
	// times out.
	nextTick, reactAt, landingUntil time.Time
	// appearing is set once a loading-screen teleport asked an Appearing the
	// brain has not sent yet; appearedAt is when the last one went out (the
	// server shows the bot to those around it only then).
	appearing  bool
	appearedAt time.Time
	// decided is the rule of the last wake's decision, "" when it made none.
	decided string
	// lag is what Run keeps to tell how late a timed wakeup ran (lateness).
	lag lateness
	// swimTimes is how long the swim searches since its last call waited for
	// the process's gate and ran under it, nil with no walk.
	swimTimes func() (wait, search time.Duration)
	// deciding is set while a decision's own frame goes out.
	deciding bool

	// build is the cache of the bot's build the kernel publishes as a fact
	// once per decision and event; built is what it published last.
	build   kit.BuildCache
	built   facts.Build
	builtOK bool

	// errands are the errands the features hold, in errandOrder (errands.go);
	// the errand fact is computed from them when read.
	errands []errand.Errand
	// visitors are the NPC approaches the errand features built (visitor in
	// feature_party.go): the party sets its answers on each once it is wired.
	visitors []*errand.Visitor

	// rec is the record of the event being handled; the kernel resets it for
	// each event.
	rec facts.Record

	// rules and sends are what the features supplied for the rule file and
	// the send file (rules.go, send.go); the constructor links them into
	// decide, stops and sentHooks after the features wired.
	rules ruleTable
	sends sendTable
	// parts are the values the feature entries built, by place (features.go).
	parts featureValues

	// The lists below are what the features wire (features.go) and the
	// kernel runs; each is empty when no feature supplies an entry, and
	// nothing else of a feature that is off is in them.

	// lists are the handlers the features registered and the event lists the
	// kernel resolved from them (events.go); listEvents installs before and
	// after from them.
	lists eventLists
	// before and after give the event lists of an event around World.Apply
	// (docs/new-brain.md section 4); nil lists no handler.
	before, after func(ev botclient.Event) []handler
	// starts run when the session starts, after the pacer and the first tick.
	starts []func(now time.Time)
	// stops are the stop column of the rule table: the rows' stop calls that
	// give back what the bot claimed. ends are the end list, run after them.
	// Both run before Run returns, on every return path.
	stops []func()
	ends  []func(now time.Time)
	// wakeFirst run at the top of a wake, in order, before the logout steps
	// (inspect's wake, the interrupts due); one that fails ends the loop.
	wakeFirst []func(now time.Time) error
	// wakes are the deadlines of features that bear on the next decision.
	wakes []wakeSource
	// loopDue are the deadlines the loop wakes at whatever a decision is
	// due (inspect's).
	loopDue []func() (time.Time, bool)
	// decide is the decision body: everything from the party claim's tidy
	// and the order's resolve to the published status, in the order of
	// docs/new-brain.md section 3, "wake's calls around the three". It
	// returns the rule that holds and the action to send; nil holds.
	decide func(now time.Time) (string, botclient.Action)
	// edge runs after the decision's frame: when it answers a time, the
	// next decision is brought forward to it (the arena walk's margin).
	edge func(now time.Time) time.Time
	// sentHooks run after the pacer and the writer took a frame
	// (docs/new-brain.md section 4, the sent list).
	sentHooks []func(a botclient.Action, now time.Time)
	// command carries out a panel command (the orders feature), verdict an
	// authorized one the database check answered later.
	// inspect takes a panel inspect (the inspect feature).
	command func(m botclient.Mail, now time.Time)
	inspect func(m botclient.Mail, now time.Time)
	verdict func(v botclient.Verdict, now time.Time)
	// doors is the door table's reporter, nil with no navigation doors.
	doors *botclient.DoorReporter
	// endErr is the result a handler's end of the session gave the event
	// being handled (endSession); events returns it once rec.Stop ends the
	// batch.
	endErr error
	// decodeLogged is the opcodes whose first skipped frame was logged.
	decodeLogged map[opcodeID]bool
}

// New returns the brain of a bot in world w, fed by q and writing to out. Run
// starts it. It refuses a configuration whose persona's feature set names a
// feature the brain does not have (ErrMissingFeature), and an empty set,
// which the persona reads as every feature, is refused unless the brain has
// them all.
//
// It is not botclient.BrainFunc, which returns the present brain for the
// driver and the spec suite: a session takes this one through Session.
func New(w *botclient.World, q *botclient.Events, out botclient.Sender, clock botclient.Clock, cfg botclient.BrainConfig) (*Brain, error) {
	if err := lacking(&cfg.Persona, features()); err != nil {
		return nil, err
	}
	return newBrain(w, q, out, clock, cfg, features()), nil
}

// Supports reports whether New accepts a bot whose persona is p: nil, or
// ErrMissingFeature naming a feature the brain lacks. A caller that puts bots
// on this brain checks every preset it will play before it starts one, because
// a session whose brain is refused ends the bot (botclient.ErrBrainRefused)
// after it logged in.
func Supports(p botclient.Persona) error {
	return lacking(&p, features())
}

// Session is New as the session's constructor
// (botclient.BotConfig.NewSession, botclient.SessionBrainFunc).
func Session(w *botclient.World, q *botclient.Events, out botclient.Sender, clock botclient.Clock, cfg botclient.BrainConfig) (botclient.SessionBrain, error) {
	b, err := New(w, q, out, clock, cfg)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// newBrain returns the brain of a bot in world w, fed by q and writing to
// out, with the features table builds. It is New without the refusal of a
// feature set the table lacks, which tests with a table of their own use.
func newBrain(w *botclient.World, q *botclient.Events, out botclient.Sender, clock botclient.Clock, cfg botclient.BrainConfig, table []featureEntry) *Brain {
	cfg.Tick = cmp.Or(cfg.Tick, defaultTick)
	cfg.TickJitter = cmp.Or(cfg.TickJitter, defaultTickJitter)
	cfg.ReactMin = cmp.Or(cfg.ReactMin, defaultReactMin)
	cfg.ReactMax = max(cmp.Or(cfg.ReactMax, defaultReactMax), cfg.ReactMin)
	cfg.PvPReactMin = cmp.Or(cfg.PvPReactMin, defaultPvPReactMin)
	cfg.PvPReactMax = max(cmp.Or(cfg.PvPReactMax, defaultPvPReactMax), cfg.PvPReactMin)
	cfg.LogoutTimeout = cmp.Or(cfg.LogoutTimeout, defaultLogoutTimeout)
	if len(cfg.Markers()) == 0 {
		cfg.SetMarkers(botnames.Markers{botnames.DefaultMarker})
	}
	if cfg.Log() == nil {
		cfg.SetLog(slog.New(slog.DiscardHandler))
	}
	rng := cfg.Rand
	if rng == nil {
		rng = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	}
	b := &Brain{
		world: w, queue: q, out: out, clock: clock, rng: rng, cfg: cfg, log: cfg.Log(), metrics: cfg.Metrics,
		verdicts: make(chan botclient.Verdict, verdictQueue),
	}
	if l := cfg.Link(); l != nil {
		b.mailbox = l.Mail()
	}
	// The bot's height on the ground and its swimming read the navigation the
	// world model positions the bot by (the keepalive reports that position);
	// the door table is fed the events as they come (events).
	if nav := cfg.Nav; nav != nil {
		w.SetGround(nav.Engine)
		w.SetWater(nav.Water)
		if nav.Doors != nil {
			b.doors = botclient.NewDoorReporter(nav.Doors)
		}
	}
	// How the weapon held swings: the world asks it for every swing of the bot's own.
	w.SetHeldSwing(b.heldSwing)
	b.wire(table)
	b.wireErrands()
	b.linkRules()
	b.linkSend()
	b.listEvents()
	b.skippedInBurst(cfg.BurstSkips())
	return b
}

// between is a uniform random duration in lo-hi, both ends included; lo when
// hi is not above it. It draws from the rng once whatever the bounds, so the
// draws that follow do not depend on them.
func (b *Brain) between(lo, hi time.Duration) time.Duration {
	return lo + time.Duration(b.rng.Int64N(int64(max(hi-lo, 0))+1))
}

func (b *Brain) tickDelay() time.Duration {
	return b.between(b.cfg.Tick, b.cfg.Tick+b.cfg.TickJitter)
}

func (b *Brain) reactDelay() time.Duration {
	return b.between(b.cfg.ReactMin, b.cfg.ReactMax)
}

// wakeBy brings the next decision forward to t at the latest.
func (b *Brain) wakeBy(t time.Time) {
	if b.reactAt.IsZero() || t.Before(b.reactAt) {
		b.reactAt = t
	}
}

// requestLogout asks the loop to log out at its next wake.
func (b *Brain) requestLogout(now time.Time) {
	b.logout.Requested = true
	b.logout.retryAt = now
	if b.cfg.LogoutLimit > 0 {
		b.logout.giveUpAt = now.Add(b.cfg.LogoutLimit)
	}
}

// endSession ends the session with err from a handler: it sets the record's
// stop flag, which ends the event's list and the batch, and Run returns err.
// err is never nil: a nil one would drop the batch's remaining events while
// the session played on.
func (b *Brain) endSession(err error) {
	b.rec.Stop, b.endErr = true, err
}

// logoutOrdered is the kernel's handler of the derived event of a logout the
// session or a GM command asked for (the orders feature emits it): a
// commanded one marks the logout commanded, and one not requested yet is
// requested now.
func (b *Brain) logoutOrdered(e facts.LogoutOrdered, now time.Time) {
	if e.Commanded {
		b.logout.Commanded = true
	}
	if !b.logout.Requested {
		b.requestLogout(now)
	}
}
