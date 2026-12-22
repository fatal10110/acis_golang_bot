package brain

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// The kernel contracts on the new brain (docs/new-brain.md section 3; BT4 of
// docs/composition.md: #1088 orders, #1089 limits, #1090 sessions, #1091 what
// the process reads) as far as the kernel alone decides them. The spec suite
// runs the specs a brain's features allow (internal/botclient,
// spec_brains*_test.go): with no feature written, the specs whose frames come
// from a rule do not run on this brain. What the kernel alone owes is proven
// here and in the files named in contractProofs, which the suite holds to.

// contractProofs maps each contract row to the tests of this package that
// prove it for the kernel alone.
var contractProofs = []struct {
	row    string
	proofs []string
}{
	{"#1088 handle before and after World.Apply, the switch's orders, the record", []string{
		"TestEventsOrder", "TestEventsOrderProofs", "TestEventsAroundApply", "TestEventsRecord", "TestLoopEventLists", "TestLoopEventTail",
	}},
	{"#1088 decide's calls before the first rule, the filters, the player-town call", []string{
		"TestRulesCallsRunInOrder", "TestRulesFiltersAreComputedAfterTheTableAndTheCalls", "TestRulesPlayerTownRunsWhateverTheBufferSays",
	}},
	{"#1088 send: the pacer and the writer before the sent list", []string{"TestSendHooksFollowTheFrame", "TestLoopSend"}},
	{"#1089 the limits: every frame through the one send, under the present pacer", []string{
		"TestLoopSend", "TestLoopKeepalive", "TestLoopLogout", "TestContractsEveryFrameIsPaced",
	}},
	{"#1090 how a session ends and what it releases", []string{
		"TestLoopEnds", "TestLoopEndStopsTheBatch", "TestLoopRunReleasesBeforeItReturns", "TestLoopRunLogoutNeverAnswered",
		"TestLoopRunLoggedOutReturnsNil", "TestLoopRunFailedSendEndsTheSession", "TestContractsSessionEnds", "TestContractsFinish",
	}},
	{"#1091 what the process reads: the kernel's counters", []string{"TestContractsMetrics", "TestLoopDecodeSkipped"}},
}

// TestContractsProofsExist holds contractProofs to the tests of the package,
// so a renamed proof fails here.
func TestContractsProofsExist(t *testing.T) {
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, file := range files {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil {
				have[fn.Name.Name] = true
			}
		}
	}
	for _, c := range contractProofs {
		for _, name := range c.proofs {
			if !have[name] {
				t.Errorf("%s: proof %s is not a test of the package", c.row, name)
			}
		}
	}
}

// TestContractsFeatureTags holds every feature of the table to the tags its
// specs carry, which the suite reads (Tags) to register them: a feature with
// none would have its specs left out of the new brain.
func TestContractsFeatureTags(t *testing.T) {
	for _, e := range features() {
		if len(e.tags) == 0 {
			t.Errorf("feature %s has no spec tag", e.feature)
		}
	}
	if len(features()) == 0 && len(Tags()) != 0 {
		t.Errorf("Tags = %q with no feature", Tags())
	}
}

// arms steps a rig's brain through the arms the spec driver calls, as Run
// would call them.
type arms struct {
	r   *rig
	now time.Time
}

// logout asks for the Logout and plays until it is out.
func (a *arms) logout(t *testing.T) {
	t.Helper()
	a.r.b.RequestLogout(a.now)
	if _, end, err := a.wake(t); end || err != nil {
		t.Fatalf("the Logout's wake ended the session: %v", err)
	}
	if a.r.out.count() != 1 {
		t.Fatalf("%d frames after the Logout's wake, want the Logout", a.r.out.count())
	}
}

// wake moves the time to Due and fires the timer arm.
func (a *arms) wake(t *testing.T) (string, bool, error) {
	t.Helper()
	due := a.r.b.Due()
	a.now = due
	a.r.clock.Advance(due.Sub(a.r.clock.Now()))
	return a.r.b.TimerArm(due, due)
}

