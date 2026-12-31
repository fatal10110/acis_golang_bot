package brain

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// lateRig is a rig with metrics and a log. The log is read once the brain's
// goroutine is done.
func lateRig(t *testing.T) (*rig, *botmetrics.Registry, *bytes.Buffer) {
	t.Helper()
	reg, logged := botmetrics.NewRegistry(), &bytes.Buffer{}
	r := newRig(t, func(cfg *botclient.BrainConfig) {
		cfg.Metrics = reg.NewBot()
		cfg.SetLog(slog.New(slog.NewTextHandler(logged, nil)).With("account", "acc1"))
		cfg.Tick, cfg.TickJitter = time.Second, time.Nanosecond
	})
	return r, reg, logged
}

// lines are the late-wakeup lines of a log.
func lines(logged *bytes.Buffer) []string {
	var out []string
	for _, l := range strings.Split(logged.String(), "\n") {
		if strings.Contains(l, `msg="bot woke late"`) {
			out = append(out, l)
		}
	}
	return out
}

func wantLine(t *testing.T, logged *bytes.Buffer, attrs ...string) {
	t.Helper()
	got := lines(logged)
	if len(got) != 1 {
		t.Fatalf("late-wakeup lines = %q, want one", got)
	}
	for _, a := range attrs {
		if !strings.Contains(got[0]+" ", " "+a+" ") {
			t.Errorf("line %q lacks %s", got[0], a)
		}
	}
}

// TestSpecLoopLateWakeupLine runs the loop with an arm that holds the brain
// for long: the line names the account, the deadline, the arm that held it
// and how long it took. A wakeup at the warn threshold gets none.
func TestSpecLoopLateWakeupLine(t *testing.T) {
	const tick = time.Second // plus at most 1 ns of jitter
	tests := []struct {
		name string
		// held is how long the first decision holds the brain, verdict how
		// long the verdict sent before it does, start how long the session's
		// start does.
		held, verdict, start time.Duration
		attrs                []string
	}{
		{
			name: "a long decision", held: time.Minute,
			attrs: []string{"account=acc1", "deadline=tick", "arm=timer", "rule=rule", "arm_took=1m0s", "swim_wait=2s", "swim_search=3s"},
		},
		{
			name: "a long verdict", verdict: time.Minute,
			attrs: []string{"account=acc1", "deadline=tick", "arm=verdict", `rule=""`, "arm_took=1m0s"},
		},
		{
			name: "a long start", start: time.Minute,
			attrs: []string{"account=acc1", "deadline=tick", "arm=start", "arm_took=1m0s"},
		},
		{name: "at the threshold", held: tick + botmetrics.WakeWarnThreshold},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, reg, logged := lateRig(t)
			decided := make(chan struct{}, 4)
			calls := 0
			r.b.decide = func(time.Time) (string, botclient.Action) {
				if calls++; calls == 1 {
					r.clock.Advance(tc.held)
				}
				decided <- struct{}{}
				return "rule", botclient.Action{}
			}
			r.b.verdict = func(botclient.Verdict, time.Time) { r.clock.Advance(tc.verdict) }
			r.b.starts = append(r.b.starts, func(time.Time) { r.clock.Advance(tc.start) })
			// Each arm takes the times of its own swim searches.
			swims := 0
			r.b.swimTimes = func() (time.Duration, time.Duration) {
				if swims++; swims == 2 && tc.held >= time.Minute {
					return 2 * time.Second, 3 * time.Second
				}
				return 0, 0
			}
			done := make(chan struct{})
			res := r.run(done, nil)
			<-r.clock.armed
			if tc.start > 0 {
				// The first timer is due as the start ends.
				<-decided
			} else if tc.verdict > 0 {
				// The verdict arm runs past the first tick, then the timer's.
				r.b.verdicts <- botclient.Verdict{}
				<-decided
			} else {
				r.clock.Advance(2 * time.Second)
				<-decided
				<-decided
			}
			close(done)
			if err := <-res; err != nil {
				t.Fatalf("Run = %v, want nil", err)
			}
			if tc.attrs == nil {
				if got := lines(logged); len(got) != 0 {
					t.Fatalf("late-wakeup lines = %q, want none", got)
				}
				return
			}
			wantLine(t, logged, tc.attrs...)
			if got := time.Duration(reg.Collect(t0).WakeLagMicros.Max) * time.Microsecond; got < 50*time.Second {
				t.Errorf("latest wakeup = %v, want the held minute counted", got)
			}
		})
	}
}

