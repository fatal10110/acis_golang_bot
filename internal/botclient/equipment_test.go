package botclient

import (
	"os"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestIndexEquipment checks the index of the weapons and armor the last places
// of the bag admit (#1562): every template of the type that sells for a price,
// the kinds a class does not wield included, and nothing else.
func TestIndexEquipment(t *testing.T) {
	items := map[int32]datapack.Item{
		1: {Type: "Weapon", Kind: "SWORD", BodyPart: "rhand", Price: 100},
		2: {Type: "Weapon", Kind: "ETC", BodyPart: "rhand", Magical: true, Price: 967000},
		3: {Type: "Weapon", Kind: "FISHINGROD", BodyPart: "lrhand", Price: 10000000},
		4: {Type: "Weapon", Kind: "", BodyPart: "rhand", Price: 5},
		5: {Type: "Weapon", Kind: "PET", Price: 5},
		6: {Type: "Armor", Kind: "NONE", BodyPart: "neck", Price: 100},
		7: {Type: "Armor", Kind: "HEAVY", BodyPart: "chest", Price: 100, Conditional: true},
		8: {Type: "Weapon", Kind: "ETC", Magical: true},
		9: {Type: "EtcItem", Kind: "ARROW", Price: 100},
	}
	got := indexEquipment(items)
	for id, want := range map[int32]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true, 8: false, 9: false, 10: false} {
		if got[id] != want {
			t.Errorf("equipment[%d] = %v, want %v", id, got[id], want)
		}
	}
	gear, _ := indexGear(items, nil)
	if _, ok := gear[2]; ok {
		t.Error("the gear index holds a magic book: it must stay what a class wields")
	}
	for id := range gear {
		if !got[id] {
			t.Errorf("gear %d is not in the equipment", id)
		}
	}
}

// TestShippedTravelEquipment checks the equipment on the shipped datapack
// (#1562): the magic books and the fishing rod the drop lists carry are in,
// the gear a class wields stays a subset, and a spellbook is out.
func TestShippedTravelEquipment(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	m := NewTravelMap(dp, DefaultSupplyConfig())
	for _, id := range []int32{316, 315, 101, 309, 6534} {
		if !m.equipment[id] {
			t.Errorf("equipment lacks %d", id)
		}
		if _, ok := m.gear[id]; ok {
			t.Errorf("gear holds %d: it must stay what a class wields", id)
		}
	}
	for id := range m.gear {
		if !m.equipment[id] {
			t.Errorf("gear %d is not in the equipment", id)
		}
	}
	if m.equipment[8877] {
		t.Error("equipment holds the spellbook 8877")
	}
}
