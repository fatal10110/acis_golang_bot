package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/network/wireconst"
	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang/shared/wire"
)

// Item is one item the bot carries, as ItemList and InventoryUpdate report
// it.
type Item struct {
	ObjectID, TemplateID int32
	Count                int32
	// Category and SubCategory are the client's item classes
	// (item.Template.Category on the server): weapon or jewelry, armor,
	// money or etc item; and weapon, armor, accessory, quest, money or
	// other.
	Category, SubCategory    uint16
	CustomType1, CustomType2 uint16
	// Equipped is set for an item on the paperdoll, in BodySlot.
	Equipped bool
	BodySlot int32
	Enchant  uint16
	// Augmentation is the augment's attributes, 0 for none.
	Augmentation int32
	// ManaLeft is the shadow item's mana in minutes as the client shows it.
	ManaLeft int32
}

// ItemList is the whole inventory, sent at world entry and whenever the
// server replaces the client's item state wholesale.
type ItemList struct {
	// ShowWindow asks the client to open the inventory window.
	ShowWindow bool
	Items      []Item
}

// ItemState is what an InventoryUpdate entry did to its item
// (itemcontainer.UpdateState on the server).
type ItemState uint16

// InventoryUpdate states; 0 is the client's "unchanged" and is never sent.
const (
	ItemAdded    ItemState = wireconst.InventoryUpdateAdded
	ItemModified ItemState = wireconst.InventoryUpdateModified
	ItemRemoved  ItemState = wireconst.InventoryUpdateRemoved
)

// ItemChange is one entry of an InventoryUpdate: the item as it is after
// the change.
type ItemChange struct {
	State ItemState
	Item  Item
}

// InventoryUpdate reports items added, changed or removed since the last
// report: after a use, a pickup, a purchase, an equip.
type InventoryUpdate struct{ Changes []ItemChange }

// ExAutoSoulShot acknowledges an auto-use toggle of the shot template
// TemplateID, and reports a disable when its stock runs out.
type ExAutoSoulShot struct {
	TemplateID int32
	Enabled    bool
}

func (ItemList) IsEvent() {}

func (InventoryUpdate) IsEvent() {}

func (ExAutoSoulShot) IsEvent() {}

func itemListEvent(p gameserver.ItemList) Event {
	return ItemList{ShowWindow: p.ShowWindow, Items: rowsOrNil(p.Items, itemOf)}
}

func inventoryUpdateEvent(p gameserver.InventoryUpdate) Event {
	return InventoryUpdate{Changes: rowsOrNil(p.Changes, func(c gameserver.ItemChange) ItemChange {
		return ItemChange{State: ItemState(c.State), Item: itemOf(c.ItemRow)}
	})}
}

func exAutoSoulShotEvent(p gameserver.ExAutoSoulShot) Event {
	return ExAutoSoulShot{TemplateID: p.ItemID, Enabled: p.Enabled}
}

func itemOf(row gameserver.ItemRow) Item {
	return Item{
		ObjectID: row.ObjectID, TemplateID: row.ItemID, Count: row.Count,
		Category: row.Category, SubCategory: row.SubCategory,
		CustomType1: row.CustomType1, CustomType2: row.CustomType2,
		Equipped: row.Equipped, BodySlot: row.BodyPart, Enchant: row.Enchant,
		Augmentation: row.Augmentation, ManaLeft: row.ManaLeft,
	}
}

// EncodeUseItem uses the carried item objectID with ctrl released.
func EncodeUseItem(objectID int32) []byte {
	return clientFrame(gameclient.EncodeUseItem, gameclient.UseItem{ObjectID: objectID})
}

// EncodeRequestAutoSoulShot turns auto use of the shot template
// templateID on or off. The server needs the template in the inventory.
func EncodeRequestAutoSoulShot(templateID int32, enable bool) []byte {
	return clientFrame(gameclient.EncodeRequestAutoSoulShot, gameclient.RequestAutoSoulShot{ItemID: templateID, Type: wire.BoolInt32(enable)})
}

// EncodeRequestItemList asks the server for the whole inventory: it
// answers with an ItemList (network/client_ingame.go handleRequestItemList,
// no payload).
func EncodeRequestItemList() []byte {
	return wire.NewPacketWriter(opcode.GameClientRequestItemList).Bytes()
}

// EncodeRequestCrystallizeItem crystallizes count of item object
// (clientpackets/item_ops.go: two int32, object id then count).
func EncodeRequestCrystallizeItem(object, count int32) []byte {
	return clientFrame(gameclient.EncodeRequestCrystallizeItem, gameclient.RequestCrystallizeItem{ObjectID: object, Count: count})
}

// EncodeRequestDestroyItem destroys count of the carried item objectID:
// object id, count (clientpackets/item_ops.go RequestDestroyItem).
func EncodeRequestDestroyItem(objectID, count int32) []byte {
	return clientFrame(gameclient.EncodeRequestDestroyItem, gameclient.RequestDestroyItem{ObjectID: objectID, Count: count})
}