// TestContractsSessionEnds is the table of ends of #1090 for the kernel alone,
// through the arms: what Run returns for each, as the spec suite's table
// holds it for a brain with the orders feature.
func TestContractsSessionEnds(t *testing.T) {
	tests := []struct {
		name string
		end  func(t *testing.T, a *arms) (bool, error)
		want error
	}{
		{"the bot's own logout", func(t *testing.T, a *arms) (bool, error) {
			a.logout(t)
			return a.r.b.QueueArm([]botclient.Event{botclient.LeaveWorld{}}, a.now)
		}, nil},
		{"a GM's logout", func(t *testing.T, a *arms) (bool, error) {
			// The orders feature emits the logout order; the kernel takes it.
			a.r.b.logoutOrdered(facts.LogoutOrdered{Commanded: true}, a.now)
			if _, end, err := a.wake(t); end || err != nil {
				t.Fatalf("wake ended the session: %v", err)
			}
			return a.r.b.QueueArm([]botclient.Event{botclient.LeaveWorld{}}, a.now)
		}, botclient.ErrCommandedLogout},
		{"ServerClose", func(t *testing.T, a *arms) (bool, error) {
			return a.r.b.QueueArm([]botclient.Event{botclient.ServerClose{}}, a.now)
		}, botclient.ErrServerClose},
		{"a LeaveWorld nobody asked for", func(t *testing.T, a *arms) (bool, error) {
			return a.r.b.QueueArm([]botclient.Event{botclient.LeaveWorld{}}, a.now)
		}, botclient.ErrLeftWorld},
		// The cause the error wraps cannot be built outside botclient; the
		// spec of it runs on this brain through the driver.
		{"the reader losing the connection", func(t *testing.T, a *arms) (bool, error) {
			return a.r.b.QueueArm([]botclient.Event{botclient.ConnLost{}}, a.now)
		}, botclient.ErrConnLost},
		{"a logout never answered", func(t *testing.T, a *arms) (bool, error) {
			a.logout(t)
			_, end, err := a.wake(t)
			return end, err
		}, botclient.ErrLogoutTimeout},
		{"a frame that does not go out", func(t *testing.T, a *arms) (bool, error) {
			a.r.out.err = errors.New("write failed")
			a.r.b.RequestLogout(a.now)
			_, end, err := a.wake(t)
			return end, err
		}, errWrite},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.b.Start(t0)
			end, err := tt.end(t, &arms{r: r, now: t0})
			if !end {
				t.Fatalf("the session plays on, want it ended with %v", tt.want)
			}
			if tt.want == nil && err != nil {
				t.Fatalf("Run returns %v, want nil", err)
			}
			if tt.want != nil && !errors.Is(err, tt.want) && tt.want != errWrite {
				t.Fatalf("Run returns %v, want %v", err, tt.want)
			}
			if tt.want == errWrite && (err == nil || err.Error() != "send game packet: write failed") {
				t.Fatalf("Run returns %v, want the send error", err)
			}
			// No other of the named ends is this one too.
			for _, other := range []error{botclient.ErrCommandedLogout, botclient.ErrServerClose, botclient.ErrLeftWorld, botclient.ErrConnLost, botclient.ErrLogoutTimeout} {
				if other != tt.want && errors.Is(err, other) {
					t.Errorf("Run returns %v, which is %v too", err, other)
				}
			}
		})
	}
}

// errWrite stands for the end of a failed send in the table above: the error
// is the writer's, wrapped.
var errWrite = errors.New("write failed")

// TestContractsFinish is what Run does as it returns, through its arm: the
// stop column, then the end list.
func TestContractsFinish(t *testing.T) {
	r := newRig(t, nil)
	log := endLog(r)
	r.b.Finish()
	if got := *log; len(got) != 3 || got[0] != "stop1" || got[1] != "stop2" || got[2] != "end" {
		t.Errorf("end calls = %v, want the stops in order, then the end list", got)
	}
}

