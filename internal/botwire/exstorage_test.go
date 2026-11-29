package botwire

import (
	"errors"
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/commons/wire"
)

// TestDecodeExStorageMaxCount: the frame laid out byte by byte as
// FrameExStorageMaxCount writes it (a dwarf's limits: 100 inventory slots,
// 120 warehouse, 20 freight, 4 sell rows, 5 buy rows, 50 dwarven and 50
// common recipes) decodes whole; a byte more or less is an error.
func TestDecodeExStorageMaxCount(t *testing.T) {
	raw := []byte{
		0xfe, 0x2e, 0x00,
		100, 0, 0, 0,
		120, 0, 0, 0,
		20, 0, 0, 0,
		4, 0, 0, 0,
		5, 0, 0, 0,
		50, 0, 0, 0,
		50, 0, 0, 0,
	}
	want := ExStorageMaxCount{Inventory: 100, Warehouse: 120, Freight: 20, SellStore: 4, BuyStore: 5, DwarfRecipe: 50, CommonRecipe: 50}
	ev, ok, err := DecodeEvent(raw)
	if err != nil || !ok || !reflect.DeepEqual(ev, want) {
		t.Fatalf("DecodeEvent = %+v, %v, %v; want %+v", ev, ok, err, want)
	}
	if _, _, err := DecodeEvent(append(raw, 0)); !errors.Is(err, ErrTrailingBytes) {
		t.Errorf("trailing byte: %v, want ErrTrailingBytes", err)
	}
	if _, _, err := DecodeEvent(raw[:len(raw)-1]); !errors.Is(err, wire.ErrShortPacket) {
		t.Errorf("short by a byte: %v, want ErrShortPacket", err)
	}
}
