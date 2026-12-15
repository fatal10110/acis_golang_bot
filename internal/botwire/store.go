package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// storeRowSize and storeListedRowSize are the wire sizes of a candidate row
// and of a listed row (with its reference price).
const (
	storeRowSize       = 4 + 4 + 4 + 4 + 2 + 2 + 2 + 4 + 4
	storeListedRowSize = storeRowSize + 4
)

// StoreItem is one row of a private sell store window.
type StoreItem struct {
	// Type2 is the item's client class (item.Template.Category's second
	// value).
	Type2                       int32
	ObjectID, TemplateID, Count int32
	Enchant                     uint16
	BodySlot                    int32
	// Price is the unit price of a listed row. ReferencePrice is the
	// template's reference price: a candidate row carries it in its price
	// field, so both hold it there.
	Price, ReferencePrice int32
}

// PrivateStoreManageListSell is the bot's sell store manage window: what
// it may list (Candidates) and what it listed.
type PrivateStoreManageListSell struct {
	OwnerID    int32
	Packaged   bool
	Adena      int32
	Candidates []StoreItem
	Listed     []StoreItem
}

// PrivateStoreListSell is a sell store's window as its buyer sees it.
type PrivateStoreListSell struct {
	OwnerID    int32
	Packaged   bool
	BuyerAdena int32
	Items      []StoreItem
}

// PrivateStoreMsgSell is a sell store's title.
type PrivateStoreMsgSell struct {
	OwnerID int32
	Title   string
}

func (PrivateStoreManageListSell) IsEvent() {}

func (PrivateStoreListSell) IsEvent() {}

func (PrivateStoreMsgSell) IsEvent() {}

func privateStoreManageListSellEvent(p gameserver.PrivateStoreManageListSell) Event {
	return PrivateStoreManageListSell{
		OwnerID: p.OwnerID, Packaged: p.Packaged, Adena: p.Adena,
		Candidates: rowsOf(p.Candidates, storeCandidateOf), Listed: rowsOf(p.Listed, storeListingOf),
	}
}

func privateStoreListSellEvent(p gameserver.PrivateStoreListSell) Event {
	return PrivateStoreListSell{OwnerID: p.OwnerID, Packaged: p.Packaged, BuyerAdena: p.BuyerAdena, Items: rowsOf(p.Items, storeListingOf)}
}

func privateStoreMsgSellEvent(p gameserver.PrivateStoreMsgSell) Event {
	return PrivateStoreMsgSell{OwnerID: p.OwnerID, Title: p.Title}
}

// storeCandidateOf: a candidate row's one price is the template's reference
// price.
func storeCandidateOf(it gameserver.StoreSellItem) StoreItem {
	return StoreItem{
		Type2: it.SubCategory, ObjectID: it.ObjectID, TemplateID: it.ItemID, Count: it.Count,
		Enchant: it.Enchant, BodySlot: it.BodyPart, Price: it.Price, ReferencePrice: it.Price,
	}
}

func storeListingOf(l gameserver.StoreSellListing) StoreItem {
	it := storeCandidateOf(l.StoreSellItem)
	it.ReferencePrice = l.ReferencePrice
	return it
}

// readStoreItem reads a sell store row: type2, object id, item id, count,
// a zero, enchant, a zero, body slot and price, then for a listed row the
// reference price (serverpackets/privatestore.go writeStoreSellRow,
// writeListedSellRows).
func readStoreItem(r *wire.Reader, listed bool) StoreItem {
	it := StoreItem{Type2: r.ReadInt32(), ObjectID: r.ReadInt32(), TemplateID: r.ReadInt32(), Count: r.ReadInt32()}
	r.Skip(2)
	it.Enchant = r.ReadUint16()
	r.Skip(2)
	it.BodySlot, it.Price = r.ReadInt32(), r.ReadInt32()
	it.ReferencePrice = it.Price
	if listed {
		it.ReferencePrice = r.ReadInt32()
	}
	return it
}

