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
// frame to the pacer's limits with a margin. Two lines, one inside the other:
//
//   - The count line, at 80 % of the pacer's numbers: a frame past it is
//     counted (botmetrics.SendLimitBreach), logged once a limit and written.
//     This is the early warning, and a clean run reads zero.
//   - The stop line, wider: a frame past it is not written, and is counted as
//     a stop (botmetrics.SendLimitStop) and not as a breach. The guard ends the
//     session with ErrSendLimit, and every frame after it, the brain's own
//     Logout and what its releases send included, is dropped with the same
//     error. The session stops the bot and does not redial (afterSession): a
//     brain that floods is deterministic, and the remedy is the flag that
//     switches the brain.
//
// Its numbers are the pacer's (pacing.go) with a margin, far inside the
// server's (160 frames a second, clientstats.go). The brain reads and stamps
// the pacer's gates at the write (WriteInstant), the check just before it and
// the stamp just after, with the guard's read between them, so two frames of a
// gate the pacer spaced a gap apart reach the guard at least a gap apart,
// whatever a stalled pass took (#1383). A short gap at the guard is therefore
// a fault of the brain, not jitter of the bot's clock or a late flush of a
// stalled pass: what is left to cover is the frame bucket's refill, the
// clock's resolution and an isolated slip, which the count line's 20 % holds
// (0 breaches in the runs of 2026-12-22 and 2026-12-25).
//
// The stop line is half of the pacer's gap, and a bucket twice the count
// line's: a frame spaced less than half a gap, or the 25th of a burst the
// pacer allows ten of, is no slip of an instant. The 30 % of a gap between
// the lines is the margin that keeps a counted frame from ending a bot: it is
// 900 ms of an emote's 3 s, and 150 ms of a bypass's 500 ms, orders above any
// resolution of the clock and far above a refill's rounding. The server
// refuses a gated frame early silently and kicks only on a flood of frames
// (160 a second; the guard's bucket allows 6.25 a second), so the stop is the
// backstop of the brain's own pacing and protects the account, not the line.
const (
	// guardFrame is the least time between two frames, 80 % of the pacer's
	// (time.Second / frameRate); the bucket refills one frame in it.
	guardFrame = time.Second / FrameRate * 4 / 5
	// guardBucket holds frameBurst+2 frames.
	guardBucket = (frameBurst + 2) * guardFrame
	// guardStopCredit is the least credit a frame is spent at: the bucket's
	// worth below the count line's, so a burst past frameBurst+2 frames at
	// one instant stops at the 25th.
	guardStopCredit = guardFrame - guardBucket
)

// guardGap is the least time between two frames of gate g at the guard, the
// count line.
func guardGap(g gate) time.Duration { return gateGaps[g] * 4 / 5 }

// guardStopGap is the least time between two frames of gate g that the guard
// writes: half of the pacer's, the stop line.
func guardStopGap(g gate) time.Duration { return gateGaps[g] / 2 }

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
// connection's only writer while the brain runs, and by play once the brain
// has returned; its counters are the bot's atomics. It is one session's, and
// one bot's: a stop touches no other bot.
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
	// stopped is the error of the stop, nil before it; once set it is final.
	stopped error
}

// newSendGuard returns a guard over out for a session starting to play at
// now: a full bucket and every gate free, so the frames of entering the game
// are not counted. A nil metrics or log counts or logs nothing.
func newSendGuard(out Sender, clock Clock, now time.Time, metrics *botmetrics.Bot, log *slog.Logger) *sendGuard {
	return &sendGuard{out: out, clock: clock, metrics: metrics, log: log, credit: guardBucket, filled: now}
}

// Send counts the frame against the limits at the guard's own instant, then
// writes it and returns the write's error. A frame past the stop line is not
// written: the guard stops, and returns ErrSendLimit for it and for every
// frame after.
func (s *sendGuard) Send(payload []byte) error {
	if s.stopped != nil {
		return s.stopped
	}
	var op byte
	if len(payload) > 0 {
		op = payload[0]
	}
	s.observe(op, s.clock.Now())
	if s.stopped != nil {
		return s.stopped
	}
	return s.out.Send(payload)
}

// observe records a frame of opcode op written at at: it spends the bucket
// and the gate's last instant. A frame past a stop line stops the guard
// (s.stopped is then set, the frame is not to be written) and is counted as a
// stop only; a frame to be written is counted against each limit of the count
// line it breaks.
func (s *sendGuard) observe(op byte, at time.Time) {
	s.credit = min(guardBucket, s.credit+at.Sub(s.filled))
	s.filled = at
	if s.credit < guardStopCredit {
		s.stop(botmetrics.SendFrames, op, "bucket short", guardFrame-s.credit, guardFrame-guardStopCredit)
		return
	}
	bucketShort := s.credit < guardFrame
	short := guardFrame - s.credit
	s.credit -= guardFrame
	var gapped bool
	var gap time.Duration
	g := opcodeGates[op]
	if g != gateNone {
		last := s.last[g]
		s.last[g] = at
		gap = at.Sub(last)
		gapped = !last.IsZero() && gap < guardGap(g)
		if gapped && gap < guardStopGap(g) {
			s.stop(gateLimits[g], op, "after the last frame of the gate", gap, guardStopGap(g))
			return
		}
	}
	// The frame is written: what it broke of the count line is counted.
	if bucketShort {
		s.breach(botmetrics.SendFrames, op, "bucket short", short, guardFrame)
	}
	if gapped {
		s.breach(gateLimits[g], op, "after the last frame of the gate", gap, guardGap(g))
	}
}

// stop ends the guard at limit l: the frame is dropped, the bot's counter and
// the log say why once, and the error is what every Send returns from now on.
func (s *sendGuard) stop(l botmetrics.SendLimit, op byte, what string, got, want time.Duration) {
	s.stopped = fmt.Errorf("%w: %s, opcode %#02x, %s: %s, the stop line is %s", ErrSendLimit, botmetrics.SendLimitName(l), op, what, got, want)
	s.metrics.SendLimitStop(l)
	if s.log != nil {
		s.log.Error("send limit passed: the frame is dropped and the bot stops", "limit", botmetrics.SendLimitName(l), "opcode", fmt.Sprintf("%#02x", op), "what", what, "got", got, "want", want)
	}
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
