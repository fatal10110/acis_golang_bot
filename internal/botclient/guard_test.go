package botclient

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestGuardGates keeps the send guard's opcode table and Action.gate in
// step: it walks every value an action kind can take, so a kind that gets a
// gate fails here until it has a frame below and that frame's opcode is in
// opcodeGates. The limits check's own table (#1089, frameLimits) is held to
// the same gates, so the three agree.
func TestGuardGates(t *testing.T) {
	// The frames of each gated kind, as the brain builds them.
	frames := map[ActionKind][][]byte{
		ActEmote:           {emoteAction(1).payload},
		ActSay:             {sayAction("x").payload},
		ActTell:            {botwire.EncodeSay2Tell("n", "x")},
		ActChatReply:       {botwire.EncodeSay2Tell("n", "x")},
		ActAnswer:          {botwire.EncodeSay2Tell("n", "x"), sayAction("x").payload},
		ActAnnounce:        {sayAction("x").payload},
		ActBypass:          {botwire.EncodeRequestBypassToServer("x")},
		ActSiegeList:       {botwire.EncodeRequestSiegeAttackerList(1), botwire.EncodeRequestSiegeDefenderList(1)},
		ActDrop:            {botwire.EncodeRequestDropItem(1, 1, Point{})},
		ActMultiSellChoose: {botwire.EncodeMultiSellChoose(1, 1, 1)},
		ActCraft:           {craftAction(1).payload},
		ActCrystallize:     {crystallizeAction(1).payload},
		ActOrder:           {botwire.EncodeRequestRecipeShopMakeItem(1, 1)},
	}
	seen := map[byte]bool{}
	for k := range 1 << 8 {
		kind := ActionKind(k)
		g := Action{kind: kind}.Gate()
		if g == gateNone {
			if frames[kind] != nil {
				t.Errorf("action kind %d passes no gate, and has frames here", k)
			}
			continue
		}
		if len(frames[kind]) == 0 {
			t.Errorf("action kind %d passes gate %d and has no frame here: add one, and its opcode to opcodeGates", k, g)
		}
		for _, f := range frames[kind] {
			seen[f[0]] = true
			if got := opcodeGates[f[0]]; got != g {
				t.Errorf("action kind %d: the guard holds opcode %#02x to gate %d, want %d", k, f[0], got, g)
			}
			if lim := frameLimits[f[0]]; lim != (frameLimit{gateNames[g], gateGaps[g]}) {
				t.Errorf("action kind %d: the limits check holds opcode %#02x to %v, want gate %s at %s", k, f[0], lim, gateNames[g], gateGaps[g])
			}
		}
	}
	for op, g := range opcodeGates {
		if !seen[op] {
			t.Errorf("opcode %#02x (gate %d) is gated by the guard and by no action kind", op, g)
		}
		if g == gateNone || g >= gateCount {
			t.Errorf("opcode %#02x has gate %d", op, g)
		}
	}
	if len(frameLimits) != len(opcodeGates) {
		t.Errorf("the limits check gates %d opcodes, the guard %d", len(frameLimits), len(opcodeGates))
	}
}

// gateNames are the limits check's names of the gates.
var gateNames = [gateCount]string{gateEmote: "emote", GateChat: "chat", gateBypass: "bypass", GateDrop: "drop", gateCraft: "craft", gateMultiSell: "multisell"}

// TestGuardNumbers pins the guard's numbers to the stated margin.
func TestGuardNumbers(t *testing.T) {
	want := map[gate]time.Duration{
		gateEmote: 2400 * time.Millisecond, GateChat: 2400 * time.Millisecond, gateBypass: 400 * time.Millisecond,
		GateDrop: 1600 * time.Millisecond, gateCraft: 400 * time.Millisecond, gateMultiSell: 400 * time.Millisecond,
	}
	for g, d := range want {
		if guardGap(g) != d {
			t.Errorf("gate %d gap = %s, want %s", g, guardGap(g), d)
		}
	}
	if guardFrame != 160*time.Millisecond || guardBucket != 12*guardFrame {
		t.Errorf("frame %s, bucket %s; want 160ms and 12 frames", guardFrame, guardBucket)
	}
}

type guardBreaches map[string]uint64

func collectBreaches(r *botmetrics.Registry) guardBreaches {
	return r.Collect(t0).SendLimitBreaches
}

func newTestGuard(t *testing.T) (*sendGuard, *botmetrics.Registry) {
	t.Helper()
	r := botmetrics.NewRegistry()
	return newSendGuard(&recordSender{}, newFakeClock(t0), t0, r.NewBot(), nil), r
}

