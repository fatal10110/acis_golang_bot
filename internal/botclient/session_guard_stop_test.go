package botclient

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// TestSessionSendLimitStopsTheBot: a session whose brain floods the guard ends
// with ErrSendLimit and the bot stops for good, persistent or not: it never
// redials, the stop is no abort, the reason stands in the status and the
// counter, and the frames past the stop line are not on the connection. The
// brain here ignores the error the flooded Send returns and the session ends
// with a kick, so the result is the guard's own: play returns the stop whatever
// the brain returned. (A brain that passes the error on is the specs' case:
// TestSpecSessionEndsWith.)
func TestSessionSendLimitStopsTheBot(t *testing.T) {
	for _, persistent := range []bool{true, false} {
		t.Run(fmt.Sprintf("persistent %v", persistent), func(t *testing.T) {
			// A session that, left alone, would be kicked and redialed.
			n := &fakeNet{games: []gameScript{serverCloseEnd, serverCloseEnd}}
			b, clock, ctx := startBot(t, persistent, n)
			reg := botmetrics.NewRegistry(RuleNames()...)
			b.brain.Metrics = reg.NewBot()
			b.cfg.Gate.ReportBreaker(reg)
			var still sync.Mutex
			var floodErr error
			b.newBrain = func(w *World, q *Events, out Sender, c Clock, cfg BrainConfig) *Brain {
				still.Lock()
				defer still.Unlock()
				for range 3 * (frameBurst + 2) {
					if floodErr = out.Send([]byte{opcode.GameClientRequestItemList}); floodErr != nil {
						break
					}
				}
				return NewBrain(w, q, out, c, cfg)
			}
			err := runBotUnmoved(ctx, b, clock, &still)
			if !errors.Is(floodErr, ErrSendLimit) {
				t.Fatalf("the flood ended with %v, want ErrSendLimit", floodErr)
			}
			if !errors.Is(err, ErrSendLimit) {
				t.Fatalf("Run = %v, want ErrSendLimit", err)
			}
			if n.entered != 1 {
				t.Errorf("sessions entered = %d, want 1: the bot must not redial", n.entered)
			}
			snap := reg.Collect(t0)
			if b.aborts != 0 || snap.Aborts != 0 || snap.Reconnects != 0 {
				t.Errorf("aborts %d (counted %d), reconnects %d; want none", b.aborts, snap.Aborts, snap.Reconnects)
			}
			if st := b.Status(); st.State != StateStopped || !errors.Is(st.Err, ErrSendLimit) {
				t.Errorf("status = %v, %v; want stopped for ErrSendLimit", st.State, st.Err)
			}
			if got := snap.SendLimitStops["frames"]; got != 1 {
				t.Errorf("frames stops = %d, want 1", got)
			}
			if sent := countOpcode(n, opcode.GameClientRequestItemList); sent != 2*(frameBurst+2) {
				t.Errorf("frames on the connection = %d, want %d: the frame past the stop line is dropped", sent, 2*(frameBurst+2))
			}
			checkJoined(t, n)
		})
	}
}

// countOpcode counts the frames of opcode op over every session of n.
func countOpcode(n *fakeNet, op byte) int {
	sent := 0
	for _, g := range n.played {
		g.mu.Lock()
		for _, o := range g.sent {
			if o == op {
				sent++
			}
		}
		g.mu.Unlock()
	}
	return sent
}

// TestSessionAfterSendLimit: afterSession's answer to ErrSendLimit is a stop
// with the error as it came, whatever the abort count and however long the
// session played, so a brain that trips every eleven minutes does not log in
// all night; it is no abort.
func TestSessionAfterSendLimit(t *testing.T) {
	for _, persistent := range []bool{true, false} {
		for _, played := range []time.Duration{time.Second, stableSession + time.Minute} {
			reg := botmetrics.NewRegistry()
			b := &Bot{cfg: SessionConfig{Persistent: persistent}, brain: BrainConfig{Metrics: reg.NewBot()}, rng: rand.New(rand.NewPCG(1, 2)), log: discardLog(), retry: backoff{base: retryBase, max: retryMax}}
			b.aborts = maxAborts - 1
			cause := errors.Join(ErrSendLimit, errors.New("cause"))
			d, err := b.after(true, played, cause)
			if d != 0 || err != cause {
				t.Fatalf("persistent %v, played %v: after = %v, %v; want 0 and the error itself", persistent, played, d, err)
			}
			if b.aborts != maxAborts-1 || reg.Collect(t0).Aborts != 0 {
				t.Errorf("persistent %v, played %v: aborts %d (counted %d), want the count left alone", persistent, played, b.aborts, reg.Collect(t0).Aborts)
			}
		}
	}
}

