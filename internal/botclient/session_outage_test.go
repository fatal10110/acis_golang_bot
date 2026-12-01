package botclient

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botnames"
)

// outage is how long every connection fails in TestSessionLongOutage: the
// home run's swarm stayed out about 13 hours (#847).
const outage = 14 * time.Hour

// backBound is the longest a bot of TestSessionLongOutage may take to log
// in once the servers answer again: its own backoff at its cap, a quiet
// after a close at accept, the fleet backoff at its cap, and the gate's
// spacing for every bot of the swarm. A bot retrying hours apart (the
// 13 h symptom of #847) is far outside it.
func backBound(swarm int) time.Duration {
	return retryMax + banQuiet + refusedMax + time.Duration(swarm)*MaxLoginSpacing
}

// outageNet fails every login with err from the first entry's end until
// the clock reaches until, then plays as its fakeNet; back is the time of
// the first login after the outage.
type outageNet struct {
	*fakeNet
	clock  *fakeClock
	until  time.Time
	err    error
	failed int
	back   time.Time
}

func (n *outageNet) login(ctx context.Context, account, password string) (LoginResult, error) {
	if n.entered > 0 {
		if n.clock.Now().Before(n.until) {
			n.failed++
			return LoginResult{}, n.err
		}
		if n.back.IsZero() {
			n.back = n.clock.Now()
		}
	}
	return n.fakeNet.login(ctx, account, password)
}

// newOutageBot is a persistent bot of account over n on gate, timed by
// clock.
func newOutageBot(t *testing.T, account string, n sessionNet, gate *LoginGate, clock *fakeClock, seed uint64) *Bot {
	t.Helper()
	rng := rand.New(rand.NewPCG(seed, 2))
	ch, err := NewCharacter(botnames.DefaultMarker, account, rng)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewBot(SessionConfig{Persistent: true, Clock: clock, Gate: gate}, account, "not-a-secret", BotConfig{Character: ch}, rng)
	if err != nil {
		t.Fatal(err)
	}
	b.net = n
	return b
}

// runBots runs every bot of bots on its ctx until all returned, as runBot
// does one, inside the synctest bubble of its caller. It moves clock only
// once every goroutine of the bubble is parked (synctest.Wait): on a timer,
// the gate's turn, or its end. A bot still running between a failed login
// and the timer it is about to arm thus never sees the time jump to the
// other bots' timers first, which on a busy machine left it retrying tens of
// minutes late (#897). clock moves freely while no bot plays a session its
// ctx still wants, and by at most sessionBudget in all while one does.
func runBots(ctxs []context.Context, bots []*Bot, clock *fakeClock) []error {
	type end struct {
		i   int
		err error
	}
	ends := make(chan end, len(bots))
	for i, b := range bots {
		go func() { ends <- end{i, b.Run(ctxs[i])} }()
	}
	errs := make([]error, len(bots))
	var spent time.Duration
	for left := len(bots); left > 0; {
		synctest.Wait()
		select {
		case e := <-ends:
			errs[e.i] = e.err
			left--
			continue
		default:
		}
		if !clock.pending() {
			// Every bot left waits on something clock does not fire: a
			// bubble that stays blocked fails as a deadlock.
			e := <-ends
			errs[e.i] = e.err
			left--
			continue
		}
		playing := false
		for i, b := range bots {
			b.mu.Lock()
			playing = playing || b.inSession && ctxs[i].Err() == nil
			b.mu.Unlock()
		}
		if !playing {
			spent = 0
			clock.advanceToNext()
		} else {
			spent += clock.advanceWithin(sessionBudget - spent)
		}
	}
	return errs
}

// pending reports an active timer.
func (c *fakeClock) pending() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, t := range c.timers {
		if t.active {
			return true
		}
	}
	return false
}

// TestSessionLongOutage is #847's acceptance: a swarm of persistent bots in
// the world loses its connections at once, then every login fails for
// hours, then the servers answer again: every bot is back in the world,
// whatever error the outage gave, and each kept trying through it on its
// own backoff and the gate's pacing.
func TestSessionLongOutage(t *testing.T) {
	dialErr := func(err error) error {
		return fmt.Errorf("dial login server: %w", &net.OpError{Op: "dial", Net: "tcp", Err: err})
	}
	tests := []struct {
		name string
		err  error
	}{
		{name: "name not resolved", err: dialErr(&net.DNSError{Err: "no such host", Name: "login.invalid", IsNotFound: true})},
		{name: "network unreachable", err: dialErr(os.NewSyscallError("connect", syscall.ENETUNREACH))},
		{name: "dial timeout", err: dialErr(os.ErrDeadlineExceeded)},
		{name: "refused", err: errRefused},
		{name: "reset in the handshake", err: fmt.Errorf("read Init: %w", os.NewSyscallError("read", syscall.ECONNRESET))},
		{name: "closed at accept", err: fmt.Errorf("read Init: %w", ErrClosedAtAccept)},
		{name: "login server failing", err: &LoginError{Packet: "LoginFail", Reason: loginFailAccessFailed}},
	}
	const swarm = 3
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { testLongOutage(t, tt.err, swarm) })
		})
	}
}

