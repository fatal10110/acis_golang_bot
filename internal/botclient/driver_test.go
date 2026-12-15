package botclient

// The driver of the composition plan (docs/composition.md section 1, BT1): a
// bot without a network. It is test code, so nothing of it ships; its
// exported names are what the external test package drives a bot through.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"time"
)

// ErrRefused is the driver's answer to an arm that Run could not take now:
// no session plays, the time is out of Run's order, or there is nothing for
// the arm to take. The session is as it was.
var ErrRefused = errors.New("driver: arm refused")

// BrainFunc builds one session's brain, as NewBrain does. It is the value the
// driver takes its brain as: Run's arms are the driver's own calls into the
// brain it returns.
type BrainFunc func(w *World, q *Events, out Sender, clock Clock, cfg BrainConfig) *Brain

// Sent is one frame the brain wrote. Rule is the rule of the decision that
// wrote it, as Status.Rule and the rule counters name it; "" for a frame no
// rule wrote.
type Sent struct {
	At    time.Time
	Rule  string
	Frame []byte
}

// Driver is a bot without a network. It holds a real Bot that never dials and
// steps each session's brain by hand: a method is one arm of Brain.Run's
// select, or one of its ends. It starts no goroutine and no timer, and its
// clock stands where the last call put it. It is one goroutine's, the test's.
//
// The test is the scheduler, so it keeps Run's order: a call's time is never
// before the last call's, no arm but Wake comes after Due, and Wake comes no
// sooner than Due. OffSchedule lifts the last two for one arm. Events queued
// by Queued wait for the next arm; Wake applies them first, as Run does.
type Driver struct {
	bot   *Bot
	clock *fakeClock
	build BrainFunc

	// The session that plays, or played last.
	brain *Brain
	queue *Events
	// due is when Run would wake next, as its brain said after the last arm,
	// which was at armed.
	due, armed time.Time
	playing    bool
	// ended is set once Run would have returned err.
	ended        bool
	err          error
	logoutClosed bool

	offSchedule bool
	sent        []Sent
	observers   []func(Sent)
}

// NewDriver takes what NewBot takes (the bot never logs in, so no password),
// the instant its clock starts at and how a brain is built. A *FakeClock in
// cfg.Clock becomes the driver's, so that what else reads it (an Authority)
// shares its time; any other clock is replaced. It panics on a FakeClock that
// stands after start: time does not go back.
func NewDriver(cfg SessionConfig, account string, bot BotConfig, rng *rand.Rand, start time.Time, brain BrainFunc) (*Driver, error) {
	clock, ok := cfg.Clock.(*fakeClock)
	if ok {
		if start.Before(clock.Now()) {
			panic(fmt.Sprintf("driver: a start at %s, before the clock's time", start))
		}
		clock.Advance(start.Sub(clock.Now()))
	} else {
		clock = newFakeClock(start)
	}
	cfg.Clock = clock
	b, err := NewBot(cfg, account, "", bot, rng)
	if err != nil {
		return nil, err
	}
	return &Driver{bot: b, clock: clock, build: brain}, nil
}

// Observe adds f to what sees every frame as the brain writes it, the one in
// Sent and at the same instant: the hook of the checks that hold over a whole
// suite, the limits check first (docs/composition.md section 1, BT4). No call
// takes an earlier one's f away, so a spec that observes for itself leaves the
// suite's checks on. f must not call the driver.
func (d *Driver) Observe(f func(Sent)) { d.observers = append(d.observers, f) }

// Bot is the driver's bot, for Command, Inspect and Status.
func (d *Driver) Bot() *Bot { return d.bot }

// Enter starts a session at now, as Bot.play and the start of Run do: self's
// own raw frames, if any, then burst make the world. A second Enter is a
// reconnect: the chat log, the valuables and the project stay. It panics
// while a session plays.
func (d *Driver) Enter(now time.Time, self Self, burst ...Event) {
	if d.playing {
		panic("driver: Enter while a session plays")
	}
	if now.Before(d.clock.Now()) {
		panic(fmt.Sprintf("driver: Enter at %s, before the last call", now))
	}
	d.at(now)
	evs, skips := decodeBurst(self)
	w := buildWorld(self, append(evs, burst...), now)
	d.queue = NewEvents(eventLimit)
	d.brain = d.build(w, d.queue, driverSender{d}, d.clock, d.bot.sessionBrain(skips))
	d.bot.setInSession(true)
	d.playing, d.ended, d.err, d.logoutClosed, d.offSchedule = true, false, nil, false, false
	d.brain.start(now)
	d.due, d.armed = d.brain.due(), now
}

