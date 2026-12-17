package botclient

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Parameter types of a SystemMessage (serverpackets/systemmessage.go).
const (
	sysParamText       int32 = 0
	sysParamNumber     int32 = 1
	sysParamItemName   int32 = 3
	sysParamItemNumber int32 = 6
)

// TestMarketMessages: each deal and order message, framed as the server
// frames it (network/privatestore.go storeDealFrame, network/recipe.go
// workshopCraftFrame), decodes to its id with the other side's name, the
// item and the first number or item count.
func TestMarketMessages(t *testing.T) {
	const crafter, iron, price = "bot8", int32(1869), int32(300)
	tests := []struct {
		name string
		raw  []byte
		want SystemMessage
	}{
		{
			"order made, the customer's",
			packet(opcode.GameServerSystemMessage, int32(MsgS1CreatedS2ForS3Adena), int32(3),
				sysParamText, crafter, sysParamItemName, iron, sysParamItemNumber, price),
			SystemMessage{ID: MsgS1CreatedS2ForS3Adena, Text: [2]string{crafter}, Item: iron, Number: price},
		},
		{
			"order made, several units, the crafter's",
			packet(opcode.GameServerSystemMessage, int32(MsgS2S3SCreatedForS1ForS4Adena), int32(4),
				sysParamText, crafter, sysParamNumber, int32(5), sysParamItemName, iron, sysParamItemNumber, price),
			SystemMessage{ID: MsgS2S3SCreatedForS1ForS4Adena, Text: [2]string{crafter}, Item: iron, Number: 5},
		},
		{
			"order failed, the customer's",
			packet(opcode.GameServerSystemMessage, int32(MsgS1FailedToCreateS2ForS3Adena), int32(3),
				sysParamText, crafter, sysParamItemName, iron, sysParamItemNumber, price),
			SystemMessage{ID: MsgS1FailedToCreateS2ForS3Adena, Text: [2]string{crafter}, Item: iron, Number: price},
		},
		{
			"stack sold to a buy store, the seller's",
			packet(opcode.GameServerSystemMessage, int32(msgS1PurchasedS3S2S), int32(3),
				sysParamText, crafter, sysParamItemName, iron, sysParamNumber, int32(25)),
			SystemMessage{ID: msgS1PurchasedS3S2S, Text: [2]string{crafter}, Item: iron, Number: 25},
		},
		{
			"buy list over its limit",
			packet(opcode.GameServerSystemMessage, int32(msgExceededTheMaximum), int32(0)),
			SystemMessage{ID: msgExceededTheMaximum},
		},
	}
	for _, tt := range tests {
		ev, ok, err := botwire.DecodeEvent(tt.raw)
		if err != nil || !ok {
			t.Fatalf("%s: DecodeEvent = %v, %v", tt.name, ok, err)
		}
		if !reflect.DeepEqual(ev, tt.want) {
			t.Errorf("%s: got %+v, want %+v", tt.name, ev, tt.want)
		}
	}
}

// TestWorldStorageLimits: an ExStorageMaxCount sets the store and recipe
// book limits, and a later one replaces them.
func TestWorldStorageLimits(t *testing.T) {
	w := newTestWorld(t)
	if w.Self.StorageLimits != (StorageLimits{}) {
		t.Fatalf("limits before any ExStorageMaxCount = %+v, want zero", w.Self.StorageLimits)
	}
	w.Apply(ExStorageMaxCount{Inventory: 100, Warehouse: 120, Freight: 20, SellStore: 4, BuyStore: 5, DwarfRecipe: 50, CommonRecipe: 50}, at(0))
	if want := (StorageLimits{SellStore: 4, BuyStore: 5, DwarfRecipe: 50, CommonRecipe: 50}); w.Self.StorageLimits != want {
		t.Fatalf("limits = %+v, want %+v", w.Self.StorageLimits, want)
	}
	w.Apply(ExStorageMaxCount{Inventory: 100, SellStore: 4, BuyStore: 5, DwarfRecipe: 60, CommonRecipe: 50}, at(1))
	if got := w.Self.StorageLimits.DwarfRecipe; got != 60 {
		t.Fatalf("dwarven recipe limit after a skill = %d, want 60", got)
	}
}
