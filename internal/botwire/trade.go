package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// SendTradeRequest asks the bot to trade with the player SenderID.
type SendTradeRequest struct{ SenderID int32 }

// TradeItem is an item row of the trade window (writeTradeItem in
// serverpackets/shop_trade.go). Count is the quantity the row is about: an
// add's added quantity, an availability row's quantity left.
type TradeItem struct {
	ObjectID, TemplateID     int32
	Count                    int32
	Category, SubCategory    uint16
	CustomType1, CustomType2 uint16
	BodySlot                 int32
	Enchant                  uint16
}

// TradeStart opens the trade window with the player PartnerID. Items are
// the items the bot may offer: in its inventory (not equipped), tradable
// and no quest item (availableTradeStartItems).
type TradeStart struct {
	PartnerID int32
	Items     []TradeItem
}

// TradeOwnAdd confirms an item the bot added to its offer.
type TradeOwnAdd struct{ Item TradeItem }

// TradeOtherAdd reports an item the partner added to its offer.
type TradeOtherAdd struct{ Item TradeItem }

// TradeAvail is a row of TradeItemUpdate: Mode 3 for a stackable item with
// some left, 2 otherwise.
type TradeAvail struct {
	Mode uint16
	Item TradeItem
}

// TradeItemUpdate refreshes what the bot may still offer after one of its
// adds. TradeUpdate (the one item added) and TradeItemUpdate (every item)
// share the opcode and the layout, so one event carries both.
type TradeItemUpdate struct{ Items []TradeAvail }

// TradePressOwnOk confirms the bot's own confirm of the trade.
type TradePressOwnOk struct{}

// TradePressOtherOk reports the partner's confirm of the trade.
type TradePressOtherOk struct{}

// SendTradeDone ends the trade: settled when Success, else cancelled.
type SendTradeDone struct{ Success bool }

func (SendTradeRequest) IsEvent() {}

func (TradeStart) IsEvent() {}

func (TradeOwnAdd) IsEvent() {}

func (TradeOtherAdd) IsEvent() {}

func (TradeItemUpdate) IsEvent() {}

func (TradePressOwnOk) IsEvent() {}

func (TradePressOtherOk) IsEvent() {}

func (SendTradeDone) IsEvent() {}

func sendTradeRequestEvent(p gameserver.SendTradeRequest) Event {
	return SendTradeRequest{SenderID: p.SenderID}
}

func tradeStartEvent(p gameserver.TradeStart) Event {
	return TradeStart{PartnerID: p.PartnerID, Items: rowsOrNil(p.Items, tradeItemOf)}
}

func tradeOwnAddEvent(p gameserver.TradeOwnAdd) Event {
	return TradeOwnAdd{Item: tradeItemOf(p.Item)}
}

func tradeOtherAddEvent(p gameserver.TradeOtherAdd) Event {
	return TradeOtherAdd{Item: tradeItemOf(p.Item)}
}

func tradeItemUpdateEvent(p gameserver.TradeItemUpdate) Event {
	return TradeItemUpdate{Items: rowsOrNil(p.Changes, func(c gameserver.TradeChange) TradeAvail {
		return TradeAvail{Mode: c.Mode, Item: tradeItemOf(c.Item)}
	})}
}

func sendTradeDoneEvent(p gameserver.SendTradeDone) Event {
	return SendTradeDone{Success: p.Success}
}

func tradeItemOf(it gameserver.TradeItem) TradeItem {
	return TradeItem{
		ObjectID: it.ObjectID, TemplateID: it.ItemID, Count: it.Count,
		Category: it.Category, SubCategory: it.SubCategory,
		CustomType1: it.CustomType1, CustomType2: it.CustomType2,
		BodySlot: it.BodyPart, Enchant: it.Enchant,
	}
}

// EncodeTradeRequest asks the player objectID to trade with the bot.
func EncodeTradeRequest(objectID int32) []byte {
	return clientFrame(gameclient.EncodeTradeRequest, gameclient.TradeRequest{ObjectID: objectID})
}

// EncodeAnswerTradeRequest answers the pending trade request: 1 accepts, 0
// declines.
func EncodeAnswerTradeRequest(accept bool) []byte {
	return clientFrame(gameclient.EncodeAnswerTradeRequest, gameclient.AnswerTradeRequest{Response: wire.BoolInt32(accept)})
}

// EncodeAddTradeItem adds count of the item objectID to the bot's offer.
// The leading trade id is read and ignored by the server
// (handleAddTradeItem); the bot sends 0.
func EncodeAddTradeItem(objectID, count int32) []byte {
	return clientFrame(gameclient.EncodeAddTradeItem, gameclient.AddTradeItem{ObjectID: objectID, Count: count})
}

// EncodeTradeDone confirms the trade (1) or cancels it (0).
func EncodeTradeDone(confirm bool) []byte {
	return clientFrame(gameclient.EncodeTradeDone, gameclient.TradeDone{Response: wire.BoolInt32(confirm)})
}
