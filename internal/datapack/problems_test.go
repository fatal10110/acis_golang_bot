package datapack

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
)

// loadCleanItems is LoadItems of dir, failing the test on a row the loader
// rejects or a name it does not read: a fixture row left out in silence
// would pass any check that wants it absent.
func loadCleanItems(t *testing.T, dir string) ItemTables {
	t.Helper()
	got, err := LoadItems(dir, sharedxml.OnProblem(func(p sharedxml.Problem) { t.Errorf("problem: %s", p) }))
	if err != nil {
		t.Fatalf("LoadItems: %v", err)
	}
	return got
}

// loadCleanSkills is loadCleanItems of LoadSkills.
func loadCleanSkills(t *testing.T, dir string) map[SkillRef]Skill {
	t.Helper()
	got, err := LoadSkills(dir, sharedxml.OnProblem(func(p sharedxml.Problem) { t.Errorf("problem: %s", p) }))
	if err != nil {
		t.Fatalf("LoadSkills: %v", err)
	}
	return got
}

func TestLoadNoProblems(t *testing.T) {
	dp, err := Load(filepath.Join("testdata", "xml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(dp.Problems) != 0 {
		t.Errorf("Problems = %v, want none", dp.Problems)
	}
}

// TestLoadProblems checks the channel the server's loaders report through,
// which Load fills Datapack.Problems with: a row the server rejects is left
// out and named, and so is an attribute a loader does not read.
func TestLoadProblems(t *testing.T) {
	problem := func(kind sharedxml.ProblemKind, file, attr string) sharedxml.Problem {
		return sharedxml.Problem{Kind: kind, File: file, Attr: attr}
	}
	items := writeXMLFile(t, "a.xml", `<list>
	<item id="1" type="Weapon" name="Short Sword"><set name="price" val="768"/></item>
	<item id="2" type="Weapon" name="Broken"><set name="crystal_type" val="Z"/></item>
	<item id="3" type="Weapon" name="Dagger" shiny="true"><set name="price" val="138"/></item>
</list>`)
	sets := filepath.Join(writeXMLFile(t, "armorSets.xml", `<list>
	<armorset name="S" chest="1" legs="0" head="0" gloves="0" feet="0" skillId="4" shield="0" shieldSkillId="0" enchant6Skill="0" enchant7Skill="0"/>
</list>`), "armorSets.xml")
	hennas := filepath.Join(writeXMLFile(t, "hennas.xml", `<list><henna symbolId="1" dyeId="2" classes="3" luc="1"/></list>`), "hennas.xml")
	classes := writeXMLFile(t, "broken.xml", `<list><class>`)

	var got []sharedxml.Problem
	report := sharedxml.OnProblem(func(p sharedxml.Problem) {
		p.Line, p.Element, p.Err = 0, "", nil
		got = append(got, p)
	})
	tables, err := LoadItems(items, report)
	if err != nil {
		t.Fatalf("LoadItems: %v", err)
	}
	if _, err := LoadArmorSets(sets, report); err != nil {
		t.Fatalf("LoadArmorSets: %v", err)
	}
	if _, err := LoadHennas(hennas, report); err != nil {
		t.Fatalf("LoadHennas: %v", err)
	}
	if _, err := LoadClasses(classes, report); err != nil {
		t.Fatalf("LoadClasses: %v", err)
	}
	file := filepath.Join(items, "a.xml")
	want := []sharedxml.Problem{
		problem(sharedxml.UnknownAttribute, file, "shiny"),
		problem(sharedxml.RejectedRow, file, ""),
		problem(sharedxml.UnknownAttribute, sets, "enchant7Skill"),
		problem(sharedxml.UnknownAttribute, hennas, "luc"),
		problem(sharedxml.RejectedRow, filepath.Join(classes, "broken.xml"), ""),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("problems = %+v, want %+v", got, want)
	}
	if want := map[int32]int32{1: 768, 3: 138}; !reflect.DeepEqual(tables.Prices, want) {
		t.Errorf("Prices = %v, want %v", tables.Prices, want)
	}
}

// TestLoadItemViews checks what the views take from the server's template
// where it reads a file its own way.
func TestLoadItemViews(t *testing.T) {
	dir := writeXMLFile(t, "a.xml", `<list>
	<item id="1" type="Weapon" name="Ordinary"><set name="bodypart" val="rhand"/></item>
	<item id="2" type="Weapon" name="Shadow"><set name="bodypart" val="rhand"/><set name="duration" val="120"/></item>
	<item id="3" type="Armor" name="Tiara"><set name="bodypart" val="none"/><set name="equip_condition" val="{{ec_nobless;1}}"/></item>
	<item id="4" type="Armor" name="Gated"><set name="bodypart" val="chest,legs"/><cond><player level="20"/></cond></item>
	<item id="5" type="EtcItem" name="Fishing Shot"><set name="default_action" val="soulshot"/><set name="handler" val="FishShots"/></item>
	<item id="6" type="Weapon" name="Bow"><set name="weapon_type" val="BOW"/><set name="reuse_delay" val="1500"/><set name="material" val="WOOD"/></item>
</list>`)
	got := loadCleanItems(t, dir)
	want := map[int32]Item{
		1: {ID: 1, Name: "Ordinary", Type: "Weapon", BodyPart: "rhand"},
		2: {ID: 2, Name: "Shadow", Type: "Weapon", BodyPart: "rhand", Duration: 120},
		// The server reads no equip_condition: nothing gates the item.
		3: {ID: 3, Name: "Tiara", Type: "Armor"},
		4: {ID: 4, Name: "Gated", Type: "Armor", BodyPart: "chest,legs", Conditional: true},
		6: {ID: 6, Name: "Bow", Type: "Weapon", Kind: "BOW", Reuse: 1500 * time.Millisecond},
	}
	if !reflect.DeepEqual(got.Items, want) {
		t.Errorf("Items = %+v, want %+v", got.Items, want)
	}
	if len(got.Etc) != 0 {
		t.Errorf("Etc = %+v, want none", got.Etc)
	}
}
