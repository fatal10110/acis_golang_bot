package botclient

import "testing"

// TestMarketSurface holds the exported names to the unexported ones they stand for.
func TestMarketSurface(t *testing.T) {
	if StoreTypeSell != storeTypeSell || StoreTypeBuy != storeTypeBuy || StoreTypeManufacture != storeTypeManufacture ||
		StoreKindSell != storeSell || StoreKindBuy != storeBuy || StoreKindManufacture != storeManufacture ||
		MsgMissingS2S1ToCreate != msgMissingS2S1ToCreate || MsgNotEnoughAdena != msgNotEnoughAdena ||
		MsgNotEnoughMP != msgNotEnoughMP || MsgCantOperateStoreDuringCombat != msgCantOperateStoreDuringCombat ||
		ProjectCraftLevel != projectCraftLevel {
		t.Error("an exported name differs from the one it stands for")
	}
	var k storeKind = StoreKindSell
	var e StoreKind = k
	if e != storeSell {
		t.Error("StoreKind is not storeKind")
	}
}
