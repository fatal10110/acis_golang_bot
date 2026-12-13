package botwire

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang/shared/opcode"
)

// TestDecodeObtainMessage pins the obtain notices' item and count to the
// server's writers (serverpackets/systemmessage.go): FrameSystemMessageNumber,
// FrameSystemMessageItemNameNumber, FrameSystemMessageItemNameItemNumber and
// an item count alone (network/inventory.go itemObtainedFrame).
func TestDecodeObtainMessage(t *testing.T) {
	const itemName, itemNumber = 3, 6
	tests := []struct {
		name string
		raw  []byte
		want SystemMessage
	}{
		{"a count alone", packet(opcode.GameServerSystemMessage, 52, 1, itemNumber, 700), SystemMessage{ID: 52, Number: 700}},
		{"an item, then a number", packet(opcode.GameServerSystemMessage, 29, 2, itemName, 57, sysParamNumber, 40), SystemMessage{ID: 29, Item: 57, Number: 40}},
		{"an item, then a count", packet(opcode.GameServerSystemMessage, 53, 2, itemName, 57, itemNumber, 40), SystemMessage{ID: 53, Item: 57, Number: 40}},
		{"an item alone", packet(opcode.GameServerSystemMessage, 30, 1, itemName, 57), SystemMessage{ID: 30, Item: 57}},
	}
	for _, tt := range tests {
		ev, ok, err := DecodeEvent(tt.raw)
		if err != nil || !ok {
			t.Fatalf("%s: DecodeEvent = %v, %v", tt.name, ok, err)
		}
		if !reflect.DeepEqual(ev, tt.want) {
			t.Errorf("%s: got %+v, want %+v", tt.name, ev, tt.want)
		}
	}
}
