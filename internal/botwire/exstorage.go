package botwire

import "github.com/fatal10110/acis_golang_bot/internal/commons/wire"

// ExStorageMaxCount is the player's storage limits: slots of the
// inventory, the warehouse and the freight, rows of the private sell and
// buy stores, and recipes of the dwarven and common books. The server
// sends it on entering the world and again when a skill or the inventory
// changes one (serverpackets/exstorage_max_count.go).
type ExStorageMaxCount struct {
	Inventory, Warehouse, Freight int32
	SellStore, BuyStore           int32
	DwarfRecipe, CommonRecipe     int32
}

func (ExStorageMaxCount) IsEvent() {}

// decodeExStorageMaxCount: inventory, warehouse, freight, private sell
// store, private buy store, dwarven recipe and common recipe limits
// (FrameExStorageMaxCount).
func decodeExStorageMaxCount(r *wire.Reader) Event {
	return ExStorageMaxCount{
		Inventory: r.ReadInt32(), Warehouse: r.ReadInt32(), Freight: r.ReadInt32(),
		SellStore: r.ReadInt32(), BuyStore: r.ReadInt32(),
		DwarfRecipe: r.ReadInt32(), CommonRecipe: r.ReadInt32(),
	}
}
