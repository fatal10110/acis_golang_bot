package botclient_test

// The gear's specs (docs/new-brain.md section 2, package gear): the bot wears
// the best piece it carries, seen from outside. The frames of its errands are
// read through gearFrame, which the enchant and dye specs read theirs with
// too: a frame the suite has no decoder for (RequestEnchantItem,
// RequestHennaEquip, RequestHennaUnequip) is compared raw with the encoder's
// bytes, which round-trip against the shared module's decoders (botwire
// client_fields_test.go), the way the market's specs read its store frames.

import (
	"bytes"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// gearFrame plays s on to the next frame rule wrote and returns it raw. What
// the bot writes between, under no rule (its position reports) or under
// another, is passed over.
func (s *spec) gearFrame(rule string, within time.Duration) botclient.Sent {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		for len(s.sent) > 0 {
			f := s.sent[0]
			s.sent = s.sent[1:]
			if f.Rule == rule {
				return f
			}
		}
		due := s.d.Due()
		if due.IsZero() || due.After(deadline) {
			s.t.Fatalf("no frame of %q within %s", rule, within)
		}
		s.now = due
		if _, err := s.d.Wake(due); err != nil {
			s.t.Fatalf("wake: %v", err)
		}
		s.sent = append(s.sent, s.d.Sent()...)
	}
}

// gearWantRaw fails the spec unless the next frame rule writes, within the
// bound, is exactly want.
func (s *spec) gearWantRaw(rule string, within time.Duration, want []byte) {
	s.t.Helper()
	if f := s.gearFrame(rule, within); !bytes.Equal(f.Frame, want) {
		s.t.Fatalf("next frame of %q = %x, want %x", rule, f.Frame, want)
	}
}

// gearWantUse fails the spec unless the next frame rule writes, within the
// bound, is a UseItem of object obj.
func (s *spec) gearWantUse(rule string, within time.Duration, obj int32) {
	s.t.Helper()
	f := s.gearFrame(rule, within)
	p, err := botwire.DecodeClientPacket(f.Frame)
	if err != nil {
		s.t.Fatalf("frame of %q: %v", rule, err)
	}
	if want := (botwire.ClientUseItem{ObjectID: obj}); p != want {
		s.t.Fatalf("next frame of %q = %#v, want %#v", rule, p, want)
	}
}

// gearUses plays s on for d and returns the objects rule used (UseItem), in
// order, the frames of other rules passed over.
func (s *spec) gearUses(rule string, d time.Duration) []int32 {
	s.t.Helper()
	var objs []int32
	for _, f := range s.played(d) {
		if f.Rule != rule {
			continue
		}
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			s.t.Fatalf("frame of %q: %v", rule, err)
		}
		u, ok := p.(botwire.ClientUseItem)
		if !ok {
			s.t.Fatalf("frame of %q = %#v, want a UseItem", rule, p)
		}
		objs = append(objs, u.ObjectID)
	}
	return objs
}

// gearQuiet plays s on for d and fails the spec when rule writes a frame.
func (s *spec) gearQuiet(rule string, d time.Duration) {
	s.t.Helper()
	for _, f := range s.played(d) {
		if f.Rule == rule {
			s.t.Fatalf("%q wrote %x within %s, want it quiet", rule, f.Frame, d)
		}
	}
}
