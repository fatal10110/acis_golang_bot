package botclient

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
)

// driverHP is the bot of the driver's tests in full.
var driverHP = UserInfo{
	ObjectID: selfID, Name: "bot1", Level: 10, HP: 100, MaxHP: 100, MP: 50, MaxMP: 50,
	RunSpeed: 120, WalkSpeed: 80, Running: true,
}

// driverMob is a monster in sight of it, and driverHit its blow at the bot
// with the combat stance it brings: the persona with no role fights back.
var (
	driverMob = NPCInfo{ObjectID: npcID, NPCID: 20001, Attackable: true, Pos: Point{X: 300}, RunSpeed: 100, WalkSpeed: 50, Running: true}
	driverHit = []Event{
		AutoAttackStart{ObjectID: selfID},
		Attack{AttackerID: npcID, Hits: []AttackHit{{TargetID: selfID, Damage: 5}}},
	}
)

var driverSelf = Self{ObjectID: selfID, Name: "bot1"}

// testBot is what a driver's test bot is built from: the same seed gives the
// same character and the same draws.
func testBot(t *testing.T, brain BrainConfig) (BotConfig, *rand.Rand) {
	t.Helper()
	rng := rand.New(rand.NewPCG(1, 2))
	ch, err := NewCharacter(botnames.DefaultMarker, "bot1", rng)
	if err != nil {
		t.Fatal(err)
	}
	return BotConfig{Character: ch, Brain: brain}, rng
}

