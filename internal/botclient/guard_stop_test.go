package botclient

import (
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// collectStops is the stops of the registry by limit.
func collectStops(r *botmetrics.Registry) map[string]uint64 { return r.Collect(t0).SendLimitStops }

// TestGuardStopNumbers pins the stop line to its stated margin: half of the
// pacer's gap, between the count line and the server's, and a bucket twice the
// count line's.
func TestGuardStopNumbers(t *testing.T) {
	want := map[gate]time.Duration{
		gateEmote: 1500 * time.Millisecond, GateChat: 1500 * time.Millisecond, gateBypass: 250 * time.Millisecond,
		GateDrop: time.Second, gateCraft: 250 * time.Millisecond, gateMultiSell: 250 * time.Millisecond,
	}
	for g, d := range want {
		if guardStopGap(g) != d {
			t.Errorf("gate %d stop gap = %s, want %s", g, guardStopGap(g), d)
		}
		if !(guardStopGap(g) < guardGap(g) && guardGap(g) < gateGaps[g]) {
			t.Errorf("gate %d: stop %s, count %s, pacer %s: not in that order", g, guardStopGap(g), guardGap(g), gateGaps[g])
		}
	}
	if guardStopCredit != -11*guardFrame {
		t.Errorf("stop credit = %s, want 11 frames in debt", guardStopCredit)
	}
}

// TestGuardStopsAtEachThreshold: a frame spaced less than the stop gap from
// the last of its gate is not written and stops the guard with ErrSendLimit,
// counted once under its limit; at the stop gap it is written, and between the
// two lines it is written and counted as a breach only.
func TestGuardStopsAtEachThreshold(t *testing.T) {
	gates := []struct {
		name  string
		limit string
		op    byte
		g     gate
	}{
		{"emote", "emote", opcode.GameClientRequestSocialAction, gateEmote},
		{"chat", "chat", opcode.GameClientSay2, GateChat},
		{"bypass", "bypass", opcode.GameClientRequestBypassToServer, gateBypass},
		{"siege list", "bypass", opcode.GameClientRequestSiegeDefenderList, gateBypass},
		{"drop", "drop", opcode.GameClientRequestDropItem, GateDrop},
		{"craft", "craft", opcode.GameClientRequestRecipeItemMakeSelf, gateCraft},
		{"crystallize", "craft", opcode.GameClientRequestCrystallizeItem, gateCraft},
		{"workshop order", "craft", opcode.GameClientRequestRecipeShopMakeItem, gateCraft},
		{"multisell", "multisell", opcode.GameClientMultiSellChoose, gateMultiSell},
	}
	for _, tt := range gates {
		for _, c := range []struct {
			name     string
			after    func(g gate) time.Duration
			wantStop bool
			breaches uint64
		}{
			{"one ns under the stop gap", func(g gate) time.Duration { return guardStopGap(g) - 1 }, true, 1},
			{"at the stop gap", func(g gate) time.Duration { return guardStopGap(g) }, false, 1},
			{"one ns under the count gap", func(g gate) time.Duration { return guardGap(g) - 1 }, false, 1},
			{"at the count gap", guardGap, false, 0},
			{"at once", func(gate) time.Duration { return 0 }, true, 1},
		} {
			t.Run(tt.name+" "+c.name, func(t *testing.T) {
				r := botmetrics.NewRegistry()
				clock := newFakeClock(t0)
				out := &recordSender{}
				g := newSendGuard(out, clock, t0, r.NewBot(), nil)
				frame := []byte{tt.op}
				if err := g.Send(frame); err != nil {
					t.Fatalf("the first frame: %v", err)
				}
				clock.Advance(c.after(tt.g))
				err := g.Send(frame)
				wantFrames := 2
				if c.wantStop {
					wantFrames = 1
					if !errors.Is(err, ErrSendLimit) || !strings.Contains(err.Error(), tt.limit) {
						t.Errorf("Send = %v, want ErrSendLimit naming %s", err, tt.limit)
					}
				} else if err != nil {
					t.Errorf("Send = %v, want nil", err)
				}
				if len(out.frames) != wantFrames {
					t.Errorf("frames written = %d, want %d (the frame past the stop line is not written)", len(out.frames), wantFrames)
				}
				if got := collectBreaches(r)[tt.limit]; got != c.breaches {
					t.Errorf("%s breaches = %d, want %d", tt.limit, got, c.breaches)
				}
				stops := uint64(0)
				if c.wantStop {
					stops = 1
				}
				for name, n := range collectStops(r) {
					want := uint64(0)
					if name == tt.limit {
						want = stops
					}
					if n != want {
						t.Errorf("stops %s = %d, want %d", name, n, want)
					}
				}
			})
		}
	}
}

// TestGuardStopsAtTheBucket: the 24th frame of a burst at one instant is
// written, counted from the 13th; the 25th is dropped and stops the guard; and
// the stop line refills a frame in guardFrame like the count line.
func TestGuardStopsAtTheBucket(t *testing.T) {
	const op = opcode.GameClientRequestItemList
	for _, tt := range []struct {
		name    string
		frames  int
		wait    time.Duration
		written int
		stops   uint64
	}{
		{"24 at the start", 24, 0, 24, 0},
		{"the 25th", 25, 0, 24, 1},
		{"24, a frame refilled, the 25th", 25, guardFrame, 25, 0},
		{"24, one ns short of a frame, the 25th", 25, guardFrame - 1, 24, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := botmetrics.NewRegistry()
			clock := newFakeClock(t0)
			out := &recordSender{}
			g := newSendGuard(out, clock, t0, r.NewBot(), nil)
			var err error
			for i := range tt.frames {
				if i == 24 {
					clock.Advance(tt.wait)
				}
				err = g.Send([]byte{op})
				if i < 24 && err != nil {
					t.Fatalf("frame %d: %v", i+1, err)
				}
			}
			if stopped := errors.Is(err, ErrSendLimit); stopped != (tt.stops == 1) {
				t.Errorf("last Send = %v, want stopped %v", err, tt.stops == 1)
			}
			if len(out.frames) != tt.written {
				t.Errorf("frames written = %d, want %d", len(out.frames), tt.written)
			}
			if got := collectStops(r)["frames"]; got != tt.stops {
				t.Errorf("frames stops = %d, want %d", got, tt.stops)
			}
		})
	}
}

