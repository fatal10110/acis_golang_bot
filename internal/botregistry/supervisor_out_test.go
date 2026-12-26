package botregistry

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// records is a slog.Handler keeping every record.
type records struct {
	mu   sync.Mutex
	recs []slog.Record
}

func (l *records) Enabled(context.Context, slog.Level) bool { return true }
func (l *records) WithAttrs([]slog.Attr) slog.Handler       { return l }
func (l *records) WithGroup(string) slog.Handler            { return l }

func (l *records) Handle(_ context.Context, r slog.Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.recs = append(l.recs, r.Clone())
	return nil
}

// find returns the records of msg.
func (l *records) find(msg string) []slog.Record {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []slog.Record
	for _, r := range l.recs {
		if r.Message == msg {
			out = append(out, r)
		}
	}
	return out
}

// attr is r's attribute key as text, "" without one.
func attr(r slog.Record, key string) string {
	var v string
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == key {
			v = a.Value.String()
			return false
		}
		return true
	})
	return v
}

// withLog makes the supervisor log into l.
func withLog(l *records) func(*Config) {
	return func(c *Config) { c.Log = slog.New(l) }
}

// watchTick moves the clock on by d and returns once the supervisor ran
// watchWorld for it: it re-arms the watch timer after. It does not wait for
// another timer that falls due at the same clock reading.
func (h *harness) watchTick(t *testing.T, d time.Duration) {
	t.Helper()
	h.list(t) // Run set the timer before it served this request.
	wt := h.sup.watch.(*fakeTimer)
	h.clock.Advance(d)
	for range 10000 {
		h.clock.mu.Lock()
		armed := wt.active
		h.clock.mu.Unlock()
		if armed {
			return
		}
		h.list(t)
	}
	t.Fatal("watchWorld never ran")
}

func TestOut(t *testing.T) {
	online := func(account string, run RunState, reason string) Status {
		return Status{Bot: Bot{Account: account, Online: true, StopReason: reason}, Run: run}
	}
	l := []Status{
		online("hz1", RunActive, ""),
		online("hz2", RunStopping, ""),
		{Bot: Bot{Account: "hz3", StopReason: "account in use"}},
		online("hz4", RunCoolingDown, "repeated aborts"),
		online("hz5", RunHalted, "all logins halted"),
		online("hz6", RunHalted, "all logins halted"),
		online("hz7", RunNone, ""),
	}
	want := []OutReason{
		{Run: RunHalted, Reason: "all logins halted", Bots: 2},
		{Run: RunCoolingDown, Reason: "repeated aborts", Bots: 1},
		{Run: RunNone, Reason: "no run", Bots: 1},
	}
	if got := Out(l); !slices.Equal(got, want) {
		t.Fatalf("Out = %+v, want %+v", got, want)
	}
}

