package datapack

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadArmorSetsSample(t *testing.T) {
	want := map[int32]ArmorSet{
		23: {Name: "Wooden Set", Chest: 23, Legs: 2386, Head: 43, SkillID: 3500},
		58: {Name: "Mithril Heavy Set", Chest: 58, Legs: 59, Head: 47, SkillID: 3502, Shield: 628, ShieldSkillID: 3543, Enchant6Skill: 3611},
		// No legs: a full armor chest.
		60: {Name: "Composite Set", Chest: 60, Head: 517, SkillID: 3512, Shield: 107, ShieldSkillID: 3546, Enchant6Skill: 3614},
	}
	got, err := LoadArmorSets(filepath.Join("testdata", "xml", "armorSets.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadArmorSets = %+v, want %+v", got, want)
	}
	dp, err := Load(filepath.Join("testdata", "xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dp.ArmorSets, want) {
		t.Fatalf("Load ArmorSets = %+v, want %+v", dp.ArmorSets, want)
	}
}

// TestLoadShippedArmorSets checks the reader on the shipped armorSets.xml
// when BOT_DATAPACK_XML names a real data/xml directory, and skips
// otherwise: the 51 sets, 25 of them full armor (no legs), every one
// complete with a chest.
func TestLoadShippedArmorSets(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	sets, err := LoadArmorSets(filepath.Join(dir, "armorSets.xml"))
	if err != nil {
		t.Fatal(err)
	}
	full := 0
	for chest, s := range sets {
		if chest == 0 || s.SkillID == 0 {
			t.Errorf("set %q: chest %d skill %d", s.Name, chest, s.SkillID)
		}
		if s.Legs == 0 {
			full++
		}
	}
	if len(sets) != 51 || full != 25 {
		t.Fatalf("shipped sets = %d, %d of them full armor; want 51, 25", len(sets), full)
	}
}
