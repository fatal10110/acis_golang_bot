package botclient

import (
	"github.com/fatal10110/acis_golang/shared/model/henna"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// System messages of the Symbol Maker (serverpackets/henna.go,
// systemmessage.go). YouNotEnoughAdena is msgNotEnoughAdena.
const (
	msgNotEnoughItems = 351
	msgCantDrawSymbol = 899
	msgSymbolsFull    = 900
)

// hennaDrawDyes is how many of a symbol's dye one draw takes. The adena a
// removal costs is henna.Henna.RemovePrice.
const hennaDrawDyes = henna.DrawAmount

// hennaEquipAction draws symbolID.
func hennaEquipAction(symbolID int32) Action {
	return Action{kind: ActHennaEquip, payload: botwire.EncodeRequestHennaEquip(symbolID), item: symbolID}
}

// hennaUnequipAction removes the worn symbolID.
func hennaUnequipAction(symbolID int32) Action {
	return Action{kind: ActHennaUnequip, payload: botwire.EncodeRequestHennaUnequip(symbolID), item: symbolID}
}