// TestSupervisorOutAlarm is #847's record: the breaker ends every bot while
// it reconnects, and the swarm stays out with nothing in the log. Past
// OutAlarm with no bot in the world the supervisor logs one Error naming
// how many bots are out and why, the breaker's cause included; once a bot
// is back it says so, and a later outage alarms again.
func TestSupervisorOutAlarm(t *testing.T) {
	logs := &records{}
	clock := newClock()
	h := startSupervisor(t, openPanel(t, t.TempDir()), clock, 3, withLog(logs))
	var runs []*fakeRun
	for range 3 {
		_, r := h.create(t, "town", nil)
		runs = append(runs, r)
	}
	h.handOver(t, "hz1", newFakeBot("Hz1"))
	// In the world past OutAlarm: no alarm.
	for range int(DefaultOutAlarm/WatchTick) + 1 {
		h.watchTick(t, WatchTick)
	}
	if got := logs.find("no bot in the world"); len(got) != 0 {
		t.Fatalf("alarm with a bot in the world: %v", got)
	}

	h.gate.Halt(errors.New("account hz2: login: LoginFail reason 0x03"))
	for _, r := range runs {
		r.end <- h.gate.Err()
	}
	for _, a := range []string{"hz1", "hz2", "hz3"} {
		h.settle(t, a, RunActive)
	}
	for _, r := range logs.find("bot ended") {
		if r.Level != slog.LevelWarn || attr(r, "then") != "waits for resume logins" {
			t.Fatalf("halted end logged %s %q, want a warning naming resume logins", r.Level, attr(r, "then"))
		}
	}
	for range int(DefaultOutAlarm/WatchTick) - 1 {
		h.watchTick(t, WatchTick)
	}
	if got := logs.find("no bot in the world"); len(got) != 0 {
		t.Fatalf("alarm before OutAlarm: %v", got)
	}
	// OutAlarm after the last tick that saw a bot in the world; once.
	h.watchTick(t, WatchTick)
	h.watchTick(t, time.Hour)
	alarms := logs.find("no bot in the world")
	if len(alarms) != 1 {
		t.Fatalf("%d alarms, want 1", len(alarms))
	}
	a := alarms[0]
	if a.Level != slog.LevelError || attr(a, "out") != "3" || attr(a, "online") != "3" ||
		!strings.Contains(attr(a, "reasons"), "3 halted: "+botclient.ErrLoginsHalted.Error()) ||
		!strings.Contains(attr(a, "breaker"), "LoginFail reason 0x03") {
		t.Fatalf("alarm %s %q: out %s online %s reasons %q breaker %q", a.Level, a.Message, attr(a, "out"), attr(a, "online"), attr(a, "reasons"), attr(a, "breaker"))
	}

	if err := h.sup.ResumeLogins(t.Context()); err != nil {
		t.Fatal(err)
	}
	back := map[string]*fakeRun{}
	for range 3 {
		r := h.next(t)
		back[r.Account] = r
	}
	h.handOver(t, "hz2", newFakeBot("Hz2"))
	h.watchTick(t, WatchTick)
	if got := logs.find("a bot is back in the world"); len(got) != 1 {
		t.Fatalf("%d back records, want 1", len(got))
	}

	// Running but out of the world (reconnecting) counts as out too. The
	// drop comes between two ticks. The first tick after it only reaches the
	// next tick boundary, so the alarm tick (OutAlarm after the last tick
	// that saw a bot) falls half a tick before the cool-down ends: the
	// alarm is logged first. The last tick then makes the cool-down timer
	// and the watch timer due at one clock reading and the supervisor takes
	// them in no defined order, so the test takes the restarted run (wake
	// logs the restart before it starts the run) before it counts records.
	h.clock.Advance(WatchTick / 2)
	back["hz2"].end <- botclient.ErrRepeatedAborts
	h.settle(t, "hz2", RunActive)
	h.watchTick(t, WatchTick/2)
	for range int(DefaultOutAlarm/WatchTick) - 1 {
		h.watchTick(t, WatchTick)
	}
	h.watchTick(t, WatchTick) // the cool-down ends
	restarted := h.next(t)
	alarms = logs.find("no bot in the world")
	if len(alarms) != 2 || attr(alarms[1], "running") != "2" || !strings.Contains(attr(alarms[1], "reasons"), "1 cooling down: "+botclient.ErrRepeatedAborts.Error()) {
		t.Fatalf("second outage: %d alarms, last running %q reasons %q", len(alarms), attr(alarms[len(alarms)-1], "running"), attr(alarms[len(alarms)-1], "reasons"))
	}
	// The cool-down restart is logged.
	if got := logs.find("bot restarts after its cool-down"); len(got) != 1 || attr(got[0], "account") != "hz2" {
		t.Fatalf("cool-down restarts %v", got)
	}
	h.stop(t, back["hz1"], back["hz3"], restarted)
}

func TestSupervisorEndLogs(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		wantLevel slog.Level
		wantThen  string
		// runsOn: the supervisor starts a run at once (a restart or the
		// next account) instead of settling the bot.
		runsOn bool
	}{
		{name: "commanded logout", err: botclient.ErrCommandedLogout, wantLevel: slog.LevelInfo, wantThen: "stays offline"},
		{name: "send guard stop", err: guardStop(), wantLevel: slog.LevelError, wantThen: "stays offline: send guard stop; a person may spawn it"},
		{name: "repeated aborts", err: botclient.ErrRepeatedAborts, wantLevel: slog.LevelWarn, wantThen: "restarts after the cool-down"},
		{name: "account taken", err: botclient.ErrAccountTaken, wantLevel: slog.LevelWarn, wantThen: "stays offline"},
		{name: "halted, breaker reset since", err: botclient.ErrLoginsHalted, wantLevel: slog.LevelWarn, wantThen: "restarts: the breaker was reset since", runsOn: true},
		{name: "account has characters", err: botclient.ErrAccountHasCharacters, wantLevel: slog.LevelWarn, wantThen: "moves to the next account", runsOn: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := &records{}
			h := startSupervisor(t, openPanel(t, t.TempDir()), newClock(), 3, withLog(logs))
			_, r := h.create(t, "town", nil)
			r.end <- tt.err
			var live []*fakeRun
			if tt.runsOn {
				live = append(live, h.next(t))
			} else {
				h.settle(t, "hz1", RunActive)
			}
			got := logs.find("bot ended")
			if len(got) != 1 || got[0].Level != tt.wantLevel || attr(got[0], "then") != tt.wantThen || !strings.Contains(attr(got[0], "err"), tt.err.Error()) {
				t.Fatalf("bot ended records %v, want one at %s then %q", got, tt.wantLevel, tt.wantThen)
			}
			h.stop(t, live...)
		})
	}
}