// testLongOutage runs one case of TestSessionLongOutage: swarm bots over an
// outage failing every login with err.
func testLongOutage(t *testing.T, outageErr error, swarm int) {
	clock := newFakeClock(t0)
	gate := NewLoginGate(clock, rand.New(rand.NewPCG(3, 4)))
	nets := make([]*outageNet, swarm)
	bots := make([]*Bot, swarm)
	ctxs := make([]context.Context, swarm)
	for i := range swarm {
		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)
		// The first session drops; the second, after the outage,
		// stays in the world until the test cancels it.
		fn := &fakeNet{t: t, games: []gameScript{abortEnd}, cancelAt: 2, cancel: cancel}
		nets[i] = &outageNet{fakeNet: fn, clock: clock, until: t0.Add(outage), err: outageErr}
		bots[i] = newOutageBot(t, fmt.Sprintf("bot%d", i+1), nets[i], gate, clock, uint64(i+1))
		ctxs[i] = ctx
	}
	errs := runBots(ctxs, bots, clock)
	if gate.Err() != nil {
		t.Fatalf("breaker tripped: %v", gate.Err())
	}
	for i, n := range nets {
		if errs[i] != nil {
			t.Errorf("bot %d stopped: %v", i+1, errs[i])
		}
		if n.entered != 2 || n.failed == 0 {
			t.Errorf("bot %d: entered %d times after %d failed logins, want back in the world after failures", i+1, n.entered, n.failed)
		}
		checkJoined(t, n.fakeNet)
		if late := n.back.Sub(n.until); n.back.IsZero() || late > backBound(swarm) {
			t.Errorf("bot %d logged in again %v after the outage (at %v), want within %v", i+1, late, n.back, backBound(swarm))
		}
	}
	if got := clock.Now().Sub(t0); got < outage {
		t.Fatalf("back after %v, inside the outage", got)
	}
}

// TestSessionDropUnderHaltedBreaker is the registry record #847 found
// (every bot stopped within one second of the drop, still marked online,
// no login reaching the server): a breaker that tripped while the bots
// played ends every one of them at its first reconnect, in Take, after its
// first backoff of under retryBase, before it dials (a bot still waiting
// for its first turn ends at once). The supervisor keeps
// them halted until "resume logins" (docs/plan.md section 8).
func TestSessionDropUnderHaltedBreaker(t *testing.T) {
	synctest.Test(t, testDropUnderHaltedBreaker)
}

// testDropUnderHaltedBreaker is TestSessionDropUnderHaltedBreaker in its
// bubble.
func testDropUnderHaltedBreaker(t *testing.T) {
	clock := newFakeClock(t0)
	gate := NewLoginGate(clock, rand.New(rand.NewPCG(3, 4)))
	const swarm = 3
	nets := make([]*fakeNet, swarm)
	bots := make([]*Bot, swarm)
	ctxs := make([]context.Context, swarm)
	for i := range swarm {
		// Every bot plays until the breaker trips, then its line drops.
		drop := gameScript{hangUp: true, lag: func(<-chan struct{}) {
			gate.Halt(fmt.Errorf("account bot%d: login: %w", i+1, &LoginError{Packet: "LoginFail", Reason: loginFailUserOrPassWrong}))
		}}
		nets[i] = &fakeNet{t: t, games: []gameScript{drop}}
		bots[i] = newOutageBot(t, fmt.Sprintf("bot%d", i+1), nets[i], gate, clock, uint64(i+1))
		ctxs[i] = t.Context()
	}
	errs := runBots(ctxs, bots, clock)
	for i, n := range nets {
		if !errors.Is(errs[i], ErrLoginsHalted) {
			t.Errorf("bot %d ended with %v, want %v", i+1, errs[i], ErrLoginsHalted)
		}
		if n.nLogin > 1 || bots[i].reconnects > 1 {
			t.Errorf("bot %d: %d logins in %d reconnects under the tripped breaker, want its first reconnect to end it", i+1, n.nLogin, bots[i].reconnects)
		}
	}
}