// TestSessionSendLimitBeatsAPanic: a brain that floods the guard until it
// stops and then panics (in its constructor or in Run) ends the session with
// the stop, not the panic: the bot does not redial, whatever the persistence.
// The panic is still logged and counted, and the connection is closed and the
// reader joined.
func TestSessionSendLimitBeatsAPanic(t *testing.T) {
	flood := func(out Sender) {
		for range 3 * (frameBurst + 2) {
			if out.Send([]byte{opcode.GameClientRequestItemList}) != nil {
				return
			}
		}
	}
	for _, where := range []string{"constructor", "Run"} {
		for _, persistent := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s persistent %v", where, persistent), func(t *testing.T) {
				n := &fakeNet{games: []gameScript{serverCloseEnd, serverCloseEnd, serverCloseEnd}}
				b, clock, ctx := startBot(t, persistent, n)
				reg := botmetrics.NewRegistry(RuleNames()...)
				b.brain.Metrics = reg.NewBot()
				b.cfg.Gate.ReportBreaker(reg)
				b.newSession = func(w *World, q *Events, out Sender, c Clock, cfg BrainConfig) (SessionBrain, error) {
					if where == "constructor" {
						flood(out)
						panic("brain bug")
					}
					return panicAfterFlood{flood: func() { flood(out) }}, nil
				}
				var still sync.Mutex
				err := runBotUnmoved(ctx, b, clock, &still)
				if !errors.Is(err, ErrSendLimit) {
					t.Fatalf("Run = %v, want ErrSendLimit", err)
				}
				if _, ok := errors.AsType[*panicError](err); ok {
					t.Errorf("Run = %v: the panic must not be in the stop's chain", err)
				}
				if n.entered != 1 {
					t.Errorf("sessions entered = %d, want 1: the bot must not redial", n.entered)
				}
				snap := reg.Collect(t0)
				if snap.Panics != 1 || snap.SendLimitStops["frames"] != 1 {
					t.Errorf("panics %d, frames stops %d; want 1 and 1", snap.Panics, snap.SendLimitStops["frames"])
				}
				checkJoined(t, n)
			})
		}
	}
}

// panicAfterFlood is a brain that floods the guard and panics in Run.
type panicAfterFlood struct{ flood func() }

func (p panicAfterFlood) Run(done, logout <-chan struct{}) error {
	p.flood()
	panic("brain bug")
}

// TestSessionSendLimitBeatsABrainThatIgnoresIt: a brain that floods the guard,
// ignores the error of the send and ends with something else (a kick) ends the
// session with the stop, so the bot does not redial.
func TestSessionSendLimitBeatsABrainThatIgnoresIt(t *testing.T) {
	for _, persistent := range []bool{true, false} {
		t.Run(fmt.Sprintf("persistent %v", persistent), func(t *testing.T) {
			n := &fakeNet{games: []gameScript{serverCloseEnd, serverCloseEnd}}
			b, clock, ctx := startBot(t, persistent, n)
			b.newSession = func(w *World, q *Events, out Sender, c Clock, cfg BrainConfig) (SessionBrain, error) {
				return ignoringBrain{out: out}, nil
			}
			var still sync.Mutex
			err := runBotUnmoved(ctx, b, clock, &still)
			if !errors.Is(err, ErrSendLimit) {
				t.Fatalf("Run = %v, want ErrSendLimit", err)
			}
			if n.entered != 1 {
				t.Errorf("sessions entered = %d, want 1: the bot must not redial", n.entered)
			}
			checkJoined(t, n)
		})
	}
}

// ignoringBrain floods its sender, drops the errors and ends as a kick does.
type ignoringBrain struct{ out Sender }

func (p ignoringBrain) Run(done, logout <-chan struct{}) error {
	for range 3 * (frameBurst + 2) {
		_ = p.out.Send([]byte{opcode.GameClientRequestItemList})
	}
	return ErrServerClose
}
