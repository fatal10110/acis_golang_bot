package brain

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestSendGateIsStampedAtTheWrite holds the kernel's send to the write
// instant of the gate (#1383): a pass that stalled between its decision and
// the write stamps the gate when the frame went out, and a frame decided at
// the gap but written inside it is held back, not written early. The send
// guard counts at the write, so a gap kept only between decisions let frames
// reach it inside the floor.
func TestSendGateIsStampedAtTheWrite(t *testing.T) {
	emote := func() botclient.Action { return sendAction(botclient.ActEmote) }
	const gap = 3 * time.Second
	tests := []struct {
		name string
		// firstStall is how long the first emote's write comes after its decision at t0.
		firstStall time.Duration
		// decided is when the second is decided; stall is how late its write is.
		decided, stall time.Duration
		want           bool
	}{
		{"on time, a gap apart", 0, gap, 0, true},
		{"the first written late, the second a gap after its decision", 2 * time.Second, gap, 0, false},
		{"the first written late, the second a gap after its write", 2 * time.Second, gap + 2*time.Second, 0, true},
		{"the second decided in the gap and written after it", 0, gap - time.Second, time.Second, true},
		{"the second decided in the gap and written in it", 0, gap - time.Second, time.Second / 2, false},
		{"the second decided at the gap", 0, gap, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.b.start(t0)
			r.clock.Advance(tt.firstStall)
			if ok, err := r.b.send(emote(), at(0)); err != nil || !ok {
				t.Fatalf("first emote: ok=%v err=%v", ok, err)
			}
			r.clock.Advance(tt.decided - tt.firstStall + tt.stall)
			before := r.out.count()
			ok, err := r.b.send(emote(), at(tt.decided))
			if err != nil || ok != tt.want {
				t.Fatalf("second emote: ok=%v err=%v, want ok=%v", ok, err, tt.want)
			}
			if wrote := r.out.count() - before; wrote != map[bool]int{true: 1, false: 0}[tt.want] {
				t.Errorf("second emote wrote %d frames", wrote)
			}
		})
	}
}
