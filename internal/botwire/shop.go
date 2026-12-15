package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
)

// ShopItem is one row of a merchant's buy or sell window: what the
// merchant sells at Price, or what the bot may sell it at Price each.
type ShopItem struct {
	// ObjectID is the bot's item in a sell window, the template id in a
	// buy window.
	ObjectID, TemplateID int32
	// Count is the bot's count in a sell window; in a buy window the stock
	// left of a limited product, 0 for an unlimited one.
	Count                 int32
	Category, SubCategory uint16
	BodySlot              int32
	Enchant               uint16
	Price                 int32
}

// BuyList opens a merchant's buy window on buylist ListID; Money is the
// bot's adena.
type BuyList struct {
	Money, ListID int32
	Items         []ShopItem
}

// SellList opens a merchant's sell window on what the bot may sell; Money
// is its adena. ListID is the list a RequestSellItem names (always 0).
type SellList struct {
	Money, ListID int32
	Items         []ShopItem
}

func (BuyList) IsEvent() {}

func (SellList) IsEvent() {}

// buyListEvent: a sold-out product of limited stock is counted but not
// written, so a BuyList may hold fewer rows than the server's count.
func buyListEvent(p gameserver.BuyList) Event {
	return BuyList{Money: p.Money, ListID: p.ListID, Items: rowsOf(p.Items, shopItemOf)}
}

// sellListEvent leaves ListID 0: the server writes a zero where the list id
// goes.
func sellListEvent(p gameserver.SellList) Event {
	return SellList{Money: p.Money, Items: rowsOf(p.Items, shopItemOf)}
}

func shopItemOf(it gameserver.ShopItem) ShopItem {
	return ShopItem{
		ObjectID: it.ObjectID, TemplateID: it.ItemID, Count: it.Count,
		Category: it.Category, SubCategory: it.SubCategory,
		BodySlot: it.BodyPart, Enchant: it.Enchant, Price: it.Price,
	}
}

// BuyRow is one row of a purchase: an item template and how many.
type BuyRow struct{ Item, Count int32 }

// SellRow is one row of a sale: a carried item, its template and how many.
type SellRow struct{ Object, Item, Count int32 }

// EncodeRequestBuyItem buys rows from buylist listID: list id, row count,
// then per row item id and count (clientpackets/shop_trade.go).
func EncodeRequestBuyItem(listID int32, rows []BuyRow) []byte {
	items := make([]gameclient.BuyItemRequest, len(rows))
	for i, r := range rows {
		items[i] = gameclient.BuyItemRequest{ItemID: r.Item, Count: r.Count}
	}
	return clientFrame(gameclient.EncodeRequestBuyItem, gameclient.RequestBuyItem{ListID: listID, Items: items})
}

// EncodeRequestSellItem sells rows to the targeted merchant: list id, row
// count, then per row object id, item id and count
// (clientpackets/shop_trade.go).
func EncodeRequestSellItem(listID int32, rows []SellRow) []byte {
	items := make([]gameclient.SellItemRequest, len(rows))
	for i, r := range rows {
		items[i] = gameclient.SellItemRequest{ObjectID: r.Object, ItemID: r.Item, Count: r.Count}
	}
	return clientFrame(gameclient.EncodeRequestSellItem, gameclient.RequestSellItem{ListID: listID, Items: items})
}
