package botwire

import (
	"bytes"
	"errors"
	"testing"
)

// Hand-written layouts of the packets operational safety rests on, beside the
// encoder tests: the refusals of the login exchange, the game server's
// handshake replies, the two packets that end a session and ActionFailed.
// Opcodes and field orders are written out literally.

// TestLoginRefusalReasons: a refusal is read whatever follows its reason, so
// the credential breaker always counts a LoginFail.
func TestLoginRefusalReasons(t *testing.T) {
	tests := []struct {
		name   string
		reason func([]byte) int32
		frame  []byte
		want   int32
	}{
		{"LoginFail", LoginFailReason, packet(0x01, 3), 3},
		{"LoginFail padded", LoginFailReason, padded(packet(0x01, 2)), 2},
		{"LoginFail longer than the layout", LoginFailReason, padded(packet(0x01, 2, 9, 9, 9)), 2},
		{"LoginFail short", LoginFailReason, packet(0x01, byte(2)), 0},
		{"PlayFail", PlayFailReason, padded(packet(0x06, byte(0x0f))), 0x0f},
		{"AccountKicked", AccountKickedReason, padded(packet(0x02, 0x20)), 0x20},
	}
	for _, tt := range tests {
		if got := tt.reason(tt.frame); got != tt.want {
			t.Errorf("%s reason = %d, want %d", tt.name, got, tt.want)
		}
	}
}

// TestLoginRepliesRejected: a reply that carries keys or servers is read only
// at the length the login crypt pads its packet to, with its own opcode.
func TestLoginRepliesRejected(t *testing.T) {
	playOk := packet(0x07, 33, -44)
	for name, frame := range map[string][]byte{
		"unpadded":     playOk,
		"a block long": append(padded(playOk), make([]byte, 8)...),
		"another op":   padded(packet(0x06, byte(1))),
		"empty":        nil,
	} {
		if _, _, err := DecodePlayOk(frame); err == nil {
			t.Errorf("%s PlayOk decoded without error", name)
		}
	}
}

// charSelected is CharSelected of name: name, object id, title, session id,
// clan id, a zero, sex, race, class, a one, x, y, z, hp, mp, sp, exp, level,
// karma, pk kills, six attributes, 32 zeros, game time, a zero, the class
// again and four zeros (charselected.go).
func charSelected(name string) []byte {
	fields := []any{
		name, 0x10000001, "", 0x1234, 0, 0, 1, 1, 18, 1, -71000, 258000, -3100,
		make([]byte, 16), // hp, mp
		7, make([]byte, 8), 3, 0, 0, 21, 30, 43, 25, 30, 11, make([]byte, 32*4), 720, 0, 18, 0, 0, 0, 0,
	}
	return packet(0x15, fields...)
}

func TestDecodeHandshakeReplies(t *testing.T) {
	if got, err := DecodeAuthLoginFail(packet(0x14, 4)); err != nil || got != 4 {
		t.Errorf("AuthLoginFail = %d, %v; want 4", got, err)
	}
	if err := DecodeCharCreateOk(packet(0x19, 1)); err != nil {
		t.Errorf("CharCreateOk: %v", err)
	}
	if got, err := DecodeCharCreateFail(packet(0x1a, 2)); err != nil || got != 2 {
		t.Errorf("CharCreateFail = %d, %v; want 2", got, err)
	}
	if got, err := DecodeCharSelected(charSelected("bot7")); err != nil || got != (Selected{Name: "bot7", GameMinute: 720}) {
		t.Errorf("CharSelected = %+v, %v; want bot7 at minute 720", got, err)
	}
	for name, err := range map[string]error{
		"AuthLoginFail trailing": second(DecodeAuthLoginFail(packet(0x14, 4, byte(0)))),
		"CharCreateOk other":     DecodeCharCreateOk(packet(0x19, 2)),
		"CharCreateFail short":   second(DecodeCharCreateFail(packet(0x1a, byte(2)))),
		"CharSelected trailing":  second(DecodeCharSelected(append(charSelected("bot7"), 0))),
		"CharSelected short":     second(DecodeCharSelected(packet(0x15, "bot7", 1))),
	} {
		if err == nil {
			t.Errorf("%s decoded without error", name)
		}
	}
}

// second is the error of a decoder's two results.
func second[T any](_ T, err error) error { return err }

// TestSessionEndLayouts: EnterWorld, Logout, ServerClose, LeaveWorld and
// ActionFailed are their opcode alone.
func TestSessionEndLayouts(t *testing.T) {
	if got := EncodeEnterWorld(); !bytes.Equal(got, []byte{0x03}) {
		t.Errorf("EnterWorld = %x, want 03", got)
	}
	if got := EncodeLogout(); !bytes.Equal(got, []byte{0x09}) {
		t.Errorf("Logout = %x, want 09", got)
	}
	for op, want := range map[byte]Event{0x26: ServerClose{}, 0x7e: LeaveWorld{}, 0x25: ActionFailed{}} {
		if ev, ok, err := DecodeEvent([]byte{op}); err != nil || !ok || ev != want {
			t.Errorf("opcode %#x = %#v, %v, %v; want %#v", op, ev, ok, err, want)
		}
		if ev, ok, err := DecodeEvent([]byte{op, 0}); !errors.Is(err, ErrTrailingBytes) || ok || ev != nil {
			t.Errorf("opcode %#x with a byte more = %#v, %v, %v; want ErrTrailingBytes", op, ev, ok, err)
		}
	}
}
