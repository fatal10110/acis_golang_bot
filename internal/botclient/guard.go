package botclient

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// The send guard (docs/composition.md, "NB9, the seam and the guard"): a
// Sender under the session's brain, whichever brain it is, that holds every
// frame to the pacer's limits with a margin and, for now, only counts and
// logs a frame past one. It never drops a frame, returns no error of its own
// and changes nothing the bot writes: ending the session on a breach is a
// later change, after a run reads zero.
//
// Its numbers are the pacer's (pacing.go) with a margin, far inside the
// server's (160 frames a second, clientstats.go): every gap at 80 % of the
// pacer's, and a bucket two frames larger. The brain reads and stamps the
// pacer's gates at the write (WriteInstant), the check just before it and the
// stamp just after, with the guard's read between them, so two frames of a
// gate the pacer spaced a gap apart reach the guard at least a gap apart,
// whatever a stalled pass took (#1383). The margin covers what the pacer's
// own instants do not: the frame bucket's refill and the clock's resolution.
// The exact numbers would trip on that, and the server's would see nothing.
const (
	// guardFrame is the least time between two frames, 80 % of the pacer's
	// (time.Second / frameRate); the bucket refills one frame in it.
	guardFrame = time.Second / FrameRate * 4 / 5
	// guardBucket holds frameBurst+2 frames.
	guardBucket = (frameBurst + 2) * guardFrame
)

// guardGap is the least time between two frames of gate g at the guard.
func guardGap(g gate) time.Duration { return gateGaps[g] * 4 / 5 }

// opcodeGates is the gate of each gated client opcode; no opcode has two, and
// a frame of any other opcode passes the frame bucket only. The brain's own
// gate belongs to the kind of an action (Action.gate); TestGuardGates keeps
// the two in step.
var opcodeGates = map[byte]gate{
	opcode.GameClientRequestSocialAction:       gateEmote,
	opcode.GameClientSay2:                      GateChat,
	opcode.GameClientRequestBypassToServer:     gateBypass,
	opcode.GameClientRequestSiegeAttackerList:  gateBypass,
	opcode.GameClientRequestSiegeDefenderList:  gateBypass,
	opcode.GameClientRequestDropItem:           GateDrop,
	opcode.GameClientRequestRecipeItemMakeSelf: gateCraft,
	opcode.GameClientRequestCrystallizeItem:    gateCraft,
	opcode.GameClientRequestRecipeShopMakeItem: gateCraft,
	opcode.GameClientMultiSellChoose:           gateMultiSell,
}

// gateLimits names the metric of each gate's breach.
var gateLimits = [gateCount]botmetrics.SendLimit{
	gateEmote: botmetrics.SendEmote, GateChat: botmetrics.SendChat, gateBypass: botmetrics.SendBypass,
	GateDrop: botmetrics.SendDrop, gateCraft: botmetrics.SendCraft, gateMultiSell: botmetrics.SendMultiSell,
}

// sendGuard is the guard. It is owned by the brain goroutine, the
// connection's only writer while the brain runs; its counters are the bot's
// atomics.
type sendGuard struct {
	out     Sender
	clock   Clock
	metrics *botmetrics.Bot
	log     *slog.Logger
	// credit is what the bucket holds at filled, the last frame's instant.
	credit time.Duration
	filled time.Time
	// last is the last frame of each gate, zero before the first.
	last [gateCount]time.Time
	// logged is set once a limit has logged in this session.
	logged [botmetrics.SendLimits]bool
}

// newSendGuard returns a guard over out for a session starting to play at
// now: a full bucket and every gate free, so the frames of entering the game
// are not counted. A nil metrics or log counts or logs nothing.
func newSendGuard(out Sender, clock Clock, now time.Time, metrics *botmetrics.Bot, log *slog.Logger) *sendGuard {
	return &sendGuard{out: out, clock: clock, metrics: metrics, log: log, credit: guardBucket, filled: now}
}

// Send counts the frame against the limits at the guard's own instant, then
// writes it, whatever the count, and returns the write's error.
func (s *sendGuard) Send(payload []byte) error {
	var op byte
	if len(payload) > 0 {
		op = payload[0]
	}
	s.observe(op, s.clock.Now())
	return s.out.Send(payload)
}

// observe records a frame of opcode op written at at: it spends the bucket
// and the gate's last instant, and counts each limit the frame breaks.
func (s *sendGuard) observe(op byte, at time.Time) {
	s.credit = min(guardBucket, s.credit+at.Sub(s.filled))
	s.filled = at
	if s.credit < guardFrame {
		s.breach(botmetrics.SendFrames, op, "bucket short", guardFrame-s.credit, guardFrame)
	}
	s.credit -= guardFrame
	g := opcodeGates[op]
	if g == gateNone {
		return
	}
	if last := s.last[g]; !last.IsZero() && at.Sub(last) < guardGap(g) {
		s.breach(gateLimits[g], op, "after the last frame of the gate", at.Sub(last), guardGap(g))
	}
	s.last[g] = at
}

// breach counts one frame past limit l, and logs the first of each limit in
// the session: the counters carry the volume.
func (s *sendGuard) breach(l botmetrics.SendLimit, op byte, what string, got, want time.Duration) {
	s.metrics.SendLimitBreach(l)
	if s.log == nil || s.logged[l] {
		return
	}
	s.logged[l] = true
	s.log.Warn("send limit breached: the frame went out", "limit", botmetrics.SendLimitName(l), "opcode", fmt.Sprintf("%#02x", op), "what", what, "got", got, "want", want)
}
