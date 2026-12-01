package botclient

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestNewTravelMapShopGearSpawned checks that the gear plan's pool, shopGear,
// holds only what a spawned merchant sells (#880): a buylist whose NPC has
// no spawn sells nothing.
func TestNewTravelMapShopGearSpawned(t *testing.T) {
	const spawnedNPC, unspawnedNPC, spawnedPiece, unspawnedPiece = 30001, 30002, 906, 907
	neck := datapack.Item{Type: "Armor", BodyPart: "neck", Price: 100}
	dp := &datapack.Datapack{
		Items: map[int32]datapack.Item{spawnedPiece: neck, unspawnedPiece: neck},
		BuyLists: []datapack.BuyList{
			{ID: 1, NPCID: spawnedNPC, Products: []datapack.Product{{ItemID: spawnedPiece, Price: 100, Count: -1}}},
			{ID: 2, NPCID: unspawnedNPC, Products: []datapack.Product{{ItemID: unspawnedPiece, Price: 100, Count: -1}}},
		},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{
			{Name: "town", Spawns: []datapack.Spawn{{NPCID: spawnedNPC, Positions: []datapack.Position{{X: 10, Y: 1, Z: 2}}}}},
		}},
	}
	m := NewTravelMap(dp, DefaultSupplyConfig())
	if _, ok := m.gear[unspawnedPiece]; !ok {
		t.Fatalf("gear lacks %d: the fixture does not index it as gear", unspawnedPiece)
	}
	if want := []int32{spawnedPiece}; !slices.Equal(m.shopGear, want) {
		t.Errorf("shopGear = %v, want %v (only the spawned merchant's piece)", m.shopGear, want)
	}
}
