package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/network/wireconst"
)

// ChooseInventoryItem asks the client to pick the item to enchant with the
// scroll it used: the scroll's template id, not its object id
// (serverpackets/enchant.go FrameChooseInventoryItem).
type ChooseInventoryItem struct{ ScrollItemID int32 }

// EnchantResult closes the enchant window with the outcome of a
// RequestEnchantItem (serverpackets/enchant.go FrameEnchantResult).
type EnchantResult struct{ Code EnchantCode }

// EnchantCode is an EnchantResult's outcome (serverpackets.EnchantResult).
type EnchantCode int32

// EnchantResult codes.
const (
	EnchantSuccess            EnchantCode = EnchantCode(wireconst.EnchantResultSuccess)
	EnchantBrokenWithCrystals EnchantCode = EnchantCode(wireconst.EnchantResultBrokenWithCrystals)
	EnchantCancelled          EnchantCode = EnchantCode(wireconst.EnchantResultCancelled)
	EnchantUnsuccess          EnchantCode = EnchantCode(wireconst.EnchantResultUnsuccess)
	EnchantBrokenNoCrystals   EnchantCode = EnchantCode(wireconst.EnchantResultBrokenNoCrystals)
)

func (ChooseInventoryItem) IsEvent() {}

func (EnchantResult) IsEvent() {}

func chooseInventoryItemEvent(p gameserver.ChooseInventoryItem) Event {
	return ChooseInventoryItem{ScrollItemID: p.ItemID}
}

func enchantResultEvent(p gameserver.EnchantResult) Event {
	return EnchantResult{Code: EnchantCode(p.Result)}
}

// EncodeRequestEnchantItem enchants the carried or worn item objectID with
// the scroll the last UseItem selected (clientpackets/item_ops.go
// DecodeRequestEnchantItem: one int32; the server ignores a 0).
func EncodeRequestEnchantItem(objectID int32) []byte {
	return clientFrame(gameclient.EncodeRequestEnchantItem, gameclient.RequestEnchantItem{ObjectID: objectID})
}
