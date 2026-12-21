package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// stalledSender stands between the brain and its writer and holds up every
// other frame: the clock moves on by delay before the frame is written, as
// when a process starved of CPU is slow between its decision and the write.
type stalledSender struct {
	out   botclient.Sender
	clock *botclient.FakeClock
	delay time.Duration
	n     int
}

func (s *stalledSender) Send(p []byte) error {
	if s.n++; s.n%2 == 1 {
		s.clock.Advance(s.delay)
	}
	return s.out.Send(p)
}

// later is the later of a and b.
func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// nextWrite plays the timer on to the next frame, as spec.next does, but a
// wake that the stall made late comes when the clock stands, not at its due.
func (s *spec) nextWrite(clock *botclient.FakeClock, within time.Duration) botclient.Sent {
	s.t.Helper()
	deadline := s.now.Add(within)
	for len(s.sent) == 0 {
		due := s.d.Due()
		if due.IsZero() || due.After(deadline) {
			s.t.Fatalf("no frame within %s", within)
		}
		s.now = later(due, clock.Now())
		if _, err := s.d.Wake(s.now); err != nil {
			s.t.Fatalf("wake: %v", err)
		}
		s.sent = append(s.sent, s.d.Sent()...)
	}
	f := s.sent[0]
	s.sent = s.sent[1:]
	return f
}

// Features: kernel, siege.
//
// TestSpecGateHoldsWhenTheWriteIsLate: the pacer's gate spaces the frames
// of a gate by what the server flood-protects, whatever the time between a
// frame's decision and its write (#1383). A bot in a siege asks the castles'
// lists through the bypass gate (500 ms), and every other request is written
// late. The request after a late one still leaves its full gap after the
// late one was written: the send guard counts at the write and holds 4/5 of
// the gap, and a stall past the fifth let frames inside it.
func TestSpecGateHoldsWhenTheWriteIsLate(t *testing.T) {
	const gap = 500 * time.Millisecond
	for _, delay := range []time.Duration{0, 100 * time.Millisecond, 300 * time.Millisecond} {
		t.Run(delay.String(), func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.PvP.Siege = true
			cfg.Travel = &botclient.TravelMap{}
			cfg.ReactMin, cfg.ReactMax = 400*time.Millisecond, 400*time.Millisecond
			var clock *botclient.FakeClock
			s := newSpecBuilt(t, cfg, func(w *botclient.World, q *botclient.Events, out botclient.Sender, c botclient.Clock, cfg botclient.BrainConfig, brain func(botclient.Sender) botclient.Stepped) botclient.Stepped {
				clock = c.(*botclient.FakeClock)
				return brain(&stalledSender{out: out, clock: clock, delay: delay})
			})
			self := me(0, 40, 0)
			s.enter(self)
			self.Relation = botwire.UserRelationSiegeAttacker
			s.feed(self)
			var last time.Time
			for castle := int32(1); castle <= 9; castle++ {
				f := s.nextWrite(clock, 30*time.Second)
				if !last.IsZero() && f.At.Sub(last) < gap {
					t.Errorf("castle %d: written %s after the last request, the bypass gap is %s", castle, f.At.Sub(last), gap)
				}
				last = f.At
				s.now = later(s.now, clock.Now())
				s.feed(vitals(100-castle, 100))
			}
		})
	}
}
