package botwire

import (
	gameclient "github.com/fatal10110/acis_golang/shared/network/clientpackets"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
)

// GroundItem is an item lying on the ground.
type GroundItem struct {
	ObjectID, TemplateID int32
	Pos                  Point
	Stackable            bool
	Count                int32
}

// SpawnItem reports a ground item coming into sight.
type SpawnItem struct{ Item GroundItem }

// DropItem reports an item dropped to the ground in sight: by DropperID, a
// killed creature or a player.
type DropItem struct {
	DropperID int32
	Item      GroundItem
}

// GetItem reports PickerID picking up ground item ObjectID at Pos.
type GetItem struct {
	PickerID, ObjectID int32
	Pos                Point
}

func (SpawnItem) IsEvent() {}

func (DropItem) IsEvent() {}

func (GetItem) IsEvent() {}

func spawnItemEvent(p gameserver.SpawnItem) Event {
	return SpawnItem{Item: GroundItem{ObjectID: p.ObjectID, TemplateID: p.ItemID, Pos: point(p.At), Stackable: p.Stackable, Count: p.Count}}
}

func dropItemEvent(p gameserver.DropItem) Event {
	return DropItem{DropperID: p.DropperID, Item: GroundItem{ObjectID: p.ObjectID, TemplateID: p.ItemID, Pos: point(p.At), Stackable: p.Stackable, Count: p.Count}}
}

func getItemEvent(p gameserver.GetItem) Event {
	return GetItem{PickerID: p.PickerID, ObjectID: p.ObjectID, Pos: point(p.At)}
}

// EncodeRequestDropItem drops count of carried item objectID at p, which
// the server accepts within 150 of the character (the server's
// clientpackets/item_ops.go, inventory.go dropInRange).
func EncodeRequestDropItem(objectID, count int32, p Point) []byte {
	return clientFrame(gameclient.EncodeRequestDropItem, gameclient.RequestDropItem{ObjectID: objectID, Count: count, X: p.X, Y: p.Y, Z: p.Z})
}
