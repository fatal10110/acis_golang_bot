package botclient

import (
	"errors"
	"fmt"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
)

// The seam of the limits check (docs/composition.md section 1, BT4): the
// pacing limits seen from outside, over the frames a brain wrote. The numbers
// are stated here and not read from pacing.go: a check that shared them would
// move with the pacer it checks. The driver's instants are the brain's own, so
// the check holds them exactly, in whole nanoseconds.

const (
	// limitFrame is the refill one frame takes (5 frames a second), and
	// limitBucket what a full bucket holds (a burst of 10).
	limitFrame  = 200 * time.Millisecond
	limitBucket = 10 * limitFrame
)

// frameLimit is a reuse gate and the least time between two frames of it.
type frameLimit struct {
	gate string
	gap  time.Duration
}

var (
	emoteLimit     = frameLimit{"emote", 3 * time.Second}
	chatLimit      = frameLimit{"chat", 3 * time.Second}
	bypassLimit    = frameLimit{"bypass", 500 * time.Millisecond}
	dropLimit      = frameLimit{"drop", 2 * time.Second}
	craftLimit     = frameLimit{"craft", 500 * time.Millisecond}
	multiSellLimit = frameLimit{"multisell", 500 * time.Millisecond}
)

// frameLimits is the gate of each gated client opcode; no opcode has two, and
// a frame of any other opcode passes the frame bucket only. TestLimitsGates
// keeps it in step with Action.gate.
var frameLimits = map[byte]frameLimit{
	opcode.GameClientRequestSocialAction:       emoteLimit,
	opcode.GameClientSay2:                      chatLimit,
	opcode.GameClientRequestBypassToServer:     bypassLimit,
	opcode.GameClientRequestSiegeAttackerList:  bypassLimit,
	opcode.GameClientRequestSiegeDefenderList:  bypassLimit,
	opcode.GameClientRequestDropItem:           dropLimit,
	opcode.GameClientRequestRecipeItemMakeSelf: craftLimit,
	opcode.GameClientRequestCrystallizeItem:    craftLimit,
	opcode.GameClientRequestRecipeShopMakeItem: craftLimit,
	opcode.GameClientMultiSellChoose:           multiSellLimit,
}

// Limits holds one session's frames to the pacing limits.
type Limits struct {
	// credit is what the bucket holds at filled, the last frame's instant.
	credit time.Duration
	filled time.Time
	// gates is the last frame of each gate that has had one.
	gates map[string]time.Time
}

// Start begins a session at at, with a full bucket and every gate free.
func (l *Limits) Start(at time.Time) {
	*l = Limits{credit: limitBucket, filled: at, gates: map[string]time.Time{}}
}

// Check counts the frame f, the next one the session wrote, and says which
// limits it breaks, nil for none.
func (l *Limits) Check(f Sent) error {
	var broken []error
	l.credit = min(limitBucket, l.credit+f.At.Sub(l.filled))
	l.filled = f.At
	if l.credit < limitFrame {
		broken = append(broken, fmt.Errorf("frame %#02x of rule %q: the frame bucket is %s short", f.Frame[0], f.Rule, limitFrame-l.credit))
	}
	l.credit -= limitFrame
	if lim, ok := frameLimits[f.Frame[0]]; ok {
		if last, seen := l.gates[lim.gate]; seen && f.At.Sub(last) < lim.gap {
			broken = append(broken, fmt.Errorf("frame %#02x of rule %q: %s after the last %s frame, want %s", f.Frame[0], f.Rule, f.At.Sub(last), lim.gate, lim.gap))
		}
		l.gates[lim.gate] = f.At
	}
	return errors.Join(broken...)
}