// TestContractsEveryFrameIsPaced is #1089 for the kernel alone: whatever the
// decision asks, frames reach the writer no faster than the present pacer
// lets them, and a brain left alone is never silent past the keepalive.
func TestContractsEveryFrameIsPaced(t *testing.T) {
	r := newRig(t, nil)
	r.b.Start(t0)
	move := action(botclient.ActMove, []byte{5})
	r.b.decide = func(time.Time) (string, botclient.Action) { return "walk", move }
	a := &arms{r: r, now: t0}
	var sent []time.Time
	for r.clock.Now().Before(t0.Add(time.Minute)) {
		before := r.out.count()
		if _, end, err := a.wake(t); end || err != nil {
			t.Fatalf("wake: %v", err)
		}
		for range r.out.count() - before {
			sent = append(sent, a.now)
		}
	}
	if len(sent) == 0 {
		t.Fatal("no frame in a minute of decisions")
	}
	// A bucket of FrameRate*2 frames refills at FrameRate a second: no
	// window of a second holds more than the burst the server allows.
	for i := range sent {
		in := 0
		for _, at := range sent[i:] {
			if at.Sub(sent[i]) < time.Second {
				in++
			}
		}
		if in > botclient.FrameRate*2 {
			t.Fatalf("%d frames within a second of %v", in, sent[i])
		}
	}
	// Left alone, the keepalive goes out within botclient.KeepaliveAfter.
	quiet := newRig(t, nil)
	quiet.b.Start(t0)
	b := &arms{r: quiet, now: t0}
	for quiet.out.count() == 0 {
		if _, end, err := b.wake(t); end || err != nil {
			t.Fatalf("wake: %v", err)
		}
		if b.now.Sub(t0) > botclient.KeepaliveAfter+time.Second {
			t.Fatalf("silent for %v", b.now.Sub(t0))
		}
	}
}

// TestContractsMetrics is #1091 for the kernel alone: the counters the kernel
// moves, through the same botmetrics.Bot as the present brain's.
func TestContractsMetrics(t *testing.T) {
	reg := botmetrics.NewRegistry()
	r := newRig(t, func(cfg *botclient.BrainConfig) { cfg.Metrics = reg.NewBot() })
	r.b.Start(t0)
	if _, err := r.b.QueueArm([]botclient.Event{botclient.Die{ObjectID: self}, botclient.DecodeSkipped{}}, t0); err != nil {
		t.Fatal(err)
	}
	for range 40 {
		if _, err := r.b.send(action(botclient.ActKeepalive, []byte{1}), t0); err != nil {
			t.Fatal(err)
		}
	}
	// A timer that fires 50 ms late.
	due := r.b.Due()
	r.clock.Advance(due.Sub(r.clock.Now()) + 50*time.Millisecond)
	if _, _, err := r.b.TimerArm(r.clock.Now(), due); err != nil {
		t.Fatal(err)
	}
	m := reg.Collect(t0)
	for name, n := range map[string]uint64{
		"events": m.Events, "sent": m.Sent, "paced": m.Paced, "queue_depth": m.QueueDepth.Count,
		"wake_lag_us": uint64(max(m.WakeLagMicros.Sum, 0)),
	} {
		if n == 0 {
			t.Errorf("%s did not count", name)
		}
	}
	if !slices.Contains(slices.Collect(mapKeys(m.DecodeErrors)), "0x00") {
		t.Errorf("decode errors %v, want the skipped frame's opcode", m.DecodeErrors)
	}
}

func mapKeys[K comparable, V any](m map[K]V) func(func(K) bool) {
	return func(yield func(K) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// TestPartialIsTheSuitesAlone holds NewPartial to its one caller: it builds a
// brain without the refusal New makes for a feature the brain lacks (NB2), so
// no file that ships may use it.
func TestPartialIsTheSuitesAlone(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && (d.Name() == ".git" || d.Name() == ".claude"):
			return filepath.SkipDir
		case d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go"):
			return nil
		case filepath.Dir(path) == filepath.Join(root, "internal", "brain"):
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(src), "NewPartial") {
			t.Errorf("%s uses NewPartial, which only the spec suite may", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
