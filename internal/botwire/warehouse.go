package botwire

import (
	"fmt"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"

	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// WarehouseItem is one row of a warehouse list: a carried item a deposit
// may move, or an item the warehouse holds.
type WarehouseItem struct {
	ObjectID, TemplateID, Count int32
	// Category and SubCategory are the client's item classes, as an Item's.
	Category, SubCategory    uint16
	CustomType1, CustomType2 uint16
	BodySlot                 int32
	Enchant                  uint16
	// Augmentation is the augment's two attribute words, 0 for none.
	Augmentation int64
}

// WarehouseDepositList opens a deposit window: the warehouse type (2 for a
// clan's), the bot's adena and the items it may deposit.
type WarehouseDepositList struct {
	Type  uint16
	Adena int32
	Items []WarehouseItem
}

// WarehouseWithdrawList opens a withdrawal window: the warehouse type (2
// for a clan's), the bot's adena and the items the warehouse holds.
type WarehouseWithdrawList struct {
	Type  uint16
	Adena int32
	Items []WarehouseItem
}

func (WarehouseDepositList) IsEvent() {}

func (WarehouseWithdrawList) IsEvent() {}

// warehouseItemSize is the wire size of a warehouse list row.
const warehouseItemSize = 40

func warehouseDepositListEvent(p gameserver.WarehouseDepositList) Event {
	return WarehouseDepositList{Type: uint16(p.Type), Adena: p.Adena, Items: rowsOf(p.Items, warehouseItemOf)}
}

func warehouseWithdrawListEvent(p gameserver.WarehouseWithdrawList) Event {
	return WarehouseWithdrawList{Type: uint16(p.Type), Adena: p.Adena, Items: rowsOf(p.Items, warehouseItemOf)}
}

// warehouseItemOf: the row carries the augmentation as two int32 words, low
// then high (serverpackets.EncodeWarehouseItem); the shared decoder joins
// them into one int32, and the event keeps the two words.
func warehouseItemOf(it gameserver.WarehouseItem) WarehouseItem {
	return WarehouseItem{
		ObjectID: it.ObjectID, TemplateID: it.ItemID, Count: it.Count,
		Category: it.Category, SubCategory: it.SubCategory,
		CustomType1: it.CustomType1, CustomType2: it.CustomType2,
		BodySlot: it.BodyPart, Enchant: it.Enchant,
		Augmentation: int64(uint16(it.Augmentation)) | int64(it.Augmentation>>16)<<32,
	}
}

// readWarehouseItem reads a list row: category, object id, template id,
// count, subcategory, custom type 1, body slot, enchant, custom type 2, a
// zero, the object id again, augmentation (serverpackets/warehouse.go
// writeWarehouseItem).
func readWarehouseItem(r *wire.Reader) WarehouseItem {
	it := WarehouseItem{
		Category: r.ReadUint16(), ObjectID: r.ReadInt32(), TemplateID: r.ReadInt32(),
		Count: r.ReadInt32(), SubCategory: r.ReadUint16(), CustomType1: r.ReadUint16(),
		BodySlot: r.ReadInt32(), Enchant: r.ReadUint16(), CustomType2: r.ReadUint16(),
	}
	r.ReadUint16()
	r.ReadInt32()
	it.Augmentation = r.ReadInt64()
	return it
}

// readWarehouseList reads a list: warehouse type, adena, row count as
// uint16, then the rows (serverpackets/warehouse.go frameWarehouseList).
// The loop ends at the first short read.
func readWarehouseList(r *wire.Reader) (uint16, int32, []WarehouseItem) {
	typ, adena := r.ReadUint16(), r.ReadInt32()
	n := int(r.ReadUint16())
	items := make([]WarehouseItem, 0, capFor(r, n, warehouseItemSize))
	for ; n > 0 && r.Err() == nil; n-- {
		items = append(items, readWarehouseItem(r))
	}
	return typ, adena, items
}

func decodeWarehouseDepositList(r *wire.Reader) Event {
	typ, adena, items := readWarehouseList(r)
	return WarehouseDepositList{Type: typ, Adena: adena, Items: items}
}

func decodeWarehouseWithdrawList(r *wire.Reader) Event {
	typ, adena, items := readWarehouseList(r)
	return WarehouseWithdrawList{Type: typ, Adena: adena, Items: items}
}

// WarehouseRow is one row of a deposit or withdrawal request: an item
// object, its template and how many.
type WarehouseRow struct{ Object, Item, Count int32 }

// EncodeWarehouseRequest is SendWareHouseDepositList
// (opcode.GameClientSendWarehouseDeposit) or SendWareHouseWithDrawList
// (opcode.GameClientSendWarehouseWithdraw): row count, then per row object id
// and count, exactly 4+8*rows bytes after the opcode
// (clientpackets/warehouse.go decodeExactItemRequestBatch).
func EncodeWarehouseRequest(op byte, rows []WarehouseRow) []byte {
	items := make([]gameclient.ItemRequest, len(rows))
	for i, r := range rows {
		items[i] = gameclient.ItemRequest{ObjectID: r.Object, Count: r.Count}
	}
	switch op {
	case gameclient.OpcodeSendWarehouseDeposit:
		return clientFrame(gameclient.EncodeSendWarehouseDepositList, gameclient.SendWarehouseDepositList{Items: items})
	case gameclient.OpcodeSendWarehouseWithdraw:
		return clientFrame(gameclient.EncodeSendWarehouseWithdrawList, gameclient.SendWarehouseWithdrawList{Items: items})
	}
	panic(fmt.Sprintf("botwire: %#02x is not a warehouse request", op))
}