// OffSchedule lets the next arm come at a time Run could not: after Due, or
// for Wake before it.
func (d *Driver) OffSchedule() *Driver {
	d.offSchedule = true
	return d
}

// Events is the queue arm: evs are one batch, as the reader queues them (a
// later MoveToLocation of an object replaces the queued one). It returns the
// error Run would return.
func (d *Driver) Events(now time.Time, evs ...Event) error {
	if len(evs) > eventLimit {
		return fmt.Errorf("%w: %d events, the queue holds %d", ErrRefused, len(evs), eventLimit)
	}
	return d.drain(now, func() {
		for _, ev := range evs {
			d.queue.tryPut(ev)
		}
	})
}

// Queued is the reader queueing evs while the brain does not read: they wait
// for the next arm, as in a stall, when the timer's wake may come first and
// applies them before it decides. It returns the error Run would not return:
// none, the queue arm waits for an arm of its own.
func (d *Driver) Queued(evs ...Event) error {
	if !d.playing {
		return fmt.Errorf("%w: no session plays", ErrRefused)
	}
	for _, ev := range evs {
		if !d.queue.tryPut(ev) {
			return fmt.Errorf("%w: the queue holds %d", ErrRefused, eventLimit)
		}
	}
	return nil
}

// Lost is the reader losing the connection to cause. It returns the error Run
// would return.
func (d *Driver) Lost(now time.Time, cause error) error {
	return d.Events(now, connLost{err: cause})
}

// Skipped is the reader reading raw, a frame that fails to decode: the reader
// drops it and the brain counts it. A ServerClose or LeaveWorld in a bad
// layout still ends the session. It returns the error Run would return.
func (d *Driver) Skipped(now time.Time, raw []byte) error {
	if len(raw) == 0 {
		return fmt.Errorf("%w: an empty frame", ErrRefused)
	}
	if _, _, err := decodeEvent(raw); err == nil {
		return fmt.Errorf("%w: the frame decodes", ErrRefused)
	}
	return d.drain(now, func() {
		// The reader itself queues what the frame gives; its error is the
		// source running out.
		_ = readEvents(&oneFrame{raw: raw}, d.queue, nil)
	})
}

// drain runs the queue arm at now over what fill queues.
func (d *Driver) drain(now time.Time, fill func()) error {
	if err := d.arm(now); err != nil {
		return err
	}
	fill()
	batch := d.queue.Drain(nil)
	d.brain.metrics.Drained(len(batch))
	// Brain.handle, or the kernel spike that stands in for it
	// (spike_events_test.go).
	return d.after(now, handleEvents(d.brain, batch, now))
}

// Wake is the timer arm. It returns the rule that decided, "" for a wake that
// made no decision, and the error Run would return.
func (d *Driver) Wake(now time.Time) (rule string, err error) {
	off := d.offSchedule
	d.offSchedule = false
	if err := d.ready(now); err != nil {
		return "", err
	}
	if due := d.Due(); !off && now.Before(due) {
		return "", fmt.Errorf("%w: a wake at %s, before the timer due at %s", ErrRefused, now, due)
	}
	d.at(now)
	d.brain.metrics.WakeLag(now.Sub(d.due))
	// Run applies what the reader queued before the timer's decision.
	if batch := d.brain.takeQueued(nil); len(batch) > 0 {
		err = handleEvents(d.brain, batch, now)
	}
	if err == nil {
		err = d.brain.wake(now)
	}
	rule = d.brain.decided
	return rule, d.after(now, err)
}

// Due is when Run's timer would fire; zero while no session plays.
func (d *Driver) Due() time.Time {
	switch {
	case !d.playing:
		return time.Time{}
	case d.due.Before(d.armed):
		return d.armed
	}
	return d.due
}

// Mail is the mail arm: it takes the oldest of what Command and Inspect
// queued.
func (d *Driver) Mail(now time.Time) error {
	if d.playing && len(d.brain.mail) == 0 {
		return fmt.Errorf("%w: no mail", ErrRefused)
	}
	if err := d.arm(now); err != nil {
		return err
	}
	d.brain.command(<-d.brain.mail, now)
	return d.after(now, nil)
}

