package view

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestFinds holds the rule of what only a find brings (#1575, #1640): a crafting material a
// buylist names that no spawned merchant sells and a monster gives is found only; one no list
// names is hunted but not found only; one no monster gives, or one a spawned merchant sells,
// is neither.
func TestFinds(t *testing.T) {
	const (
		cat, grocer, mob                                                                  = int32(31075), int32(30001), int32(20001)
		dropped, spoiled, crafted, sold, scroll, unlisted, unlistedCrafted, noCraft int32 = 1, 2, 3, 4, 5, 6, 7, 8
	)
	list := func(npc int32, items ...int32) datapack.BuyList {
		l := datapack.BuyList{ID: npc, NPCID: npc}
		for _, id := range items {
			l.Products = append(l.Products, datapack.Product{ItemID: id, Price: 10})
		}
		return l
	}
	gives := func(kind datapack.DropKind, item int32) datapack.DropCategory {
		return datapack.DropCategory{Kind: kind, Chance: 100, Drops: []datapack.Drop{{ItemID: item, Min: 1, Max: 1, Chance: 50}}}
	}
	materials := []datapack.Ingredient{}
	for _, id := range []int32{dropped, spoiled, crafted, sold, unlisted, unlistedCrafted} {
		materials = append(materials, datapack.Ingredient{ItemID: id, Count: 1})
	}
	tm := botclient.NewTravelMap(&datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{{NPCID: grocer, Positions: []datapack.Position{{X: 100}}}}}}},
		NPCs: map[int32]datapack.NPC{
			cat: {Type: "Merchant"}, grocer: {Type: "Merchant"},
			mob: {Type: "Monster", Drops: []datapack.DropCategory{
				gives(datapack.DropKindDrop, dropped), gives(datapack.DropKindSpoil, spoiled), gives(datapack.DropKindDrop, sold),
				gives(datapack.DropKindDrop, unlisted), gives(datapack.DropKindDrop, noCraft),
			}},
		},
		BuyLists: []datapack.BuyList{list(cat, dropped, spoiled, crafted, sold, noCraft), list(grocer, sold)},
		Recipes:  map[int32]datapack.Recipe{1: {ID: 1, ScrollID: scroll, Materials: materials, Product: datapack.Ingredient{ItemID: 9, Count: 1}}},
	}, botclient.SupplyConfig{})
	var f Finds
	for _, tt := range []struct {
		name         string
		item         int32
		only, hunted bool
	}{
		{"an unspawned list's, dropped", dropped, true, true},
		{"an unspawned list's, spoiled", spoiled, true, true},
		{"an unspawned list's, no monster gives it", crafted, false, false},
		{"a spawned merchant sells it too", sold, false, false},
		{"no list names it", unlisted, false, true},
		{"no list names it, no monster gives it", unlistedCrafted, false, true},
		{"an unspawned list's, dropped, no recipe takes it", noCraft, false, false},
	} {
		if got := f.Only(tm, tt.item); got != tt.only {
			t.Errorf("%s: found only %v, want %v", tt.name, got, tt.only)
		}
		if got := f.Hunted(tm, tt.item); got != tt.hunted {
			t.Errorf("%s: hunted %v, want %v", tt.name, got, tt.hunted)
		}
	}
	if (&Finds{}).Only(nil, dropped) {
		t.Error("an item is found only with no travel map")
	}
}
