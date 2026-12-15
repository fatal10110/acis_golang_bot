package botwire

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/testsupport/decodefuzz"
)

// FuzzDecodeEvent: any non-empty frame decodes or fails without panicking,
// within a heap budget bounded by its length, and an accepted frame decodes
// to the same event again.
func FuzzDecodeEvent(f *testing.F) {
	for _, tt := range worldCases() {
		f.Add(tt.raw)
	}
	for _, tt := range itemCases() {
		f.Add(tt.raw)
	}
	f.Add(packet(opcode.GameServerLeaveWorld))
	f.Add([]byte{opcode.GameServerUserInfo, 1})
	for _, tt := range socialCases() {
		f.Add(tt.raw)
	}
	f.Add([]byte{0xfe, 0x1b, 0x00})
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) == 0 {
			return // GameConn.Read rejects empty frames
		}
		decodefuzz.Bounded(t, "DecodeEvent", raw, func() { _, _, _ = DecodeEvent(raw) })
		ev, ok, err := DecodeEvent(raw)
		if err != nil || !ok {
			return
		}
		again, _, _ := DecodeEvent(raw)
		if !reflect.DeepEqual(again, ev) {
			t.Fatalf("DecodeEvent not repeatable: %v then %v", ev, again)
		}
	})
}
