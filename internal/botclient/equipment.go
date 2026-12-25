package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// indexEquipment indexes every weapon and armor template that sells for a price,
// whatever its kind: the gear a class wields (indexGear) and the rest, a magic
// book, a fishing rod, a pet's weapon, a piece nobody wears. A bag within its
// last places takes any of them (Brain.wantsSlot, #1562): they are worth a
// place for the town visit's sale, where a spellbook or a key is not.
func indexEquipment(items map[int32]datapack.Item) map[int32]bool {
	equipment := make(map[int32]bool)
	for id, it := range items {
		if (it.Type == "Weapon" || it.Type == "Armor") && it.Price > 0 {
			equipment[id] = true
		}
	}
	return equipment
}