func testDriver(t *testing.T, brain BrainConfig) *Driver {
	t.Helper()
	bot, rng := testBot(t, brain)
	d, err := NewDriver(SessionConfig{}, "bot1", bot, rng, t0, NewBrain)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// runStep is what happens at one instant of a session, after what the timer
// did up to it.
type runStep struct {
	at      time.Duration
	events  []Event
	inspect bool
	logout  bool
	done    bool
}

// runResult is what a session showed.
type runResult struct {
	sent      []Sent
	rules     map[string]uint64
	ended     bool
	err       error
	inspected bool
}

func ruleNames() []string {
	var names []string
	for _, r := range playRules {
		names = append(names, r.name)
	}
	return names
}

// runThroughRun plays steps through Brain.Run over a fake clock. It must run
// in a synctest bubble.
func runThroughRun(t *testing.T, burst []Event, steps []runStep) runResult {
	t.Helper()
	reg := botmetrics.NewRegistry(ruleNames()...)
	bot, rng := testBot(t, BrainConfig{Metrics: reg.NewBot()})
	clock := newFakeClock(t0)
	b, err := NewBot(SessionConfig{Clock: clock}, "bot1", "", bot, rng)
	if err != nil {
		t.Fatal(err)
	}
	var res runResult
	var brain *Brain
	out := senderFunc(func(p []byte) error {
		f := Sent{At: clock.Now(), Frame: slices.Clone(p)}
		if brain.deciding {
			f.Rule = brain.decided
		}
		res.sent = append(res.sent, f)
		return nil
	})
	q := NewEvents(eventLimit)
	brain = NewBrain(buildWorld(driverSelf, burst, t0), q, out, clock, b.sessionBrain(nil))
	b.setInSession(true)
	done, logout, errc := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() { errc <- brain.Run(done, logout) }()

	// over takes Run's return, once every goroutine of the bubble is parked.
	over := func() bool {
		synctest.Wait()
		select {
		case err := <-errc:
			res.ended, res.err = true, err
		default:
		}
		return res.ended
	}
	var inspection <-chan Inspection
	for _, s := range steps {
		at := t0.Add(s.at)
		for !over() {
			next, ok := clock.next()
			if !ok || next.After(at) {
				clock.Advance(at.Sub(clock.Now()))
				break
			}
			clock.advanceToNext()
		}
		if over() {
			break
		}
		for _, ev := range s.events {
			if !q.tryPut(ev) {
				t.Fatalf("queue full at %s", s.at)
			}
		}
		if len(s.events) > 0 {
			signal(q.ready)
		}
		if s.inspect {
			if inspection, err = b.Inspect(time.Minute); err != nil {
				t.Fatal(err)
			}
		}
		if s.logout {
			close(logout)
		}
		if s.done {
			close(done)
		}
	}
	if !over() {
		close(done)
		<-errc
	}
	select {
	case <-inspection:
		res.inspected = true
	default:
	}
	res.rules = reg.Collect(t0).Rules
	return res
}

// runThroughDriver plays steps through the driver.
func runThroughDriver(t *testing.T, burst []Event, steps []runStep) runResult {
	t.Helper()
	reg := botmetrics.NewRegistry(ruleNames()...)
	d := testDriver(t, BrainConfig{Metrics: reg.NewBot()})
	d.Enter(t0, driverSelf, burst...)
	var res runResult
	var inspection <-chan Inspection
	for _, s := range steps {
		at := t0.Add(s.at)
		sent, _ := d.PlayUntil(at)
		res.sent = append(res.sent, sent...)
		if ended, _ := d.Ended(); ended {
			break
		}
		var err error
		if len(s.events) > 0 {
			if lost, ok := s.events[0].(connLost); ok {
				err = d.Lost(at, lost.err)
			} else {
				err = d.Events(at, s.events...)
			}
		}
		if s.inspect {
			if inspection, err = d.Bot().Inspect(time.Minute); err != nil {
				t.Fatal(err)
			}
			err = d.Mail(at)
		}
		if s.logout {
			d.Logout(at)
		}
		if s.done {
			d.End(at)
		}
		if errors.Is(err, ErrRefused) {
			t.Fatalf("step at %s: %v", s.at, err)
		}
	}
	res.ended, res.err = d.Ended()
	res.sent = append(res.sent, d.Sent()...)
	select {
	case <-inspection:
		res.inspected = true
	default:
	}
	res.rules = reg.Collect(t0).Rules
	return res
}

// TestDriverMatchesRun plays each history through Run and through the driver:
// the frames, their instants and rules, the rule counters and what Run
// returned agree.
func TestDriverMatchesRun(t *testing.T) {
	hunt := []Event{driverHP, driverMob}
	hit := runStep{events: driverHit}
	tests := []struct {
		name  string
		burst []Event
		steps []runStep
		ended bool
		err   error
	}{
		{"fight, teleport, inspect and logout", hunt, []runStep{
			hit,
			{at: 10 * time.Second, events: []Event{
				MoveToLocation{ObjectID: npcID, Dest: Point{X: 500}},
				MoveToLocation{ObjectID: npcID, Dest: Point{X: 200}},
			}},
			{at: 20 * time.Second, inspect: true},
			{at: 25 * time.Second, events: []Event{TeleportToLocation{ObjectID: selfID, Pos: Point{X: 5000}}}},
			{at: 40 * time.Second, logout: true},
			{at: 41 * time.Second, events: []Event{LeaveWorld{}}},
		}, true, nil},
		{"ServerClose", hunt, []runStep{hit, {at: 5 * time.Second, events: []Event{ServerClose{}}}}, true, ErrServerClose},
		{"connection lost", hunt, []runStep{hit, {at: 5 * time.Second, events: []Event{connLost{err: io.ErrUnexpectedEOF}}}}, true, ErrConnLost},
		{"LeaveWorld unasked", hunt, []runStep{hit, {at: 5 * time.Second, events: []Event{LeaveWorld{}}}}, true, ErrLeftWorld},
		{"logout left unanswered", hunt, []runStep{hit, {at: 5 * time.Second, logout: true}, {at: time.Minute}}, true, ErrLogoutTimeout},
		{"idle past the keepalive, then done", []Event{driverHP}, []runStep{{at: 11 * time.Minute, done: true}}, true, nil},
		{"still playing", hunt, []runStep{hit, {at: 30 * time.Second}}, false, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var want runResult
			synctest.Test(t, func(t *testing.T) { want = runThroughRun(t, tc.burst, tc.steps) })
			got := runThroughDriver(t, tc.burst, tc.steps)
			if want.ended != tc.ended || !errors.Is(want.err, tc.err) {
				t.Fatalf("Run ended %v with %v, want %v with %v", want.ended, want.err, tc.ended, tc.err)
			}
			if got.ended != want.ended || !errors.Is(got.err, tc.err) || errText(got.err) != errText(want.err) {
				t.Errorf("driver ended %v with %v, Run %v with %v", got.ended, got.err, want.ended, want.err)
			}
			if len(want.sent) == 0 {
				t.Fatal("Run sent nothing: the history compares no frame")
			}
			if !slices.EqualFunc(got.sent, want.sent, sameSent) {
				t.Errorf("frames differ\ndriver %s\nRun    %s", sentText(got.sent), sentText(want.sent))
			}
			if !maps.Equal(got.rules, want.rules) {
				t.Errorf("rule counters: driver %v, Run %v", got.rules, want.rules)
			}
			if got.inspected != want.inspected {
				t.Errorf("inspect answered: driver %v, Run %v", got.inspected, want.inspected)
			}
		})
	}
}