// TestGuardCountsAtEachThreshold: a frame under a limit counts nothing, a
// frame over it counts once for that limit, to the nanosecond.
func TestGuardCountsAtEachThreshold(t *testing.T) {
	gates := []struct {
		name  string
		limit string
		op    byte
		gap   time.Duration
	}{
		{"emote", "emote", opcode.GameClientRequestSocialAction, 2400 * time.Millisecond},
		{"chat", "chat", opcode.GameClientSay2, 2400 * time.Millisecond},
		{"bypass", "bypass", opcode.GameClientRequestBypassToServer, 400 * time.Millisecond},
		{"siege list", "bypass", opcode.GameClientRequestSiegeAttackerList, 400 * time.Millisecond},
		{"drop", "drop", opcode.GameClientRequestDropItem, 1600 * time.Millisecond},
		{"craft", "craft", opcode.GameClientRequestRecipeItemMakeSelf, 400 * time.Millisecond},
		{"workshop order", "craft", opcode.GameClientRequestRecipeShopMakeItem, 400 * time.Millisecond},
		{"multisell", "multisell", opcode.GameClientMultiSellChoose, 400 * time.Millisecond},
	}
	for _, tt := range gates {
		for _, c := range []struct {
			name  string
			after time.Duration
			want  uint64
		}{
			{"one ns under the gap", tt.gap - 1, 1},
			{"at the gap", tt.gap, 0},
			{"over the gap", tt.gap + 1, 0},
		} {
			t.Run(tt.name+" "+c.name, func(t *testing.T) {
				g, r := newTestGuard(t)
				g.observe(tt.op, t0)
				g.observe(tt.op, t0.Add(c.after))
				got := collectBreaches(r)
				for name, n := range got {
					want := uint64(0)
					if name == tt.limit {
						want = c.want
					}
					if n != want {
						t.Errorf("%s = %d, want %d (%v)", name, n, want, got)
					}
				}
			})
		}
	}
}