// TestGuardStopIsFinal: after the stop every frame, of any opcode, is dropped
// with the same error, counts nothing more and logs nothing more: the brain's
// shutdown Logout and the frames its releases send reach a stopped guard.
func TestGuardStopIsFinal(t *testing.T) {
	r := botmetrics.NewRegistry()
	clock := newFakeClock(t0)
	out := &recordSender{}
	lr := &logRecorder{}
	g := newSendGuard(out, clock, t0, r.NewBot(), slog.New(slog.NewTextHandler(lr, nil)))
	bypass := botwire.EncodeRequestBypassToServer("x")
	if err := g.Send(bypass); err != nil {
		t.Fatal(err)
	}
	stop := g.Send(bypass)
	if !errors.Is(stop, ErrSendLimit) {
		t.Fatalf("Send = %v, want ErrSendLimit", stop)
	}
	clock.Advance(time.Hour)
	for _, f := range [][]byte{bypass, {opcode.GameClientLogout}, {opcode.GameClientRequestItemList}, nil} {
		if err := g.Send(f); err != stop {
			t.Errorf("Send(%v) after the stop = %v, want the stop's error", f, err)
		}
	}
	if len(out.frames) != 1 {
		t.Errorf("frames written = %d, want the first only", len(out.frames))
	}
	if got := collectStops(r)["bypass"]; got != 1 {
		t.Errorf("bypass stops = %d, want 1", got)
	}
	if got := collectBreaches(r)["bypass"]; got != 1 {
		t.Errorf("bypass breaches = %d, want 1", got)
	}
	if len(lr.lines) != 2 || !strings.Contains(lr.lines[0], "limit=bypass") || !strings.Contains(lr.lines[1], "limit=bypass") {
		t.Errorf("log = %q, want the breach's line and the stop's", lr.lines)
	}
}

// TestGuardStopsOneBot: a guard's stop is its session's: another bot's guard
// over the same registry keeps writing, and only the stopped bot's counter
// moved.
func TestGuardStopsOneBot(t *testing.T) {
	r := botmetrics.NewRegistry()
	clock := newFakeClock(t0)
	outA, outB := &recordSender{}, &recordSender{}
	a := newSendGuard(outA, clock, t0, r.NewBot(), nil)
	b := newSendGuard(outB, clock, t0, r.NewBot(), nil)
	bypass := botwire.EncodeRequestBypassToServer("x")
	_ = a.Send(bypass)
	if err := a.Send(bypass); !errors.Is(err, ErrSendLimit) {
		t.Fatalf("a: Send = %v, want ErrSendLimit", err)
	}
	for range 3 {
		clock.Advance(time.Second)
		if err := b.Send(bypass); err != nil {
			t.Errorf("b: Send = %v after a's stop", err)
		}
	}
	if len(outB.frames) != 3 || b.stopped != nil {
		t.Errorf("b wrote %d frames, stopped %v; want 3, nil", len(outB.frames), b.stopped)
	}
	if got := collectStops(r)["bypass"]; got != 1 {
		t.Errorf("stops = %d, want 1", got)
	}
}