func sameSent(a, b Sent) bool {
	return a.At.Equal(b.At) && a.Rule == b.Rule && bytes.Equal(a.Frame, b.Frame)
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// sentText is the frames as "instant opcode rule", for a failure.
func sentText(sent []Sent) []string {
	var s []string
	for _, f := range sent {
		s = append(s, fmt.Sprintf("%s %#02x %q", f.At.Sub(t0), f.Frame[0], f.Rule))
	}
	return s
}

// firstDecision wakes d until a decision writes a frame and returns it.
func firstDecision(t *testing.T, d *Driver) Sent {
	t.Helper()
	for range 20 {
		if _, err := d.Wake(d.Due()); err != nil {
			t.Fatal(err)
		}
		for _, f := range d.Sent() {
			if f.Rule != "" {
				return f
			}
		}
	}
	t.Fatal("no decision wrote a frame")
	return Sent{}
}

// TestDriverMarksDecision: one wake that writes the inspect's frame and the
// decision's marks only the decision's with its rule.
func TestDriverMarksDecision(t *testing.T) {
	probe := testDriver(t, BrainConfig{})
	probe.Enter(t0, driverSelf, driverHP, driverMob)
	if err := probe.Events(t0, driverHit...); err != nil {
		t.Fatal(err)
	}
	first := firstDecision(t, probe)

	d := testDriver(t, BrainConfig{})
	d.Enter(t0, driverSelf, driverHP, driverMob)
	if err := d.Events(t0, driverHit...); err != nil {
		t.Fatal(err)
	}
	if sent, err := d.PlayUntil(first.At.Add(-time.Nanosecond)); err != nil || len(sent) != 0 {
		t.Fatalf("before the first decision: sent %s, err %v", sentText(sent), err)
	}
	if !d.Due().Equal(first.At) {
		t.Fatalf("due at %s, want %s", d.Due().Sub(t0), first.At.Sub(t0))
	}
	if _, err := d.Bot().Inspect(time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := d.Mail(first.At); err != nil {
		t.Fatal(err)
	}
	rule, err := d.Wake(d.Due())
	if err != nil {
		t.Fatal(err)
	}
	sent := d.Sent()
	if len(sent) != 2 || rule != first.Rule || sent[0].Rule != "" || sent[1].Rule != rule {
		t.Fatalf("wake %q sent %s, want the ItemList with no rule and the decision's %q", rule, sentText(sent), first.Rule)
	}
}

// TestDriverRefuses checks the calls no session could make, and that each
// leaves the session as it was.
func TestDriverRefuses(t *testing.T) {
	tooMany := make([]Event, eventLimit+1)
	for i := range tooMany {
		tooMany[i] = ActionFailed{}
	}
	tests := []struct {
		name string
		call func(d *Driver) error
	}{
		{"events after Due", func(d *Driver) error { return d.Events(d.Due().Add(time.Nanosecond), ActionFailed{}) }},
		{"a wake before Due", func(d *Driver) error {
			_, err := d.Wake(d.Due().Add(-time.Nanosecond))
			return err
		}},
		{"time going back", func(d *Driver) error { return d.OffSchedule().Events(t0.Add(-time.Second), ActionFailed{}) }},
		{"mail with none queued", func(d *Driver) error { return d.Mail(t0) }},
		{"no verdict", func(d *Driver) error { return d.Verdict(t0) }},
		{"more events than the queue holds", func(d *Driver) error { return d.Events(t0, tooMany...) }},
		{"a skip of a frame that decodes", func(d *Driver) error { return d.Skipped(t0, []byte{opcode.GameServerLeaveWorld}) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := testDriver(t, BrainConfig{})
			if _, err := d.Wake(t0); !errors.Is(err, ErrRefused) {
				t.Fatalf("Wake before Enter = %v, want ErrRefused", err)
			}
			d.Enter(t0, driverSelf, driverHP)
			due := d.Due()
			if err := tc.call(d); !errors.Is(err, ErrRefused) {
				t.Fatalf("got %v, want ErrRefused", err)
			}
			if ended, _ := d.Ended(); ended || !d.Due().Equal(due) || len(d.Sent()) != 0 {
				t.Fatal("a refused call moved the session")
			}
		})
	}
}

// TestDriverOffSchedule: a spec that means it makes a history Run cannot, for
// one arm.
func TestDriverOffSchedule(t *testing.T) {
	d := testDriver(t, BrainConfig{})
	d.Enter(t0, driverSelf, driverHP)
	if _, err := d.OffSchedule().Wake(t0); err != nil {
		t.Fatalf("an early wake meant = %v", err)
	}
	late := d.Due().Add(time.Second)
	if err := d.OffSchedule().Events(late, ActionFailed{}); err != nil {
		t.Fatalf("late events meant = %v", err)
	}
	if err := d.Events(d.Due().Add(time.Second), ActionFailed{}); !errors.Is(err, ErrRefused) {
		t.Fatalf("the next late events = %v, want ErrRefused", err)
	}
}

// TestDriverEnds checks that each end of a session runs what Run defers, and
// that every later arm is refused.
func TestDriverEnds(t *testing.T) {
	tests := []struct {
		name string
		end  func(t *testing.T, d *Driver) error
		want error
	}{
		{"done", func(_ *testing.T, d *Driver) error { d.End(t0); _, err := d.Ended(); return err }, nil},
		{"lost", func(_ *testing.T, d *Driver) error { return d.Lost(t0, io.EOF) }, ErrConnLost},
		{"ServerClose", func(_ *testing.T, d *Driver) error { return d.Events(t0, ServerClose{}) }, ErrServerClose},
		{"a ServerClose in a bad layout", func(_ *testing.T, d *Driver) error {
			return d.Skipped(t0, []byte{opcode.GameServerServerClose, 1})
		}, ErrServerClose},
		{"the Logout's answer", func(t *testing.T, d *Driver) error {
			d.Logout(t0)
			if _, err := d.PlayUntil(t0); err != nil {
				t.Fatal(err)
			}
			return d.Events(t0, LeaveWorld{})
		}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			claims := NewPartyClaims()
			d := testDriver(t, BrainConfig{PartyClaims: claims})
			d.Enter(t0, driverSelf, driverHP)
			if !claims.claim("Leader", selfID, t0) {
				t.Fatal("claim refused on an empty table")
			}
			// Behind the mail in the brain's hands: the end answers it.
			reply, err := d.Bot().Inspect(time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			if err := d.Mail(t0); err != nil {
				t.Fatal(err)
			}
			if err := tc.end(t, d); !errors.Is(err, tc.want) {
				t.Fatalf("ended with %v, want %v", err, tc.want)
			}
			if ended, err := d.Ended(); !ended || !errors.Is(err, tc.want) {
				t.Fatalf("Ended = %v, %v, want true, %v", ended, err, tc.want)
			}
			if got := claims.Held(); got != 0 {
				t.Errorf("%d leaders held after the end, want 0", got)
			}
			select {
			case <-reply:
			default:
				t.Error("the inspect is not answered")
			}
			if _, err := d.Bot().Inspect(time.Minute); !errors.Is(err, ErrOffline) {
				t.Errorf("Inspect after the end = %v, want ErrOffline", err)
			}
			d.Logout(t0)
			d.End(t0)
			_, wakeErr := d.Wake(t0)
			for _, err := range []error{wakeErr, d.Events(t0, ActionFailed{}), d.Mail(t0), d.Verdict(t0), d.Lost(t0, io.EOF)} {
				if !errors.Is(err, ErrRefused) {
					t.Errorf("an arm after the end = %v, want ErrRefused", err)
				}
			}
			if !d.Due().IsZero() {
				t.Errorf("due at %s after the end", d.Due())
			}
		})
	}
}

// TestDriverLogoutOnce: a second Logout does nothing, and the limit counts
// from the first.
func TestDriverLogoutOnce(t *testing.T) {
	d := testDriver(t, BrainConfig{})
	d.Enter(t0, driverSelf, driverHP)
	d.Logout(t0)
	sent, err := d.PlayUntil(t0.Add(time.Second))
	if err != nil || len(sent) != 1 || sent[0].Frame[0] != opcode.GameClientLogout || sent[0].Rule != "" {
		t.Fatalf("after Logout sent %s, err %v, want one Logout with no rule", sentText(sent), err)
	}
	due := d.Due()
	d.Logout(t0.Add(time.Second))
	if !d.Due().Equal(due) {
		t.Fatalf("a second Logout moved the timer to %s", d.Due().Sub(t0))
	}
	if _, err := d.PlayUntil(t0.Add(time.Minute)); !errors.Is(err, ErrLogoutTimeout) {
		t.Fatalf("PlayUntil = %v, want ErrLogoutTimeout", err)
	}
}

// TestDriverReconnect: a command sent between sessions waits for the next
// one, and the chat log, the valuables and the project outlast a session.
func TestDriverReconnect(t *testing.T) {
	d := testDriver(t, BrainConfig{})
	d.Enter(t0, driverSelf, driverHP)
	chat, ledger, projects := d.brain.cfg.chat, d.brain.cfg.valuables, d.brain.cfg.projects
	if err := d.Lost(t0, io.EOF); !errors.Is(err, ErrConnLost) {
		t.Fatalf("Lost = %v", err)
	}
	answer, err := d.Bot().Command(Command{Kind: CommandStay})
	if err != nil {
		t.Fatal(err)
	}
	again := t0.Add(time.Minute)
	d.Enter(again, driverSelf, driverHP)
	if d.brain.cfg.chat != chat || d.brain.cfg.valuables != ledger || d.brain.cfg.projects != projects {
		t.Error("the reconnect dropped the chat log, the valuables or the project")
	}
	if ended, err := d.Ended(); ended || err != nil {
		t.Fatalf("Ended = %v, %v in the second session", ended, err)
	}
	if err := d.Mail(again); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-answer:
		if err != nil {
			t.Fatalf("stay answered %v", err)
		}
	default:
		t.Fatal("the queued command is not answered")
	}
}

// TestDriverVerdict: a GM's tell waits for the database check, which the
// verdict arm runs; a hold then decides with no frame.
func TestDriverVerdict(t *testing.T) {
	clock := newFakeClock(t0)
	authority := NewAuthority(AuthorityConfig{
		Lookup: newFakeLevels(map[int32]levelRow{pcID: {level: 7}}), MinLevel: 7, Clock: clock,
	})
	bot, rng := testBot(t, BrainConfig{Authority: authority})
	d, err := NewDriver(SessionConfig{Clock: clock}, "bot1", bot, rng, t0, NewBrain)
	if err != nil {
		t.Fatal(err)
	}
	d.Enter(t0, driverSelf, driverHP, CharInfo{ObjectID: pcID, Name: "GM", Pos: Point{X: 2000}, RunSpeed: 100, WalkSpeed: 50, Running: true})
	if err := d.Events(t0, whisper(pcID, "GM", "stay")); err != nil {
		t.Fatal(err)
	}
	if d.brain.orders.stay {
		t.Fatal("obeyed before the check")
	}
	if err := d.Verdict(t0); err != nil {
		t.Fatal(err)
	}
	var holds int
	for range 10 {
		rule, err := d.Wake(d.Due())
		if err != nil {
			t.Fatal(err)
		}
		if rule == "stay" && len(d.Sent()) == 0 {
			holds++
		}
	}
	if !d.brain.orders.stay || holds == 0 {
		t.Fatalf("stay %v, %d holds by rule stay", d.brain.orders.stay, holds)
	}
}

// TestDriverSkipped: a frame that fails to decode is dropped and counted, and
// the session plays on.
func TestDriverSkipped(t *testing.T) {
	reg := botmetrics.NewRegistry()
	d := testDriver(t, BrainConfig{Metrics: reg.NewBot()})
	d.Enter(t0, driverSelf, driverHP)
	if err := d.Skipped(t0, packet(opcode.GameServerStopMove, int32(1))); err != nil {
		t.Fatal(err)
	}
	var skipped uint64
	for _, n := range reg.Collect(t0).DecodeErrors {
		skipped += n
	}
	if ended, _ := d.Ended(); ended || skipped != 1 {
		t.Fatalf("ended %v, %d decode errors, want false, 1", ended, skipped)
	}
}

// next is when the earliest armed timer fires.
func (c *fakeClock) next() (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var next time.Time
	for _, t := range c.timers {
		if t.active && (next.IsZero() || t.when.Before(next)) {
			next = t.when
		}
	}
	return next, !next.IsZero()
}
