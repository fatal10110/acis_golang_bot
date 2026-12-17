package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// BuyStoreItem is one row of a private buy store window.
type BuyStoreItem struct {
	// ObjectID is the seller's item object that fills an offered row
	// (PrivateStoreListBuy), 0 when the seller holds none; 0 in a manage
	// window.
	ObjectID   int32
	TemplateID int32
	Enchant    uint16
	// Count is what the owner holds of a candidate, the units a listed
	// row wants, or the units of ObjectID an offered row takes.
	Count int32
	// ReferencePrice is the template's reference price.
	ReferencePrice int32
	BodySlot       int32
	// Type2 is the item's client class (item.Template.Category's second
	// value).
	Type2 uint16
	// Price is the unit price of a listed or offered row, 0 for a
	// candidate.
	Price int32
	// Wanted is how many units an offered row still buys
	// (PrivateStoreListBuy only).
	Wanted int32
}

// PrivateStoreManageListBuy is the bot's buy store manage window: what it
// may list (Candidates, the items it holds) and what it listed.
type PrivateStoreManageListBuy struct {
	OwnerID    int32
	Adena      int32
	Candidates []BuyStoreItem
	Listed     []BuyStoreItem
}

// PrivateStoreListBuy is a buy store's window as its seller sees it: each
// row the store buys, filled by the seller's matching item if any.
type PrivateStoreListBuy struct {
	OwnerID     int32
	SellerAdena int32
	Items       []BuyStoreItem
}

// PrivateStoreMsgBuy is a buy store's title.
type PrivateStoreMsgBuy struct {
	OwnerID int32
	Title   string
}

func (PrivateStoreManageListBuy) IsEvent() {}

func (PrivateStoreListBuy) IsEvent() {}

func (PrivateStoreMsgBuy) IsEvent() {}

func privateStoreManageListBuyEvent(p gameserver.PrivateStoreManageListBuy) Event {
	return PrivateStoreManageListBuy{
		OwnerID: p.OwnerID, Adena: p.Adena,
		Candidates: rowsOf(p.Candidates, buyCandidateOf), Listed: rowsOf(p.Listed, buyListingOf),
	}
}

func privateStoreListBuyEvent(p gameserver.PrivateStoreListBuy) Event {
	return PrivateStoreListBuy{OwnerID: p.OwnerID, SellerAdena: p.SellerAdena, Items: rowsOf(p.Offers, buyOfferOf)}
}

func privateStoreMsgBuyEvent(p gameserver.PrivateStoreMsgBuy) Event {
	return PrivateStoreMsgBuy{OwnerID: p.OwnerID, Title: p.Title}
}

func buyCandidateOf(it gameserver.StoreBuyItem) BuyStoreItem {
	return BuyStoreItem{
		TemplateID: it.ItemID, Enchant: it.Enchant, Count: it.Count,
		ReferencePrice: it.ReferencePrice, BodySlot: it.BodyPart, Type2: it.SubCategory,
	}
}

func buyListingOf(l gameserver.StoreBuyListing) BuyStoreItem {
	it := buyCandidateOf(l.StoreBuyItem)
	it.Price = l.Price
	return it
}

func buyOfferOf(o gameserver.StoreBuyOffer) BuyStoreItem {
	it := buyCandidateOf(o.StoreBuyItem)
	it.ObjectID, it.Price, it.Wanted = o.ObjectID, o.Price, o.Wanted
	return it
}

// BuyListRow is one row of a buy list: the item template the store buys,
// at what enchant, how many and the unit price.
type BuyListRow struct {
	TemplateID int32
	Enchant    uint16
	Count      int32
	Price      int32
}

// SaleRow is one row of a sale to a buy store: the seller's item object,
// its template and enchant, how many and the store's unit price.
type SaleRow struct {
	Object, TemplateID int32
	Enchant            uint16
	Count, Price       int32
}

// The buy store senders go out through the connection's writer and its
// frame pacer (botclient.ConnPacer), one frame per decision, like the sell
// store's.

// EncodeRequestPrivateStoreManageBuy opens the buy store manage window; no
// body (clientpackets/privatestore.go).
func EncodeRequestPrivateStoreManageBuy() []byte {
	return wire.NewPacketWriter(opcode.GameClientRequestPrivateStoreManageBuy).Bytes()
}

// EncodeSetPrivateStoreMsgBuy sets the buy store title (DecodeStoreMessage).
// The server drops a title over 29 UTF-16 units silently
// (privatestore.MaxMessageLength).
func EncodeSetPrivateStoreMsgBuy(title string) []byte {
	return storeMessageFrame(gameclient.OpcodeSetPrivateStoreMsgBuy, title)
}

// EncodeSetPrivateStoreListBuy lists the rows the store buys: row count,
// then per row item id, enchant, a zero, count and unit price
// (DecodeSetPrivateStoreListBuy). The server reads no rows unless there
// are 1 to InventorySlots.MaxItemInPacket of them, and refuses more than
// the buy store limit (ExStorageMaxCount.BuyStore); a caller lists only
// templates of the manage window's candidates (epic #778).
func EncodeSetPrivateStoreListBuy(rows []BuyListRow) []byte {
	items := make([]gameclient.StoreBuyRow, len(rows))
	for i, r := range rows {
		items[i] = gameclient.StoreBuyRow{ItemID: r.TemplateID, Enchant: int(r.Enchant), Count: r.Count, Price: r.Price}
	}
	return clientFrame(gameclient.EncodeSetPrivateStoreListBuy, gameclient.SetPrivateStoreListBuy{Items: items})
}

// EncodeRequestPrivateStoreQuitBuy closes the buy store, or leaves its
// manage window; no body.
func EncodeRequestPrivateStoreQuitBuy() []byte {
	return wire.NewPacketWriter(opcode.GameClientRequestPrivateStoreQuitBuy).Bytes()
}

// EncodeRequestPrivateStoreSell sells rows to the buy store of player
// owner: owner id, row count, then per row object id, item id, enchant, a
// zero, count and the store's unit price (DecodeRequestPrivateStoreSell).
// The server reads no rows unless there are 1 to
// InventorySlots.MaxItemInPacket of them, each with an object id, item id
// and count of at least 1 and a price of at least 0; a caller sells only
// the object ids and prices of the store's PrivateStoreListBuy rows (epic
// #778).
func EncodeRequestPrivateStoreSell(owner int32, rows []SaleRow) []byte {
	items := make([]gameclient.StoreSaleRow, len(rows))
	for i, r := range rows {
		items[i] = gameclient.StoreSaleRow{ObjectID: r.Object, ItemID: r.TemplateID, Enchant: int(r.Enchant), Count: r.Count, Price: r.Price}
	}
	return clientFrame(gameclient.EncodeRequestPrivateStoreSell, gameclient.RequestPrivateStoreSell{StoreID: owner, Items: items})
}
