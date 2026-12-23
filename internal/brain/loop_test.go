package brain

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const self = int32(7)

// fakeClock is a Clock that moves only when a test advances it. Its timers
// fire on Advance and on a Reset to a time already due, and hold one value.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
	// armed is signaled whenever a timer is made or reset, so a test can wait
	// for the brain to park before it advances the time.
	armed chan struct{}
}

type fakeTimer struct {
	clock  *fakeClock
	ch     chan time.Time
	when   time.Time
	active bool
}

func newFakeClock(now time.Time) *fakeClock {
	return &fakeClock{now: now, armed: make(chan struct{}, 1)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) NewTimer(d time.Duration) botclient.Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &fakeTimer{clock: c, ch: make(chan time.Time, 1)}
	c.timers = append(c.timers, t)
	t.arm(d)
	return t
}

// Advance moves the clock by d and fires the timers that are due.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	c.fire()
}

func (c *fakeClock) fire() {
	for _, t := range c.timers {
		if t.active && !t.when.After(c.now) {
			t.active = false
			t.ch <- c.now
		}
	}
}

func (t *fakeTimer) arm(d time.Duration) {
	select {
	case <-t.ch:
	default:
	}
	t.when, t.active = t.clock.now.Add(d), true
	t.clock.fire()
	select {
	case t.clock.armed <- struct{}{}:
	default:
	}
}

func (t *fakeTimer) C() <-chan time.Time { return t.ch }

func (t *fakeTimer) Reset(d time.Duration) {
	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()
	t.arm(d)
}

func (t *fakeTimer) Stop() {
	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()
	t.active = false
	select {
	case <-t.ch:
	default:
	}
}

// recorder is the Sender of a test: it keeps what the brain wrote and
// signals each frame, and fails with err when set.
type recorder struct {
	mu     sync.Mutex
	frames [][]byte
	err    error
	wrote  chan []byte
}

func newRecorder() *recorder { return &recorder{wrote: make(chan []byte, 64)} }

func (r *recorder) Send(p []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	r.frames = append(r.frames, bytes.Clone(p))
	r.wrote <- bytes.Clone(p)
	return nil
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.frames)
}

// rig is a brain with no feature, its clock and its writer.
type rig struct {
	b     *Brain
	clock *fakeClock
	out   *recorder
}

func newRig(t *testing.T, mod func(cfg *botclient.BrainConfig)) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Rand = rand.New(rand.NewPCG(1, 2))
	if mod != nil {
		mod(&cfg)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, nil)
	return r
}

// decisions counts the decisions a rig's brain made and the action each
// returns.
func (r *rig) decisions(a botclient.Action) *int {
	n := new(int)
	r.b.decide = func(time.Time) (string, botclient.Action) {
		*n++
		return "rule", a
	}
	return n
}

func TestLoopDefaultsPinned(t *testing.T) {
	// internal/botclient/brain.go, "Brain timing defaults and fixed waits".
	want := map[string][2]time.Duration{
		"tick":          {defaultTick, time.Second},
		"tickJitter":    {defaultTickJitter, 500 * time.Millisecond},
		"reactMin":      {defaultReactMin, 300 * time.Millisecond},
		"reactMax":      {defaultReactMax, 1200 * time.Millisecond},
		"pvpReactMin":   {defaultPvPReactMin, 200 * time.Millisecond},
		"pvpReactMax":   {defaultPvPReactMax, 600 * time.Millisecond},
		"logoutTimeout": {defaultLogoutTimeout, 15 * time.Second},
		"logoutRetry":   {logoutRetry, 10 * time.Second},
		"landing":       {landingTimeout, 5 * time.Second},
	}
	for name, d := range want {
		if d[0] != d[1] {
			t.Errorf("%s = %v, want %v", name, d[0], d[1])
		}
	}
	if verdictQueue != 4 {
		t.Errorf("verdictQueue = %d, want 4", verdictQueue)
	}
	r := newRig(t, nil)
	c := r.b.cfg
	if c.Tick != time.Second || c.TickJitter != 500*time.Millisecond || c.ReactMin != 300*time.Millisecond ||
		c.ReactMax != 1200*time.Millisecond || c.PvPReactMin != 200*time.Millisecond || c.PvPReactMax != 600*time.Millisecond ||
		c.LogoutTimeout != 15*time.Second {
		t.Errorf("defaults not filled: %+v", c)
	}
	if cap(r.b.verdicts) != 4 {
		t.Errorf("verdict queue holds %d, want 4", cap(r.b.verdicts))
	}
}

func TestLoopStart(t *testing.T) {
	r := newRig(t, nil)
	var started []time.Time
	r.b.starts = append(r.b.starts, func(now time.Time) { started = append(started, now) })
	r.b.start(at(time.Minute))
	// The first tick draws from the rng once: the same draw the present brain
	// makes, which a sibling source seeded alike reproduces.
	twin := rand.New(rand.NewPCG(1, 2))
	want := at(time.Minute).Add(time.Second + time.Duration(twin.Int64N(int64(500*time.Millisecond)+1)))
	if !r.b.nextTick.Equal(want) {
		t.Errorf("nextTick = %v, want %v", r.b.nextTick, want)
	}
	if !r.b.pace.LastSent().Equal(at(time.Minute)) {
		t.Errorf("the pacer started at %v, want the start's time", r.b.pace.LastSent())
	}
	if len(started) != 1 || !started[0].Equal(at(time.Minute)) {
		t.Errorf("starts ran %v", started)
	}
}