// Verdict is the verdicts arm: the authority's answer to a GM's tell. The
// brain makes the channel, and the authority's queued database checks, run
// here in place of Authority.Run's workers, fill it.
func (d *Driver) Verdict(now time.Time) error {
	a := d.bot.brain.Authority
	if d.playing && len(d.brain.verdicts) == 0 && (a == nil || len(a.queue) == 0) {
		return fmt.Errorf("%w: no verdict", ErrRefused)
	}
	if err := d.arm(now); err != nil {
		return err
	}
	// The check reads the authority's clock, so it runs once the arm moved
	// the driver's. A check of an earlier session answers its brain's
	// channel, as it does live.
	for a != nil && len(d.brain.verdicts) == 0 && len(a.queue) > 0 {
		a.check(context.Background(), <-a.queue)
	}
	if len(d.brain.verdicts) == 0 {
		return fmt.Errorf("%w: no verdict", ErrRefused)
	}
	d.brain.obey(<-d.brain.verdicts, now)
	return d.after(now, nil)
}

// Logout is the logout arm, which Run takes once a session: a second call,
// and one with no session playing, does nothing. It panics off Run's order.
func (d *Driver) Logout(now time.Time) {
	if !d.playing || d.logoutClosed {
		return
	}
	if err := d.arm(now); err != nil {
		panic(err)
	}
	d.logoutClosed = true
	d.brain.requestLogout(now)
	_ = d.after(now, nil)
}

// End is done closing: Run returns nil. With no session playing it does
// nothing. It panics off Run's order.
func (d *Driver) End(now time.Time) {
	if !d.playing {
		return
	}
	if err := d.arm(now); err != nil {
		panic(err)
	}
	d.end(now, nil)
}

// Ended reports whether the last session's Run has returned, and with what.
func (d *Driver) Ended() (bool, error) { return d.ended, d.err }

// Sent returns the frames written since the last call.
func (d *Driver) Sent() []Sent {
	s := d.sent
	d.sent = nil
	return s
}

// PlayUntil wakes the brain at each Due up to deadline, or until the session
// ends, and returns what was sent since the last call of Sent, with the error
// Run returned.
func (d *Driver) PlayUntil(deadline time.Time) ([]Sent, error) {
	for d.playing && !d.Due().After(deadline) {
		if _, err := d.Wake(d.Due()); err != nil {
			return d.Sent(), err
		}
	}
	return d.Sent(), nil
}

// ready refuses an arm with no session playing, or before the last call.
func (d *Driver) ready(now time.Time) error {
	switch {
	case !d.playing:
		return fmt.Errorf("%w: no session plays", ErrRefused)
	case now.Before(d.clock.Now()):
		return fmt.Errorf("%w: %s is before the last call at %s", ErrRefused, now, d.clock.Now())
	}
	return nil
}

// arm readies an arm other than the timer's at now, and moves the clock
// there: after Due, Run's timer would have fired first.
func (d *Driver) arm(now time.Time) error {
	off := d.offSchedule
	d.offSchedule = false
	if err := d.ready(now); err != nil {
		return err
	}
	if due := d.Due(); !off && now.After(due) {
		return fmt.Errorf("%w: %s is after the timer due at %s", ErrRefused, now, due)
	}
	d.at(now)
	return nil
}

// at moves the clock on to now. The driver arms no timer for it to fire.
func (d *Driver) at(now time.Time) { d.clock.Advance(now.Sub(d.clock.Now())) }

// after does what Run does once an arm returned err.
func (d *Driver) after(now time.Time, err error) error {
	switch {
	case errors.Is(err, errLoggedOut):
		d.end(now, nil)
		return nil
	case err != nil:
		d.end(now, err)
		return err
	}
	d.due, d.armed = d.brain.due(), now
	return nil
}

// end returns from the session with err, running what Run defers, in its
// order, and then what Bot.play does.
func (d *Driver) end(now time.Time, err error) {
	for _, r := range playRules {
		if r.stop != nil {
			r.stop(d.brain)
		}
	}
	d.brain.answerInspect(now, true)
	d.bot.setInSession(false)
	d.playing, d.ended, d.err = false, true, err
}

// driverSender records what the driver's brain writes.
type driverSender struct{ d *Driver }

func (s driverSender) Send(p []byte) error {
	d := s.d
	f := Sent{At: d.clock.Now(), Frame: slices.Clone(p)}
	if d.brain.deciding {
		f.Rule = d.brain.decided
	}
	d.sent = append(d.sent, f)
	for _, observe := range d.observers {
		g := f
		g.Frame = slices.Clone(f.Frame)
		observe(g)
	}
	return nil
}

// oneFrame is a frame source of one frame.
type oneFrame struct{ raw []byte }

func (f *oneFrame) Read(time.Time) ([]byte, error) {
	raw := f.raw
	if raw == nil {
		return nil, io.EOF
	}
	f.raw = nil
	return raw, nil
}