// loopSteps runs the arms in the order a test gives, with Run's bookkeeping,
// where the select's choice between two ready arms must be the test's.
type loopSteps struct {
	t   *testing.T
	r   *rig
	due time.Time
}

func newLoopSteps(t *testing.T, r *rig) *loopSteps {
	r.b.start(t0)
	r.b.ran(armStart, t0, time.Time{})
	return &loopSteps{t: t, r: r, due: r.b.due()}
}

func (l *loopSteps) events(evs ...botclient.Event) {
	l.t.Helper()
	now := l.r.clock.Now()
	if err := l.r.b.queueArm(evs, now); err != nil {
		l.t.Fatal(err)
	}
	l.r.b.ran(armEvents, now, l.due)
	l.due = l.r.b.due()
}

// timer waits for the timer's time, when it is still ahead, and runs its arm.
func (l *loopSteps) timer() {
	l.t.Helper()
	if d := l.due.Sub(l.r.clock.Now()); d > 0 {
		l.r.clock.Advance(d)
	}
	now := l.r.clock.Now()
	if _, err := l.r.b.timerArm(nil, now, l.due); err != nil {
		l.t.Fatal(err)
	}
	l.r.b.ran(armTimer, now, l.due)
	l.due = l.r.b.due()
}

// TestSpecLoopLateWakeupHidden is a deadline hidden by the landing's clamp:
// a reaction armed during the wait comes out already past at the UserInfo
// that ends it, and no wakeup is late for it.
func TestSpecLoopLateWakeupHidden(t *testing.T) {
	r, reg, logged := lateRig(t)
	n := r.decisions(botclient.Action{})
	l := newLoopSteps(t, r)
	l.events(botclient.TeleportToLocation{ObjectID: self})
	l.timer() // Appearing
	l.events(botclient.StatusUpdate{ObjectID: self})
	r.clock.Advance(4500 * time.Millisecond)
	l.events(botclient.UserInfo{})
	if !l.due.Before(r.clock.Now().Add(-3 * time.Second)) {
		t.Fatalf("due = %v at %v, want the reaction armed during the landing", l.due, r.clock.Now())
	}
	l.timer()
	if *n != 1 {
		t.Fatalf("decisions = %d, want the one the landing held", *n)
	}
	if got := reg.Collect(t0).WakeLagMicros.Max; got != 0 {
		t.Errorf("latest wakeup = %dus late, want none", got)
	}
	if got := lines(logged); len(got) != 0 {
		t.Errorf("late-wakeup lines = %q", got)
	}
}

// TestSpecLoopLateWakeupOverdue is a timer that stands due while another arm
// wins the select: the time it stood due is counted, though the event moves
// the deadline later.
func TestSpecLoopLateWakeupOverdue(t *testing.T) {
	r, reg, logged := lateRig(t)
	r.decisions(botclient.Action{})
	l := newLoopSteps(t, r)
	r.clock.Advance(l.due.Sub(t0) + 10*time.Second)
	l.events(botclient.StatusUpdate{ObjectID: self})
	if !l.due.After(r.clock.Now()) {
		t.Fatalf("due = %v at %v, want the event's reaction ahead", l.due, r.clock.Now())
	}
	// A second arm before the timer's adds nothing: nothing was due.
	l.events(botclient.UserInfo{})
	l.timer()
	wantLine(t, logged, "late=10s", "deadline=react", "arm=events")
	if got := reg.Collect(t0).WakeLagMicros.Max; got != (10 * time.Second).Microseconds() {
		t.Errorf("latest wakeup = %dus late, want 10s", got)
	}

	// The next wakeup owes nothing of it, nor does the one after a timer that
	// itself ran late.
	l.timer()
	r.clock.Advance(l.due.Sub(r.clock.Now()) + 3*time.Second)
	l.timer()
	l.timer()
	if got := reg.Collect(t0).WakeLagMicros; got.Count != 4 || got.Sum != uint64((13*time.Second).Microseconds()) {
		t.Errorf("wake lag = %+v, want 10s and 3s late in four wakeups", got)
	}
}