func TestLoopEnds(t *testing.T) {
	tests := []struct {
		name  string
		setup func(l *logoutState)
		ev    botclient.Event
		want  error
		nilOK bool
	}{
		{name: "LeaveWorld not asked", ev: botclient.LeaveWorld{}, want: botclient.ErrLeftWorld},
		{name: "LeaveWorld a Logout asked", setup: func(l *logoutState) { l.Requested = true }, ev: botclient.LeaveWorld{}, want: errLoggedOut},
		{name: "LeaveWorld a GM command asked", setup: func(l *logoutState) { l.Requested, l.Commanded = true, true }, ev: botclient.LeaveWorld{}, want: botclient.ErrCommandedLogout},
		{name: "ServerClose", ev: botclient.ServerClose{}, want: botclient.ErrServerClose},
		{name: "ConnLost", ev: botclient.ConnLost{}, want: botclient.ErrConnLost},
		{name: "a Die plays on", ev: botclient.Die{ObjectID: self}, nilOK: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, nil)
			if tc.setup != nil {
				tc.setup(&r.b.logout)
			}
			err := r.b.events([]botclient.Event{tc.ev}, t0)
			if tc.nilOK {
				if err != nil {
					t.Fatalf("events = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("events = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestLoopEndStopsTheBatch(t *testing.T) {
	r := newRig(t, nil)
	var seen int
	r.b.after = func(botclient.Event) []handler {
		return []handler{func(botclient.Event, time.Time) { seen++ }}
	}
	err := r.b.events([]botclient.Event{botclient.ServerClose{}, botclient.Die{ObjectID: self}}, t0)
	if !errors.Is(err, botclient.ErrServerClose) || seen != 1 {
		t.Fatalf("err = %v after %d events, want ErrServerClose after the first", err, seen)
	}
}

func TestLoopEventLists(t *testing.T) {
	r := newRig(t, nil)
	var order []string
	mark := func(s string) handler {
		return func(botclient.Event, time.Time) { order = append(order, s) }
	}
	r.b.before = func(botclient.Event) []handler { return []handler{mark("before1"), mark("before2")} }
	r.b.after = func(botclient.Event) []handler { return []handler{mark("after")} }
	if err := r.b.events([]botclient.Event{botclient.UserInfo{}}, t0); err != nil {
		t.Fatal(err)
	}
	if got := len(order); got != 3 || order[0] != "before1" || order[2] != "after" {
		t.Errorf("order = %v", order)
	}

	t.Run("the record resets for each event", func(t *testing.T) {
		var got []bool
		r.b.before = func(botclient.Event) []handler {
			return []handler{func(botclient.Event, time.Time) {
				got = append(got, r.b.rec.InParty)
				r.b.rec.InParty = true
			}}
		}
		r.b.after = nil
		if err := r.b.events([]botclient.Event{botclient.UserInfo{}, botclient.UserInfo{}}, t0); err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0] || got[1] {
			t.Errorf("record carried across events: %v", got)
		}
	})

	t.Run("a handler's end of the session ends the list and the batch with its result", func(t *testing.T) {
		cause := errors.New("handler ended it")
		var ran []string
		r.b.before = func(botclient.Event) []handler {
			return []handler{
				func(botclient.Event, time.Time) { ran = append(ran, "a"); r.b.endSession(cause) },
				func(botclient.Event, time.Time) { ran = append(ran, "b") },
			}
		}
		r.b.after = func(botclient.Event) []handler {
			return []handler{func(botclient.Event, time.Time) { ran = append(ran, "after") }}
		}
		if err := r.b.events([]botclient.Event{botclient.UserInfo{}, botclient.UserInfo{}}, t0); !errors.Is(err, cause) {
			t.Fatalf("events = %v, want the handler's result", err)
		}
		if len(ran) != 1 || ran[0] != "a" {
			t.Errorf("ran %v, want only the handler that stopped", ran)
		}
	})
}

func TestLoopEventTail(t *testing.T) {
	tests := []struct {
		name  string
		armed time.Time
		pvpAt time.Time
		ev    botclient.Event
		// want is the delay from now of reactAt, armed false for none.
		armedWant bool
		wantAt    func(r *rig) time.Time
	}{
		{
			name: "the bot's own Die arms the reaction delay", ev: botclient.Die{ObjectID: self}, armedWant: true,
			wantAt: func(r *rig) time.Time { return at(0).Add(twinReact()) },
		},
		{name: "a Die of another is no news", ev: botclient.Die{ObjectID: self + 1}},
		{
			name: "a reaction already armed holds", armed: at(time.Second), ev: botclient.Die{ObjectID: self}, armedWant: true,
			wantAt: func(*rig) time.Time { return at(time.Second) },
		},
		{
			name: "a PvP time arms a reaction", pvpAt: at(300 * time.Millisecond), ev: botclient.UserInfo{}, armedWant: true,
			wantAt: func(*rig) time.Time { return at(300 * time.Millisecond) },
		},
		{
			name: "a PvP time moves a later reaction earlier", armed: at(time.Second), pvpAt: at(300 * time.Millisecond), ev: botclient.UserInfo{}, armedWant: true,
			wantAt: func(*rig) time.Time { return at(300 * time.Millisecond) },
		},
		{
			name: "a PvP time never moves one later", armed: at(100 * time.Millisecond), pvpAt: at(300 * time.Millisecond), ev: botclient.UserInfo{}, armedWant: true,
			wantAt: func(*rig) time.Time { return at(100 * time.Millisecond) },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.b.reactAt = tc.armed
			if !tc.pvpAt.IsZero() {
				r.b.before = func(botclient.Event) []handler {
					return []handler{func(botclient.Event, time.Time) { r.b.rec.PvPAt = tc.pvpAt }}
				}
			}
			if err := r.b.events([]botclient.Event{tc.ev}, t0); err != nil {
				t.Fatal(err)
			}
			if got := !r.b.reactAt.IsZero(); got != tc.armedWant {
				t.Fatalf("reactAt armed = %v (%v), want %v", got, r.b.reactAt, tc.armedWant)
			}
			if tc.armedWant {
				if want := tc.wantAt(r); !r.b.reactAt.Equal(want) {
					t.Errorf("reactAt = %v, want %v", r.b.reactAt, want)
				}
			}
		})
	}
}

// twinReact is the first reaction delay of newRig's rng.
func twinReact() time.Duration {
	twin := rand.New(rand.NewPCG(1, 2))
	return 300*time.Millisecond + time.Duration(twin.Int64N(int64(900*time.Millisecond)+1))
}

func TestLoopDecodeSkipped(t *testing.T) {
	r := newRig(t, nil)
	for range 2 {
		if err := r.b.events([]botclient.Event{botclient.DecodeSkipped{}}, t0); err != nil {
			t.Fatal(err)
		}
	}
	if !r.b.decodeLogged["0x00"] || len(r.b.decodeLogged) != 1 {
		t.Errorf("decodeLogged = %v", r.b.decodeLogged)
	}
	if !r.b.reactAt.IsZero() {
		t.Error("a skipped frame armed a reaction")
	}
}

func TestParseOpcode(t *testing.T) {
	tests := []struct {
		key string
		op  byte
		sub uint16
		ok  bool
	}{
		{"0x04", 0x04, 0, true},
		{"0xfe", 0xfe, 0, true},
		{"0xfe:0x0021", 0xfe, 0x21, true},
		{"0xd0:0x1234", 0xd0, 0x1234, true},
		{"", 0, 0, false},
		{"0x1ff", 0, 0, false},
		{"0xfe:zz", 0, 0, false},
	}
	for _, tc := range tests {
		op, sub, ok := parseOpcode(tc.key)
		if op != tc.op || sub != tc.sub || ok != tc.ok {
			t.Errorf("parseOpcode(%q) = %#x %#x %v, want %#x %#x %v", tc.key, op, sub, ok, tc.op, tc.sub, tc.ok)
		}
	}
}

func TestLoopAppearing(t *testing.T) {
	r := newRig(t, nil)
	n := r.decisions(botclient.Action{})
	r.b.start(t0)

	tp := botclient.TeleportToLocation{ObjectID: self}
	if err := r.b.events([]botclient.Event{tp}, t0); err != nil {
		t.Fatal(err)
	}
	if !r.b.appearing || r.b.reactAt.IsZero() {
		t.Fatalf("a loading-screen teleport armed appearing=%v reactAt=%v", r.b.appearing, r.b.reactAt)
	}
	now := r.b.reactAt
	if err := r.b.wake(now); err != nil {
		t.Fatal(err)
	}
	if got := <-r.out.wrote; !bytes.Equal(got, botwire.EncodeAppearing()) {
		t.Fatalf("first frame = %x, want Appearing", got)
	}
	if *n != 0 || r.b.appearing || !r.b.landingUntil.Equal(now.Add(5*time.Second)) || !r.b.appearedAt.Equal(now) {
		t.Fatalf("after Appearing: decisions=%d appearing=%v landingUntil=%v", *n, r.b.appearing, r.b.landingUntil)
	}
	if due := r.b.due(); !due.Equal(now.Add(5 * time.Second)) {
		t.Errorf("due = %v, want the landing's timeout %v", due, now.Add(5*time.Second))
	}
	// Before the landing times out the decision waits.
	if err := r.b.wake(now.Add(time.Second)); err != nil || *n != 0 {
		t.Fatalf("decided before the landing: err=%v decisions=%d", err, *n)
	}
	// The landing: UserInfo brings the decision due now.
	landed := now.Add(2 * time.Second)
	if err := r.b.events([]botclient.Event{botclient.UserInfo{}}, landed); err != nil {
		t.Fatal(err)
	}
	if !r.b.landingUntil.IsZero() || !r.b.nextTick.Equal(landed) {
		t.Fatalf("landing: landingUntil=%v nextTick=%v", r.b.landingUntil, r.b.nextTick)
	}
	if err := r.b.wake(landed); err != nil || *n != 1 {
		t.Fatalf("wake after the landing: err=%v decisions=%d", err, *n)
	}

	t.Run("a Fast teleport asks no Appearing", func(t *testing.T) {
		r := newRig(t, nil)
		if err := r.b.events([]botclient.Event{botclient.TeleportToLocation{ObjectID: self, Fast: true}}, t0); err != nil {
			t.Fatal(err)
		}
		if r.b.appearing {
			t.Error("appearing set by a Fast teleport")
		}
	})
	t.Run("a landing that never shows times out", func(t *testing.T) {
		r := newRig(t, nil)
		n := r.decisions(botclient.Action{})
		r.b.start(t0)
		r.b.landingUntil = at(5 * time.Second)
		r.b.nextTick = at(time.Second)
		if err := r.b.wake(at(time.Second)); err != nil || *n != 0 {
			t.Fatalf("decided inside the wait: err=%v decisions=%d", err, *n)
		}
		if err := r.b.wake(at(5 * time.Second)); err != nil || *n != 1 || !r.b.landingUntil.IsZero() {
			t.Fatalf("at the timeout: err=%v decisions=%d landingUntil=%v", err, *n, r.b.landingUntil)
		}
	})
}

func TestLoopLogout(t *testing.T) {
	logoutFrame := botwire.EncodeLogout()
	frame := func(r *rig) []byte {
		select {
		case f := <-r.out.wrote:
			return f
		default:
			return nil
		}
	}

	t.Run("a Logout holds the decisions", func(t *testing.T) {
		r := newRig(t, nil)
		n := r.decisions(botclient.Action{})
		r.b.start(t0)
		now := at(time.Second)
		r.b.requestLogout(now)
		if err := r.b.wake(now); err != nil {
			t.Fatal(err)
		}
		if f := frame(r); !bytes.Equal(f, logoutFrame) {
			t.Fatalf("frame = %x, want Logout", f)
		}
		if !r.b.logout.Pending || !r.b.logout.deadline.Equal(now.Add(15*time.Second)) {
			t.Fatalf("pending=%v deadline=%v", r.b.logout.Pending, r.b.logout.deadline)
		}
		if due := r.b.due(); !due.Equal(now.Add(15 * time.Second)) {
			t.Errorf("due = %v, want the deadline", due)
		}
		if err := r.b.wake(now.Add(10 * time.Second)); err != nil || *n != 0 || r.out.count() != 1 {
			t.Fatalf("waiting: err=%v decisions=%d frames=%d", err, *n, r.out.count())
		}
		if err := r.b.wake(now.Add(15 * time.Second)); !errors.Is(err, botclient.ErrLogoutTimeout) {
			t.Fatalf("at the deadline: %v, want ErrLogoutTimeout", err)
		}
	})

	t.Run("a refused Logout is asked again", func(t *testing.T) {
		r := newRig(t, nil)
		n := r.decisions(botclient.Action{})
		r.b.start(t0)
		now := at(time.Second)
		r.b.requestLogout(now)
		if err := r.b.wake(now); err != nil {
			t.Fatal(err)
		}
		// ActionFailed: the wait is cut to the refusal's grace.
		if err := r.b.events([]botclient.Event{botclient.ActionFailed{}}, now.Add(100*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		grace := now.Add(100*time.Millisecond + botclient.LogoutRefusalGrace)
		if !r.b.logout.deadline.Equal(grace) {
			t.Fatalf("deadline = %v, want %v", r.b.logout.deadline, grace)
		}
		// A second refusal does not cut it again.
		if err := r.b.events([]botclient.Event{botclient.ActionFailed{}}, now.Add(500*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		if !r.b.logout.deadline.Equal(grace) {
			t.Fatalf("a second refusal moved the deadline to %v", r.b.logout.deadline)
		}
		if err := r.b.wake(grace); err != nil {
			t.Fatalf("at the grace: %v", err)
		}
		if r.b.logout.Pending || !r.b.logout.retryAt.Equal(grace.Add(10*time.Second)) {
			t.Fatalf("pending=%v retryAt=%v, want a retry in 10 s", r.b.logout.Pending, r.b.logout.retryAt)
		}
		// The bot plays on meanwhile: the wake that cleared the wait also made
		// the decision that was due.
		if *n != 1 {
			t.Fatalf("playing on: decisions=%d", *n)
		}
		if r.out.count() != 1 {
			t.Fatalf("frames = %d before the retry", r.out.count())
		}
		again := grace.Add(10 * time.Second)
		if err := r.b.wake(again); err != nil || r.out.count() != 2 || !r.b.logout.Pending {
			t.Fatalf("retry: err=%v frames=%d pending=%v", err, r.out.count(), r.b.logout.Pending)
		}
		// The LeaveWorld that answers it ends in nil.
		err := r.b.events([]botclient.Event{botclient.LeaveWorld{}}, again.Add(time.Second))
		if !errors.Is(err, errLoggedOut) {
			t.Fatalf("LeaveWorld = %v, want the logged-out end", err)
		}
	})

	t.Run("the limit bounds the whole", func(t *testing.T) {
		r := newRig(t, func(c *botclient.BrainConfig) { c.LogoutLimit = 30 * time.Second })
		r.decisions(botclient.Action{})
		r.b.start(t0)
		r.b.requestLogout(at(0))
		if !r.b.logout.giveUpAt.Equal(at(30 * time.Second)) {
			t.Fatalf("giveUpAt = %v", r.b.logout.giveUpAt)
		}
		if err := r.b.wake(at(0)); err != nil {
			t.Fatal(err)
		}
		r.b.logout.deadline = at(time.Hour) // a wait longer than the limit
		if due := r.b.due(); !due.Equal(at(30 * time.Second)) {
			t.Errorf("due = %v, want the limit", due)
		}
		if err := r.b.wake(at(30 * time.Second)); !errors.Is(err, botclient.ErrLogoutTimeout) {
			t.Fatalf("at the limit: %v, want ErrLogoutTimeout", err)
		}
	})

	t.Run("a Logout the pacer holds is retried at the next frame", func(t *testing.T) {
		r := newRig(t, nil)
		r.b.start(t0)
		for range 15 { // empty the bucket at one instant
			if _, err := r.b.send(action(botclient.ActKeepalive, []byte{1}), at(0)); err != nil {
				t.Fatal(err)
			}
		}
		r.b.requestLogout(at(0))
		if err := r.b.wake(at(0)); err != nil {
			t.Fatal(err)
		}
		if r.b.logout.Pending || !r.b.logout.retryAt.Equal(at(200*time.Millisecond)) {
			t.Fatalf("pending=%v retryAt=%v, want a retry in 1/FrameRate", r.b.logout.Pending, r.b.logout.retryAt)
		}
	})

	t.Run("the logout ordered event", func(t *testing.T) {
		tests := []struct {
			name      string
			ordered   facts.LogoutOrdered
			requested bool
			wantCmd   bool
		}{
			{name: "commanded", ordered: facts.LogoutOrdered{Commanded: true}, wantCmd: true},
			{name: "not commanded", ordered: facts.LogoutOrdered{}},
			{name: "commanded after the session's own request", ordered: facts.LogoutOrdered{Commanded: true}, requested: true, wantCmd: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				r := newRig(t, func(c *botclient.BrainConfig) { c.LogoutLimit = time.Minute })
				if tc.requested {
					r.b.requestLogout(at(0))
				}
				r.b.logoutOrdered(tc.ordered, at(5*time.Second))
				l := r.b.logout
				if !l.Requested || l.Commanded != tc.wantCmd {
					t.Fatalf("requested=%v commanded=%v", l.Requested, l.Commanded)
				}
				wantRetry := at(5 * time.Second)
				if tc.requested {
					wantRetry = at(0)
				}
				if !l.retryAt.Equal(wantRetry) {
					t.Errorf("retryAt = %v, want %v: an order must not restart a request", l.retryAt, wantRetry)
				}
			})
		}
	})
}

func TestLoopKeepalive(t *testing.T) {
	r := newRig(t, nil)
	n := r.decisions(botclient.Action{})
	r.b.start(t0)
	r.b.nextTick = at(10 * time.Minute)
	// Nothing else due: the loop wakes for the keepalive.
	if due := r.b.due(); !due.Equal(at(botclient.KeepaliveAfter)) {
		t.Fatalf("due = %v, want %v", due, at(botclient.KeepaliveAfter))
	}
	if err := r.b.wake(at(botclient.KeepaliveAfter - time.Second)); err != nil || r.out.count() != 0 {
		t.Fatalf("early: err=%v frames=%d", err, r.out.count())
	}
	if err := r.b.wake(at(botclient.KeepaliveAfter)); err != nil || *n != 0 {
		t.Fatalf("err=%v decisions=%d", err, *n)
	}
	s := &r.b.world.Self
	want := botwire.EncodeValidatePosition(s.Position(at(botclient.KeepaliveAfter)), s.Heading)
	if f := <-r.out.wrote; !bytes.Equal(f, want) {
		t.Fatalf("frame = %x, want ValidatePosition %x", f, want)
	}
	if !r.b.pace.LastSent().Equal(at(botclient.KeepaliveAfter)) {
		t.Errorf("the keepalive did not count as a send")
	}
}

func TestLoopDecision(t *testing.T) {
	var move botclient.Action
	move.SetKind(botclient.ActMove)
	move.SetPayload([]byte{9, 9})

	r := newRig(t, nil)
	var order []string
	r.b.decide = func(now time.Time) (string, botclient.Action) {
		order = append(order, "decide")
		return "walk", move
	}
	r.b.edge = func(now time.Time) time.Time {
		order = append(order, "edge")
		return now.Add(time.Second)
	}
	r.b.sentHooks = append(r.b.sentHooks, func(a botclient.Action, now time.Time) {
		order = append(order, "sent")
		if r.out.count() != 1 {
			t.Errorf("a send hook ran before the frame was written")
		}
	})
	r.b.start(t0)
	now := r.b.nextTick
	spent := false
	r.b.wakes = append(r.b.wakes, wakeSource{due: func() (time.Time, bool) { return now.Add(time.Hour), !spent }, spend: func(time.Time) { spent = true }})
	if err := r.b.wake(now); err != nil {
		t.Fatal(err)
	}
	if f := <-r.out.wrote; !bytes.Equal(f, []byte{9, 9}) {
		t.Fatalf("frame = %x", f)
	}
	if got := order; len(got) != 3 || got[0] != "decide" || got[1] != "sent" || got[2] != "edge" {
		t.Errorf("order = %v, want decide, sent, edge", got)
	}
	if r.b.decided != "walk" || !spent {
		t.Errorf("decided=%q spent=%v", r.b.decided, spent)
	}
	if !r.b.reactAt.Equal(now.Add(time.Second)) {
		t.Errorf("reactAt = %v, the edge's time", r.b.reactAt)
	}
	if !r.b.nextTick.After(now) {
		t.Errorf("nextTick not advanced")
	}
	// A hold writes nothing and still publishes its rule.
	r.b.decide = func(time.Time) (string, botclient.Action) { return "rest", botclient.Action{} }
	r.b.sentHooks, r.b.edge = nil, nil
	later := r.b.nextTick
	if err := r.b.wake(later); err != nil || r.out.count() != 1 || r.b.decided != "rest" {
		t.Fatalf("hold: err=%v frames=%d decided=%q", err, r.out.count(), r.b.decided)
	}
}

func TestLoopDue(t *testing.T) {
	tests := []struct {
		name  string
		setup func(b *Brain)
		want  time.Duration
	}{
		{name: "the tick", setup: func(b *Brain) { b.nextTick = at(2 * time.Second) }, want: 2 * time.Second},
		{name: "a reaction before the tick", setup: func(b *Brain) { b.nextTick, b.reactAt = at(2*time.Second), at(time.Second) }, want: time.Second},
		{name: "a wake source before the reaction", setup: func(b *Brain) {
			b.nextTick, b.reactAt = at(2*time.Second), at(time.Second)
			var a kit.Alarm
			a.At, a.Armed = at(500*time.Millisecond), true
			b.wakes = append(b.wakes, alarm(&a))
		}, want: 500 * time.Millisecond},
		{name: "a spent alarm is ignored", setup: func(b *Brain) {
			b.nextTick = at(2 * time.Second)
			var a kit.Alarm
			a.At = at(500 * time.Millisecond)
			b.wakes = append(b.wakes, alarm(&a))
		}, want: 2 * time.Second},
		{name: "a landing holds the decision", setup: func(b *Brain) {
			b.nextTick, b.landingUntil = at(time.Second), at(5*time.Second)
		}, want: 5 * time.Second},
		{name: "the retry of a refused Logout", setup: func(b *Brain) {
			b.nextTick = at(20 * time.Second)
			b.logout.Requested, b.logout.retryAt = true, at(3*time.Second)
		}, want: 3 * time.Second},
		{name: "a loop deadline wakes regardless of a landing", setup: func(b *Brain) {
			b.nextTick, b.landingUntil = at(time.Second), at(5*time.Second)
			b.loopDue = append(b.loopDue, func() (time.Time, bool) { return at(2 * time.Second), true })
		}, want: 2 * time.Second},
		{name: "an Appearing still to send does not wake for the keepalive", setup: func(b *Brain) {
			b.nextTick, b.appearing = at(10*time.Minute), true
		}, want: 10 * time.Minute},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.b.start(t0)
			tc.setup(r.b)
			if got := r.b.due(); !got.Equal(at(tc.want)) {
				t.Errorf("due = %v, want %v", got.Sub(t0), tc.want)
			}
		})
	}
}

func TestLoopSend(t *testing.T) {
	t.Run("the pacer holds a frame back", func(t *testing.T) {
		r := newRig(t, nil)
		r.b.start(t0)
		var sentTo int
		r.b.sentHooks = append(r.b.sentHooks, func(botclient.Action, time.Time) { sentTo++ })
		sent := 0
		for range 40 {
			ok, err := r.b.send(action(botclient.ActKeepalive, []byte{1}), at(0))
			if err != nil {
				t.Fatal(err)
			}
			if ok {
				sent++
			}
		}
		if sent == 0 || sent >= 40 || r.out.count() != sent || sentTo != sent {
			t.Fatalf("sent %d of 40, writer saw %d, hooks %d", sent, r.out.count(), sentTo)
		}
		// A frame later in time is allowed again.
		if ok, err := r.b.send(action(botclient.ActKeepalive, []byte{1}), at(time.Second)); err != nil || !ok {
			t.Fatalf("after a second: ok=%v err=%v", ok, err)
		}
	})
	t.Run("a failed send is the error, and no hook runs", func(t *testing.T) {
		r := newRig(t, nil)
		r.b.start(t0)
		cause := errors.New("pipe broke")
		r.out.err = cause
		hooked := false
		r.b.sentHooks = append(r.b.sentHooks, func(botclient.Action, time.Time) { hooked = true })
		ok, err := r.b.send(action(botclient.ActKeepalive, []byte{1}), at(0))
		if ok || !errors.Is(err, cause) || err.Error() != "send game packet: pipe broke" || hooked {
			t.Fatalf("ok=%v err=%v hooked=%v", ok, err, hooked)
		}
		if !r.b.pace.LastSent().Equal(t0) {
			t.Error("a failed frame counted as sent")
		}
	})
}

// endLog records the order Run's end calls ran in.
func endLog(r *rig) *[]string {
	var log []string
	r.b.stops = append(r.b.stops,
		func() { log = append(log, "stop1") },
		func() { log = append(log, "stop2") })
	r.b.ends = append(r.b.ends, func(time.Time) { log = append(log, "end") })
	return &log
}

func TestLoopRunReleasesBeforeItReturns(t *testing.T) {
	r := newRig(t, nil)
	log := endLog(r)
	done := make(chan struct{})
	close(done)
	if err := r.b.Run(done, nil); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
	if got := *log; len(got) != 3 || got[0] != "stop1" || got[1] != "stop2" || got[2] != "end" {
		t.Errorf("end calls = %v, want the stops in order, then the end list", got)
	}
}

// run starts r's brain on its own goroutine and returns the channel its
// result comes on.
func (r *rig) run(done, logout <-chan struct{}) <-chan error {
	res := make(chan error, 1)
	go func() { res <- r.b.Run(done, logout) }()
	return res
}

func TestLoopRunLogoutNeverAnswered(t *testing.T) {
	r := newRig(t, nil)
	log := endLog(r)
	logout := make(chan struct{})
	res := r.run(make(chan struct{}), logout)
	close(logout)
	if f := <-r.out.wrote; !bytes.Equal(f, botwire.EncodeLogout()) {
		t.Fatalf("frame = %x, want Logout", f)
	}
	// The loop writes the frame, reads the time and resets its timer to the
	// deadline by the difference: an advance between the two would push the
	// timer a whole timeout out, and nothing would advance again. So the test
	// advances on every signal of a timer set until Run returns.
	var err error
	for done := false; !done; {
		select {
		case err = <-res:
			done = true
		case <-r.clock.armed:
			r.clock.Advance(15 * time.Second)
		}
	}
	if !errors.Is(err, botclient.ErrLogoutTimeout) {
		t.Fatalf("Run = %v, want ErrLogoutTimeout", err)
	}
	if got := *log; len(got) != 3 {
		t.Errorf("end calls = %v", got)
	}
}

func TestLoopRunTimerWakesTheDecision(t *testing.T) {
	r := newRig(t, nil)
	var seen []time.Time
	var mu sync.Mutex
	wrote := make(chan struct{}, 4)
	var move botclient.Action
	move.SetKind(botclient.ActMove)
	move.SetPayload([]byte{5})
	r.b.decide = func(now time.Time) (string, botclient.Action) {
		mu.Lock()
		seen = append(seen, now)
		mu.Unlock()
		wrote <- struct{}{}
		return "walk", move
	}
	done := make(chan struct{})
	res := r.run(done, nil)
	<-r.clock.armed                  // the loop parked on its first timer
	r.clock.Advance(2 * time.Second) // past the first tick
	<-wrote
	if f := <-r.out.wrote; !bytes.Equal(f, []byte{5}) {
		t.Fatalf("frame = %x", f)
	}
	close(done)
	if err := <-res; err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 || seen[0].Before(at(time.Second)) {
		t.Errorf("decisions at %v", seen)
	}
}

// A failed send reaches Run's caller as the wrapped error, with the stop
// column and the end list run first.
func TestLoopRunFailedSendEndsTheSession(t *testing.T) {
	r := newRig(t, nil)
	log := endLog(r)
	cause := errors.New("pipe broke")
	r.out.err = cause
	r.b.decide = func(time.Time) (string, botclient.Action) {
		return "walk", action(botclient.ActMove, []byte{5})
	}
	res := r.run(make(chan struct{}), nil)
	<-r.clock.armed
	r.clock.Advance(2 * time.Second)
	err := <-res
	if !errors.Is(err, cause) || err.Error() != "send game packet: pipe broke" {
		t.Fatalf("Run = %v, want the wrapped send error", err)
	}
	if got := *log; len(got) != 3 || got[2] != "end" {
		t.Errorf("end calls = %v, want the stops, then the end list", got)
	}
}

// errLoggedOut reaching the loop is the clean end: Run returns nil.
func TestLoopRunLoggedOutReturnsNil(t *testing.T) {
	r := newRig(t, nil)
	log := endLog(r)
	r.b.wakeFirst = append(r.b.wakeFirst, func(time.Time) error { return fmt.Errorf("answered: %w", errLoggedOut) })
	res := r.run(make(chan struct{}), nil)
	<-r.clock.armed
	r.clock.Advance(2 * time.Second)
	if err := <-res; err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
	if got := *log; len(got) != 3 {
		t.Errorf("end calls = %v", got)
	}
}

// The mail and verdict arms run their handlers on the loop.
func TestLoopRunMailAndVerdictArms(t *testing.T) {
	r := newRig(t, nil)
	mailbox := make(chan botclient.Mail)
	r.b.mailbox = mailbox
	gotMail, gotVerdict := make(chan struct{}, 1), make(chan struct{}, 1)
	r.b.command = func(botclient.Mail, time.Time) { gotMail <- struct{}{} }
	r.b.verdict = func(botclient.Verdict, time.Time) { gotVerdict <- struct{}{} }
	done := make(chan struct{})
	res := r.run(done, nil)
	mailbox <- botclient.Mail{}
	<-gotMail
	r.b.verdicts <- botclient.Verdict{}
	<-gotVerdict
	close(done)
	if err := <-res; err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
}

func TestLoopMailAndVerdict(t *testing.T) {
	r := newRig(t, nil)
	// With no orders feature the arm answers without blocking or panicking
	// (a Mail built outside botclient has no reply channel to read it on).
	r.b.mail(botclient.Mail{}, t0)
	r.b.obey(botclient.Verdict{}, t0)

	var gotMail, gotVerdict int
	r.b.command = func(botclient.Mail, time.Time) { gotMail++ }
	r.b.verdict = func(botclient.Verdict, time.Time) { gotVerdict++ }
	r.b.mail(botclient.Mail{}, t0)
	r.b.obey(botclient.Verdict{}, t0)
	if gotMail != 1 || gotVerdict != 1 {
		t.Errorf("command %d times, verdict %d times, want once each", gotMail, gotVerdict)
	}
}

func TestLoopNoLinkNeverMails(t *testing.T) {
	r := newRig(t, nil)
	if r.b.mailbox != nil {
		t.Fatal("a brain with no link reads a mailbox")
	}
}

func TestLoopBuildFactPublished(t *testing.T) {
	r := newRig(t, nil)
	key := func() facts.BuildKey {
		return facts.BuildKey{Class: r.b.world.Self.ClassID, Level: r.b.world.Self.Level}
	}
	if err := r.b.events([]botclient.Event{botclient.UserInfo{}}, t0); err != nil {
		t.Fatal(err)
	}
	if !r.b.builtOK || r.b.built.Key != key() {
		t.Fatalf("build fact = %+v ok=%v", r.b.built.Key, r.b.builtOK)
	}
	// An event that changes the level is seen by the lists after Apply.
	var afterLevel int32
	r.b.after = func(botclient.Event) []handler {
		return []handler{func(botclient.Event, time.Time) { afterLevel = r.b.built.Key.Level }}
	}
	r.b.world.Self.Level = 20
	if err := r.b.events([]botclient.Event{botclient.Die{ObjectID: self + 1}}, t0); err != nil {
		t.Fatal(err)
	}
	if afterLevel != 20 {
		t.Errorf("an after handler saw level %d, want 20", afterLevel)
	}
}

func personaOf(fs ...botclient.Feature) botclient.Persona {
	var p botclient.Persona
	for _, f := range fs {
		p.Features |= 1 << f
	}
	return p
}

func TestFeaturesRefused(t *testing.T) {
	have := func(fs ...botclient.Feature) []featureEntry {
		var t []featureEntry
		for _, f := range fs {
			t = append(t, featureEntry{feature: f, wire: func(*Brain) {}})
		}
		return t
	}
	unnamed := botclient.Persona{Features: 1 << 62}
	tests := []struct {
		name    string
		persona botclient.Persona
		table   []featureEntry
		want    string // "" for accepted
	}{
		{name: "a set naming a feature the table lacks", persona: personaOf(botclient.FeatureDeath), want: "the brain lacks a feature the persona names: " + botclient.FeatureDeath.String()},
		{
			name: "the first lacking feature is named, in order", persona: personaOf(botclient.FeatureShop, botclient.FeatureDeath, botclient.FeatureSpots),
			table: have(botclient.FeatureSpots), want: "the brain lacks a feature the persona names: " + botclient.FeatureDeath.String() + " and 1 more",
		},
		{name: "a set the table covers", persona: personaOf(botclient.FeatureDeath, botclient.FeatureSpots), table: have(botclient.FeatureSpots, botclient.FeatureDeath, botclient.FeatureShop)},
		{name: "a bit that names no feature", persona: unnamed, table: have(botclient.FeatureDeath), want: "the brain lacks a feature the persona names: Feature(62)"},
		{
			name: "an empty set names every feature", persona: botclient.Persona{}, table: have(botclient.FeatureDeath),
			want: "the brain lacks a feature the persona names: ",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := lacking(&tc.persona, tc.table)
			switch {
			case tc.want == "" && err != nil:
				t.Fatalf("refused: %v", err)
			case tc.want == "" && err == nil:
			case err == nil:
				t.Fatalf("accepted, want %q", tc.want)
			case !errors.Is(err, ErrMissingFeature) || !strings.HasPrefix(err.Error(), tc.want):
				t.Fatalf("err = %q, want prefix %q", err, tc.want)
			}
		})
	}
}

func TestFeaturesEmptySetNamesEveryFeature(t *testing.T) {
	all := namedFeatures(0)
	if len(all) != 48 || all[0] != botclient.FeatureDeath || all[len(all)-1] != botclient.FeaturePlayerHunting {
		t.Fatalf("an empty set names %d features from %v to %v, want the 48", len(all), all[0], all[len(all)-1])
	}
	var table []featureEntry
	for _, f := range all {
		table = append(table, featureEntry{feature: f, wire: func(*Brain) {}})
	}
	var p botclient.Persona
	if err := lacking(&p, table); err != nil {
		t.Fatalf("a table with every feature refused the empty set: %v", err)
	}
}

func TestFeaturesBuiltOnlyWhenNamed(t *testing.T) {
	var built []string
	entry := func(f botclient.Feature) featureEntry {
		return featureEntry{feature: f, wire: func(b *Brain) {
			built = append(built, f.String())
			b.stops = append(b.stops, func() {})
		}}
	}
	table := []featureEntry{entry(botclient.FeatureDeath), entry(botclient.FeatureSpots), entry(botclient.FeatureShop)}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	var cfg botclient.BrainConfig
	cfg.Persona = personaOf(botclient.FeatureShop, botclient.FeatureDeath)
	b := newBrain(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg, table)
	if len(built) != 2 || built[0] != botclient.FeatureDeath.String() || built[1] != botclient.FeatureShop.String() {
		t.Errorf("built %v, want death then shop, in the table's order", built)
	}
	if len(b.stops) != 2 {
		t.Errorf("%d stop calls, want the two features' only", len(b.stops))
	}
}

func TestNewRefusesWhileNoFeatureExists(t *testing.T) {
	// A feature the table lacks: the first that has a name and no entry. Each
	// feature that lands takes the name before it away, so the test reads it
	// from the table.
	have := map[botclient.Feature]bool{}
	for _, e := range features() {
		have[e.feature] = true
	}
	var missing botclient.Feature
	for _, f := range namedFeatures(0) {
		if !have[f] {
			missing = f
			break
		}
	}
	if missing == 0 {
		t.Skip("the table has every feature: the constructor refuses nothing")
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	for _, p := range []botclient.Persona{{}, personaOf(missing)} {
		var cfg botclient.BrainConfig
		cfg.Persona = p
		b, err := New(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg)
		if b != nil || !errors.Is(err, ErrMissingFeature) {
			t.Errorf("New(features %b) = %v, %v, want ErrMissingFeature", p.Features, b, err)
		}
	}
}
