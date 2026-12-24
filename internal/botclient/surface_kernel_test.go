package botclient

import (
	"errors"
	"io"
	"testing"
)

// TestSurfaceKernel: what a package outside builds and reads of the session's
// and the decode accounting's types.
func TestSurfaceKernel(t *testing.T) {
	t.Run("ConnLost", func(t *testing.T) {
		for _, err := range []error{nil, io.EOF} {
			if got := NewConnLost(err).Err(); got != err {
				t.Errorf("NewConnLost(%v).Err() = %v", err, got)
			}
		}
	})
	t.Run("key", func(t *testing.T) {
		tests := []struct {
			raw []byte
			op  byte
			sub uint16
		}{
			{[]byte{0x04}, 0x04, 0},
			{[]byte{0xfe, 0x12, 0x00}, 0xfe, 0x12},
			{[]byte{0xfe, 0x34, 0x12}, 0xfe, 0x1234},
			{nil, 0, 0},
		}
		for _, tt := range tests {
			k := frameKey(tt.raw)
			if k.Op() != tt.op || k.Sub() != tt.sub {
				t.Errorf("frameKey(%x) = %#x %#x, want %#x %#x", tt.raw, k.Op(), k.Sub(), tt.op, tt.sub)
			}
		}
	})
	t.Run("DecodeSkipped", func(t *testing.T) {
		d := NewDecodeSkipped([]byte{0xfe, 0x12, 0x00, 9}, io.EOF)
		if k := d.Key(); k.Op() != 0xfe || k.Sub() != 0x12 || d.Length() != 4 || d.Err() != io.EOF {
			t.Errorf("NewDecodeSkipped = %v %d %v", d.Key(), d.Length(), d.Err())
		}
	})
	t.Run("burst", func(t *testing.T) {
		boom := errors.New("short")
		var s BurstSkips
		s = s.add([]byte{0x47, 1, 2}, boom)
		s = s.add([]byte{0x47}, io.EOF)
		var cfg BrainConfig
		cfg.SetBurstSkips(s)
		got := cfg.BurstSkips()[opcodeKey{op: 0x47}]
		if got.Count() != 2 || got.Length() != 3 || got.Err() != boom {
			t.Errorf("burst skip = %d %d %v, want 2 3 %v", got.Count(), got.Length(), got.Err(), boom)
		}
	})
}
