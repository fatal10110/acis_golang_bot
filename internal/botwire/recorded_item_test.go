package botwire

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestRecordedItems: the recorded inventory, warehouse, recipe and storage
// frames decode to the values the server sent in them. The warehouse lists
// are TestLiveClanWarehouse's: the clan deposit list holds the 10 Animal
// Skins the scenario gave the bot, the withdrawal list the clan's warehouse
// holding exactly them.
func TestRecordedItems(t *testing.T) {
	skins := WarehouseItem{ObjectID: 268518065, TemplateID: 1867, Count: 10, Category: 4, SubCategory: 5}
	for file, want := range map[string]Event{
		"1b.bin": ItemList{Items: []Item{
			{ObjectID: 268512477, TemplateID: 5588, Count: 1, Category: 4, SubCategory: 5, ManaLeft: -1},
			{ObjectID: 268512476, TemplateID: 6, Count: 1, Equipped: true, BodySlot: 128, ManaLeft: -1},
			{ObjectID: 268512475, TemplateID: 461, Count: 1, Category: 1, SubCategory: 1, Equipped: true, BodySlot: 2048, ManaLeft: -1},
			{ObjectID: 268512474, TemplateID: 425, Count: 1, Category: 1, SubCategory: 1, Equipped: true, BodySlot: 1024, ManaLeft: -1},
		}},
		"41.bin": WarehouseDepositList{Type: clanWarehouseType, Adena: 1000, Items: []WarehouseItem{
			skins,
			{ObjectID: 268518060, TemplateID: adenaID, Count: 1000, Category: 4, SubCategory: 4},
			{ObjectID: 268474549, TemplateID: 5588, Count: 1, Category: 4, SubCategory: 5},
		}},
		"42.bin": WarehouseWithdrawList{Type: clanWarehouseType, Adena: 970, Items: []WarehouseItem{skins}},
		"d6.bin": RecipeBookItemList{MaxMP: 38, Recipes: []int32{686}},
		"d7.bin": RecipeItemMakeInfo{RecipeID: 30, Dwarven: true, MP: 96, MaxMP: 106, Status: RecipeMadeSuccess},
		"fe.bin": ExStorageMaxCount{Inventory: 80, Warehouse: 100, Freight: 20, SellStore: 4, BuyStore: 4, DwarfRecipe: 50, CommonRecipe: 50},
	} {
		t.Run(file, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", "recorded", file))
			if err != nil {
				t.Fatal(err)
			}
			got, ok, err := DecodeEvent(raw)
			if err != nil || !ok {
				t.Fatalf("DecodeEvent = %v, %v", ok, err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("DecodeEvent = %#v, want %#v", got, want)
			}
		})
	}
}