// TestSpecLoopLateWakeupLongestArm names the longest arm since the timer's
// last, not the short one that ran just before the late wakeup; the next line
// names its own.
func TestSpecLoopLateWakeupLongestArm(t *testing.T) {
	r, _, logged := lateRig(t)
	r.decisions(botclient.Action{})
	r.b.before = func(ev botclient.Event) []handler {
		if _, ok := ev.(botclient.Die); !ok {
			return nil
		}
		return []handler{func(botclient.Event, time.Time) { r.clock.Advance(30 * time.Second) }}
	}
	l := newLoopSteps(t, r)
	l.timer() // a decision, whose rule is no other arm's
	l.events(botclient.Die{ObjectID: self})
	l.events(botclient.UserInfo{})
	l.timer()
	wantLine(t, logged, "arm=events", "arm_took=30s", `rule=""`)

	logged.Reset()
	r.clock.Advance(botmetrics.WakeWarnEvery)
	l.timer() // late by the wait just made
	wantLine(t, logged, "arm=timer", "arm_took=0s", "rule=rule")
}

// TestLoopDeadlineNames names every deadline the timer can be set for.
func TestLoopDeadlineNames(t *testing.T) {
	due := func(at time.Time) func() (time.Time, bool) {
		return func() (time.Time, bool) { return at, true }
	}
	tests := []struct {
		want  string
		setup func(b *Brain)
	}{
		{"tick", func(*Brain) {}},
		{"react", func(b *Brain) { b.reactAt = at(time.Millisecond) }},
		{"landing", func(b *Brain) { b.landingUntil = at(5 * time.Second) }},
		{"walk", func(b *Brain) { b.wakes = []wakeSource{{name: "walk", due: due(t0)}} }},
		{"logout-answer", func(b *Brain) { b.logout.Pending, b.logout.deadline = true, at(time.Second) }},
		{"logout-retry", func(b *Brain) { b.logout.Requested, b.logout.retryAt = true, t0 }},
		{"keepalive", func(b *Brain) { b.nextTick = at(botclient.KeepaliveAfter + time.Second) }},
		{"logout-limit", func(b *Brain) { b.logout.giveUpAt = t0 }},
		{"inspect", func(b *Brain) { b.loopDue = append(b.loopDue, due(t0)) }},
	}
	for _, tc := range tests {
		r := newRig(t, nil)
		r.b.start(t0)
		tc.setup(r.b)
		if _, got := r.b.deadline(); got != tc.want {
			t.Errorf("deadline = %q, want %q", got, tc.want)
		}
	}
}

// TestLoopWakeSourcesNamed: each feature's wake source has a name of its own
// for the late-wakeup line, and the walk gives the line its swim times.
func TestLoopWakeSourcesNamed(t *testing.T) {
	var cfg botclient.BrainConfig
	for _, f := range namesAll(t) {
		cfg.Persona.Features |= 1 << f
	}
	cfg.Ground, cfg.Market = botclient.NewGroundClaims(), botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 4, 0)
	cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{}}, botclient.SupplyConfig{})
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	b := newBrain(w, botclient.NewEvents(8), newRecorder(), newFakeClock(t0), cfg, layered(features()))
	seen := map[string]bool{}
	for _, w := range b.wakes {
		if w.name == "" || seen[w.name] {
			t.Errorf("wake source named %q, want a name of its own", w.name)
		}
		seen[w.name] = true
	}
	for _, name := range []string{"walk", "follow", "defend", "strand", "buffer", "chat", "whisper"} {
		if !seen[name] {
			t.Errorf("no wake source %q", name)
		}
	}
	if b.swimTimes == nil {
		t.Error("the walk gives no swim times")
	}
}
