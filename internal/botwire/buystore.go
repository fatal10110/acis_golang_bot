package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// buyRowSize is the wire size of a buy store row (writeStoreBuyRow); a
// listed row adds the price and the reference price, an offered row the
// seller's object id before it and the price and the wanted count after.
const (
	buyRowSize        = 4 + 2 + 4 + 4 + 2 + 4 + 2
	buyListedRowSize  = buyRowSize + 4 + 4
	buyOfferedRowSize = 4 + buyRowSize + 4 + 4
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

// readBuyRow reads a buy store row: item id, enchant, count, reference
// price, a zero, body slot and type2 (serverpackets/privatestore.go
// writeStoreBuyRow).
func readBuyRow(r *wire.Reader, it *BuyStoreItem) {
	it.TemplateID, it.Enchant = r.ReadInt32(), r.ReadUint16()
	it.Count, it.ReferencePrice = r.ReadInt32(), r.ReadInt32()
	r.Skip(2)
	it.BodySlot, it.Type2 = r.ReadInt32(), r.ReadUint16()
}

// readBuyRows reads an int32 row count and the rows, each read by row
// with size bytes on the wire. The loop ends at the first short read.
func readBuyRows(r *wire.Reader, size int, row func(*wire.Reader) BuyStoreItem) []BuyStoreItem {
	n := int(r.ReadInt32())
	items := make([]BuyStoreItem, 0, capFor(r, n, size))
	for ; n > 0 && r.Err() == nil; n-- {
		items = append(items, row(r))
	}
	return items
}

func readBuyCandidate(r *wire.Reader) BuyStoreItem {
	var it BuyStoreItem
	readBuyRow(r, &it)
	return it
}

// readBuyListed reads a listed row: the row, its price and the template's
// reference price again.
func readBuyListed(r *wire.Reader) BuyStoreItem {
	var it BuyStoreItem
	readBuyRow(r, &it)
	it.Price, it.ReferencePrice = r.ReadInt32(), r.ReadInt32()
	return it
}

// readBuyOffered reads an offered row: the seller's object id, the row,
// its price and the units still wanted.
func readBuyOffered(r *wire.Reader) BuyStoreItem {
	it := BuyStoreItem{ObjectID: r.ReadInt32()}
	readBuyRow(r, &it)
	it.Price, it.Wanted = r.ReadInt32(), r.ReadInt32()
	return it
}

// decodePrivateStoreManageListBuy: owner id, adena, the candidates, then
// the listed rows (FramePrivateStoreManageListBuy).
func decodePrivateStoreManageListBuy(r *wire.Reader) Event {
	l := PrivateStoreManageListBuy{OwnerID: r.ReadInt32(), Adena: r.ReadInt32()}
	l.Candidates = readBuyRows(r, buyRowSize, readBuyCandidate)
	l.Listed = readBuyRows(r, buyListedRowSize, readBuyListed)
	return l
}

// decodePrivateStoreListBuy: owner id, the seller's adena, then the
// offered rows (FramePrivateStoreListBuy).
func decodePrivateStoreListBuy(r *wire.Reader) Event {
	l := PrivateStoreListBuy{OwnerID: r.ReadInt32(), SellerAdena: r.ReadInt32()}
	l.Items = readBuyRows(r, buyOfferedRowSize, readBuyOffered)
	return l
}

// decodePrivateStoreMsgBuy: owner id, title (frameStoreMessage).
func decodePrivateStoreMsgBuy(r *wire.Reader) Event {
	return PrivateStoreMsgBuy{OwnerID: r.ReadInt32(), Title: r.ReadString()}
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
// frame pacer (botclient.Pacer), one frame per decision, like the sell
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