// TestGuardBucket: a full bucket takes frameBurst+2 frames at one instant and
// counts the next, and it refills one frame in guardFrame.
func TestGuardBucket(t *testing.T) {
	const op = opcode.GameClientRequestItemList
	frames := func(g *sendGuard, n int, at time.Time) {
		for range n {
			g.observe(op, at)
		}
	}
	tests := []struct {
		name string
		run  func(g *sendGuard)
		want uint64
	}{
		{"12 at the start", func(g *sendGuard) { frames(g, 12, t0) }, 0},
		{"the 13th", func(g *sendGuard) { frames(g, 13, t0) }, 1},
		{"the 15th", func(g *sendGuard) { frames(g, 15, t0) }, 3},
		{"one frame refilled", func(g *sendGuard) { frames(g, 12, t0); frames(g, 1, t0.Add(guardFrame)) }, 0},
		{"one ns short of a frame", func(g *sendGuard) { frames(g, 12, t0); frames(g, 1, t0.Add(guardFrame-1)) }, 1},
		{"refilled once, two frames", func(g *sendGuard) { frames(g, 12, t0); frames(g, 2, t0.Add(guardFrame)) }, 1},
		{"full again after the bucket's time", func(g *sendGuard) { frames(g, 12, t0); frames(g, 12, t0.Add(guardBucket)) }, 0},
		{"the bucket does not grow past full", func(g *sendGuard) { frames(g, 1, t0.Add(time.Hour)); frames(g, 12, t0.Add(time.Hour)) }, 1},
		{"the pacer's own pace", func(g *sendGuard) {
			// 5 frames a second for a minute, after a full burst.
			frames(g, frameBurst, t0)
			for i := range 300 {
				frames(g, 1, t0.Add(time.Duration(i+1)*time.Second/FrameRate))
			}
		}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, r := newTestGuard(t)
			tt.run(g)
			if got := collectBreaches(r)["frames"]; got != tt.want {
				t.Errorf("frames breached = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestGuardGatesAreIndependent: a frame breaks the gate of its own opcode
// only, and a frame past both the bucket and a gate counts both.
func TestGuardGatesAreIndependent(t *testing.T) {
	g, r := newTestGuard(t)
	g.observe(opcode.GameClientRequestSocialAction, t0)
	g.observe(opcode.GameClientRequestBypassToServer, t0)
	g.observe(opcode.GameClientRequestBypassToServer, t0.Add(guardGap(gateBypass)))
	if got := collectBreaches(r); got["emote"]+got["bypass"]+got["frames"] != 0 {
		t.Errorf("breaches = %v, want none", got)
	}
	// Fourteen frames of another opcode empty the bucket (it holds 11 frames
	// by now) and go into debt (the last three see 0, -1 and -2 frames of credit), then a bypass between the
	// stop line and the count line is past the gate and the bucket both.
	at := t0.Add(guardGap(gateBypass))
	for range 14 {
		g.observe(opcode.GameClientRequestItemList, at)
	}
	g.observe(opcode.GameClientRequestBypassToServer, at.Add(guardStopGap(gateBypass)+time.Millisecond))
	got := collectBreaches(r)
	if got["bypass"] != 1 || got["frames"] != 4 || got["emote"] != 0 {
		t.Errorf("breaches = %v, want bypass 1, frames 4", got)
	}
	if g.stopped != nil {
		t.Errorf("stopped = %v, want a guard still writing", g.stopped)
	}
}

type logRecorder struct{ lines []string }

func (l *logRecorder) Write(p []byte) (int, error) {
	l.lines = append(l.lines, string(p))
	return len(p), nil
}

// TestGuardSendWritesEverything: the wrapper reads its own clock at each
// Send, writes every frame past the count line (above the stop line), returns
// the write's error, and logs a limit once.
func TestGuardSendWritesEverything(t *testing.T) {
	r := botmetrics.NewRegistry()
	clock := newFakeClock(t0)
	out := &recordSender{}
	lr := &logRecorder{}
	g := newSendGuard(out, clock, t0, r.NewBot(), slog.New(slog.NewTextHandler(lr, nil)))
	bypass := botwire.EncodeRequestBypassToServer("x")
	for range 3 {
		if err := g.Send(bypass); err != nil {
			t.Fatalf("Send = %v", err)
		}
		clock.Advance(guardGap(gateBypass) - 1)
	}
	if len(out.frames) != 3 {
		t.Errorf("frames written = %d, want 3", len(out.frames))
	}
	if got := collectBreaches(r)["bypass"]; got != 2 {
		t.Errorf("bypass breaches = %d, want 2", got)
	}
	if len(lr.lines) != 1 || !strings.Contains(lr.lines[0], "limit=bypass") {
		t.Errorf("log = %q, want one line for bypass", lr.lines)
	}
	if err := g.Send(nil); err != nil {
		t.Errorf("empty Send = %v", err)
	}
}

// runBotUnmoved is runBot with a lock the test holds to keep the clock still:
// the runner takes it around deciding to advance the time and advancing it, so
// while the test holds it no timer fires and the time does not move.
func runBotUnmoved(ctx context.Context, b *Bot, clock *fakeClock, still *sync.Mutex) error {
	errc := make(chan error, 1)
	go func() { errc <- b.Run(ctx) }()
	for {
		select {
		case err := <-errc:
			return err
		case <-clock.armed:
			still.Lock()
			clock.advanceToNext()
			still.Unlock()
		}
	}
}

// TestGuardSessionWiring: a session's brain writes through the guard, which
// started full when the session began to play, and a session that keeps to
// the limits reads zero.
//
// The count is read inside newBrain, right after the test's frames and before
// the brain runs: the ctx ends at entry (cancelAt), so the brain may write its
// own Logout through the same guard at the same fake instant, on an empty
// bucket, and a count read after Run would then be one more or less than the
// test's frames by scheduling (#1358). The clock is held still across the
// frames, so no refill can lower the count either.
func TestGuardSessionWiring(t *testing.T) {
	for _, tt := range []struct {
		name   string
		frames int
		want   uint64
	}{
		{"within the bucket", frameBurst + 2, 0},
		{"one over", frameBurst + 3, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n := &fakeNet{games: []gameScript{serverCloseEnd}, cancelAt: 1}
			b, clock, ctx := startBot(t, true, n)
			reg := botmetrics.NewRegistry(RuleNames()...)
			b.brain.Metrics = reg.NewBot()
			b.cfg.Gate.ReportBreaker(reg)
			var still sync.Mutex
			// Written on the bot's goroutine, read after Run returned.
			var breached uint64
			var built bool
			b.newBrain = func(w *World, q *Events, out Sender, c Clock, cfg BrainConfig) *Brain {
				still.Lock()
				defer still.Unlock()
				built = true
				for range tt.frames {
					if err := out.Send([]byte{opcode.GameClientRequestItemList}); err != nil {
						t.Errorf("Send = %v", err)
					}
				}
				breached = reg.Collect(c.Now()).SendLimitBreaches["frames"]
				return NewBrain(w, q, out, c, cfg)
			}
			if err := runBotUnmoved(ctx, b, clock, &still); err != nil {
				t.Fatalf("Run = %v, want nil", err)
			}
			if !built {
				t.Fatal("the session never built its brain")
			}
			if breached != tt.want {
				t.Errorf("frames breached = %d, want %d", breached, tt.want)
			}
			sent := 0
			for _, g := range n.played {
				for _, op := range g.sent {
					if op == opcode.GameClientRequestItemList {
						sent++
					}
				}
			}
			if sent != tt.frames {
				t.Errorf("frames on the connection = %d, want all %d", sent, tt.frames)
			}
		})
	}
}
