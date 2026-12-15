package botwire

import (
	"errors"
	"testing"

	"github.com/fatal10110/acis_golang/shared/opcode"
)

func TestDecodeEvent(t *testing.T) {
	tests := []struct {
		name string
		raw  []byte
		want Event
	}{
		{"ServerClose", packet(opcode.GameServerServerClose), ServerClose{}},
		{"LeaveWorld", packet(opcode.GameServerLeaveWorld), LeaveWorld{}},
		{"ActionFailed", packet(opcode.GameServerActionFailed), ActionFailed{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := DecodeEvent(tt.raw)
			if err != nil || !ok {
				t.Fatalf("DecodeEvent = %v, %v, %v", got, ok, err)
			}
			if got != tt.want {
				t.Fatalf("DecodeEvent = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestDecodeEventRejects(t *testing.T) {
	for _, raw := range [][]byte{
		packet(opcode.GameServerServerClose, 0),
		packet(opcode.GameServerLeaveWorld, 0),
		packet(opcode.GameServerActionFailed, 0),
	} {
		if _, _, err := DecodeEvent(raw); !errors.Is(err, ErrTrailingBytes) {
			t.Errorf("% x: DecodeEvent error = %v, want %v", raw, err, ErrTrailingBytes)
		}
	}
}