// readStoreItems reads an int32 row count and the rows. The loop ends at
// the first short read.
func readStoreItems(r *wire.Reader, listed bool) []StoreItem {
	size := storeRowSize
	if listed {
		size = storeListedRowSize
	}
	n := int(r.ReadInt32())
	items := make([]StoreItem, 0, capFor(r, n, size))
	for ; n > 0 && r.Err() == nil; n-- {
		items = append(items, readStoreItem(r, listed))
	}
	return items
}

// decodePrivateStoreManageListSell: owner id, packaged, adena, the
// candidates, then the listed rows (serverpackets/privatestore.go
// FramePrivateStoreManageListSell).
func decodePrivateStoreManageListSell(r *wire.Reader) Event {
	l := PrivateStoreManageListSell{OwnerID: r.ReadInt32(), Packaged: r.ReadInt32() == 1, Adena: r.ReadInt32()}
	l.Candidates = readStoreItems(r, false)
	l.Listed = readStoreItems(r, true)
	return l
}

// decodePrivateStoreListSell: owner id, packaged, the buyer's adena, then
// the listed rows (FramePrivateStoreListSell).
func decodePrivateStoreListSell(r *wire.Reader) Event {
	l := PrivateStoreListSell{OwnerID: r.ReadInt32(), Packaged: r.ReadInt32() == 1, BuyerAdena: r.ReadInt32()}
	l.Items = readStoreItems(r, true)
	return l
}

// decodePrivateStoreMsgSell: owner id, title (frameStoreMessage).
func decodePrivateStoreMsgSell(r *wire.Reader) Event {
	return PrivateStoreMsgSell{OwnerID: r.ReadInt32(), Title: r.ReadString()}
}

// StoreRow is one row of a sell list or a purchase from a store: an item
// object, how many and the unit price.
type StoreRow struct{ Object, Count, Price int32 }

// EncodeRequestPrivateStoreManageSell opens the sell store manage window;
// no body (clientpackets/privatestore.go).
func EncodeRequestPrivateStoreManageSell() []byte {
	return wire.NewPacketWriter(opcode.GameClientRequestPrivateStoreManageSell).Bytes()
}

// EncodeSetPrivateStoreMsgSell sets the store title (clientpackets
// DecodeStoreMessage).
func EncodeSetPrivateStoreMsgSell(title string) []byte {
	return storeMessageFrame(gameclient.OpcodeSetPrivateStoreMsgSell, title)
}

// EncodeSetPrivateStoreListSell lists rows for sale: packaged (1 sells the
// whole list as one), row count, then per row object id, count and unit
// price (DecodeSetPrivateStoreListSell).
func EncodeSetPrivateStoreListSell(packaged bool, rows []StoreRow) []byte {
	items := make([]gameclient.StoreSellRow, len(rows))
	for i, r := range rows {
		items[i] = gameclient.StoreSellRow{ObjectID: r.Object, Count: r.Count, Price: r.Price}
	}
	return clientFrame(gameclient.EncodeSetPrivateStoreListSell, gameclient.SetPrivateStoreListSell{Packaged: packaged, Items: items})
}

// EncodeRequestPrivateStoreQuitSell closes the sell store, or leaves its
// manage window; no body.
func EncodeRequestPrivateStoreQuitSell() []byte {
	return wire.NewPacketWriter(opcode.GameClientRequestPrivateStoreQuitSell).Bytes()
}

// EncodeRequestPrivateStoreBuy buys rows from the sell store of player
// owner: owner id, row count, then per row object id, count and the
// store's unit price (DecodeRequestPrivateStoreBuy).
func EncodeRequestPrivateStoreBuy(owner int32, rows []StoreRow) []byte {
	items := make([]gameclient.StorePurchaseRow, len(rows))
	for i, r := range rows {
		items[i] = gameclient.StorePurchaseRow{ObjectID: r.Object, Count: r.Count, Price: r.Price}
	}
	return clientFrame(gameclient.EncodeRequestPrivateStoreBuy, gameclient.RequestPrivateStoreBuy{StoreID: owner, Items: items})
}
