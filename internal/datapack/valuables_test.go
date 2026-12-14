package datapack

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/actor/player"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/spawn"
)

// writeXMLFile writes body to a fresh temp dir as name and returns the dir.
func writeXMLFile(t *testing.T, name, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadMultisells(t *testing.T) {
	dp, err := Load(filepath.Join("testdata", "xml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []Multisell{{
		Name: "002", NPCs: []int32{30001, 30002},
		Rows: []MultisellRow{
			{
				Ingredients: []MultisellItem{{ItemID: 57, Count: 2500}, {ItemID: 1, Count: 1}},
				Products:    []MultisellItem{{ItemID: 10, Count: 1}},
			},
			{
				Ingredients: []MultisellItem{{ItemID: 5575, Count: 588000}},
				Products:    []MultisellItem{{ItemID: 71, Count: 1}, {ItemID: 17, Count: 20}},
			},
		},
	}, {
		// applyTaxes and isTaxIngredient read true only as a
		// case-insensitive "true", as on the server.
		Name: "003", ApplyTaxes: true, NPCs: []int32{30084},
		Rows: []MultisellRow{
			{
				Ingredients: []MultisellItem{{ItemID: 57, Count: 87600}, {ItemID: 57, Count: 87600, TaxIngredient: true}},
				Products:    []MultisellItem{{ItemID: 8837, Count: 1}},
			},
			{
				Ingredients: []MultisellItem{{ItemID: 57, Count: 900}},
				Products:    []MultisellItem{{ItemID: 1539, Count: 1}},
			},
		},
	}}
	if !reflect.DeepEqual(dp.Multisells, want) {
		t.Errorf("Multisells = %+v, want %+v", dp.Multisells, want)
	}
}

func TestLoadMultisellsRejects(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"npc text", `<npcs><npc> 30001</npc></npcs>`, "npc: strconv.ParseInt"},
		{"npc empty", `<npcs><npc></npc></npcs>`, "npc: strconv.ParseInt"},
		{"ingredient id", `<item><ingredient count="1"/><production id="1" count="1"/></item>`, `ingredient: attribute "id"`},
		{"ingredient count", `<item><ingredient id="1" count="x"/><production id="1" count="1"/></item>`, `ingredient: attribute "count"`},
		{"production id", `<item><ingredient id="1" count="1"/><production id="0x1" count="1"/></item>`, `production: attribute "id"`},
		{"production count", `<item><ingredient id="1" count="1"/><production id="1"/></item>`, `production: attribute "count"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeXMLFile(t, "001.xml", `<list>`+tt.body+`</list>`)
			_, err := LoadMultisells(dir)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("LoadMultisells err = %v, want one naming %s", err, tt.want)
			}
		})
	}
}

func TestLoadRestartPoints(t *testing.T) {
	dp, err := Load(filepath.Join("testdata", "xml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []RestartPoint{
		{Name: "talking_island_town", Tiles: []MapTile{{15, 23}, {16, 23}}, Spawns: []location.Location{{X: -83990, Y: 243336, Z: -3700}}},
		{Name: "no_tiles"},
	}
	if !reflect.DeepEqual(dp.RestartPoints, want) {
		t.Errorf("RestartPoints = %+v, want %+v", dp.RestartPoints, want)
	}
	if len(dp.RestartAreas) != 1 {
		t.Fatalf("RestartAreas = %+v, want one", dp.RestartAreas)
	}
	a := dp.RestartAreas[0]
	if name, ok := a.ClassRestriction(player.RaceElf); !ok || name != "talking_island_town" {
		t.Errorf("elf restriction = %q, %v, want talking_island_town", name, ok)
	}
	if !a.Contains(location.Location{X: -83200, Y: 243100, Z: -3500}) || a.Contains(location.Location{X: -83200, Y: 243100}) {
		t.Errorf("area Contains misses its polygon or Z band")
	}
}

func TestLoadRestartPointsRejects(t *testing.T) {
	tests := []struct {
		name, sets, want string
	}{
		{"name", `<set name="map" val="1;2"/>`, `"name"`},
		{"map separator", `<set name="name" val="p"/><set name="map" val="1,2"/>`, "must be formatted x;y"},
		{"map x", `<set name="name" val="p"/><set name="map" val="a;2"/>`, `map "a;2"`},
		{"map y", `<set name="name" val="p"/><set name="map" val="1;"/>`, `map "1;"`},
		{"point", `<set name="name" val="p"/><set name="point" val="1;2"/>`, `point "1;2"`},
		{"banned race", `<set name="name" val="p"/><set name="bannedRace" val="ELF"/>`, `bannedRace "ELF"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeXMLFile(t, "restartPointAreas.xml", `<list><point>`+tt.sets+`</point></list>`)
			_, _, err := LoadRestartPoints(filepath.Join(dir, "restartPointAreas.xml"))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("LoadRestartPoints err = %v, want one naming %s", err, tt.want)
			}
		})
	}
}

func TestLoadItemNames(t *testing.T) {
	dir := writeXMLFile(t, "a.xml", `<list>
	<item id="5458" type="EtcItem" name="Recipe: Halberd(60%)">
		<set name="etcitem_type" val="RECIPE"/>
		<set name="price" val="366000"/>
		<set name="is_stackable" val="true"/>
	</item>
	<item id="1" type="Weapon" name="Short Sword"><set name="price" val="768"/></item>
	<item id="2" type="EtcItem" name="Unpriced"><set name="etcitem_type" val="RECIPE"/></item>
	<item id="3" type="EtcItem" name="Untradable">
		<set name="price" val="10"/><set name="is_tradable" val="false"/>
	</item>
	<item id="4" type="EtcItem" name="Old Name"><set name="price" val="5"/></item>
	<item id="4" type="EtcItem" name="New Name"><set name="price" val="6"/></item>
	<item id="8600" type="EtcItem" name="Herb of Life"><set name="etcitem_type" val="HERB"/></item>
</list>`)
	got := loadCleanItems(t, dir)
	wantNames := map[int32]string{5458: "Recipe: Halberd(60%)", 1: "Short Sword", 4: "New Name"}
	wantPrices := map[int32]int32{5458: 366000, 1: 768, 4: 6}
	if !reflect.DeepEqual(got.Names, wantNames) || !reflect.DeepEqual(got.Prices, wantPrices) {
		t.Errorf("Names = %v, Prices = %v; want %v, %v", got.Names, got.Prices, wantNames, wantPrices)
	}
	if _, ok := got.Etc[5458]; ok {
		t.Error("recipe scroll 5458 kept as an etc item")
	}
	if want := map[int32]bool{5458: true}; !reflect.DeepEqual(got.Stackable, want) {
		t.Errorf("Stackable = %v, want %v", got.Stackable, want)
	}
	if want := map[int32]bool{8600: true}; !reflect.DeepEqual(got.Herbs, want) {
		t.Errorf("Herbs = %v, want %v", got.Herbs, want)
	}
}

// TestLoadShippedValuables loads the valuables tables of a real datapack
// when BOT_DATAPACK_XML names its data/xml directory, and skips otherwise.
func TestLoadShippedValuables(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := Load(dir)
	if err != nil {
		t.Fatalf("Load(%s): %v", dir, err)
	}

	kinds := map[DropKind]int{}
	withPrivates := 0
	for _, npc := range dp.NPCs {
		for _, c := range npc.Drops {
			kinds[c.Kind]++
		}
		if len(npc.Privates) > 0 {
			withPrivates++
		}
	}
	wantKinds := map[DropKind]int{DropKindDrop: 4561, DropKindSpoil: 1645, DropKindCurrency: 1905, DropKindHerb: 7362}
	if !reflect.DeepEqual(kinds, wantKinds) {
		t.Errorf("drop categories = %v, want %v", kinds, wantKinds)
	}
	if withPrivates != 205 {
		t.Errorf("templates with privates = %d, want 205", withPrivates)
	}

	entryPrivates, aiTypes, params, spawnTimes := 0, 0, 0, 0
	for _, m := range dp.Spawnlist.Makers {
		if m.AIType != "" {
			aiTypes++
		}
		if m.SpawnTime.Kind != spawn.SpawnTimeNone {
			spawnTimes++
		}
		params += len(m.Params)
		for _, s := range m.Spawns {
			if len(s.Privates) > 0 {
				entryPrivates++
			}
		}
	}
	t.Logf("makers=%d with ai type=%d with spawnTime=%d params=%d entries with privates=%d",
		len(dp.Spawnlist.Makers), aiTypes, spawnTimes, params, entryPrivates)
	if aiTypes == 0 || spawnTimes == 0 || params == 0 || entryPrivates == 0 {
		t.Error("shipped spawnlist read no maker ai, spawnTime, params or entry privates")
	}

	if len(dp.Names) != len(dp.Prices) {
		t.Errorf("names = %d, prices = %d; want one name per price", len(dp.Names), len(dp.Prices))
	}
	if got := dp.Names[5458]; got != "Recipe: Halberd(60%)" {
		t.Errorf("Names[5458] = %q, want the recipe scroll's name", got)
	}
	if !dp.Stackable[5458] || dp.Stackable[121] {
		t.Errorf("Stackable[5458] = %v, Stackable[121] = %v; want a stacking recipe scroll, a sword that does not", dp.Stackable[5458], dp.Stackable[121])
	}
	if !dp.Herbs[8600] || dp.Herbs[1060] {
		t.Errorf("Herbs[8600] = %v, Herbs[1060] = %v; want Herb of Life, not a potion", dp.Herbs[8600], dp.Herbs[1060])
	}

	rows := 0
	for _, m := range dp.Multisells {
		rows += len(m.Rows)
	}
	// 779 of the 939 RECIPE scrolls are priced and tradable, 774 of them
	// named "Recipe: ..."; etcView keeps none of them.
	recipes := 0
	for id, name := range dp.Names {
		_, etc := dp.EtcItems[id]
		if strings.HasPrefix(name, "Recipe:") && !etc {
			recipes++
		}
	}
	t.Logf("names=%d recipe names=%d multisells=%d rows=%d restart points=%d",
		len(dp.Names), recipes, len(dp.Multisells), rows, len(dp.RestartPoints))
	if recipes != 774 {
		t.Errorf("recipe scroll names = %d, want 774", recipes)
	}
	if len(dp.Multisells) == 0 || rows == 0 {
		t.Error("shipped datapack loaded no multisell rows")
	}

	wantTI := []MapTile{{15, 23}, {15, 24}, {15, 25}, {16, 23}, {16, 24}, {16, 25}, {17, 24}, {17, 25}, {18, 25}}
	found := false
	for _, p := range dp.RestartPoints {
		if p.Name == "talking_island_town" {
			found = true
			if !reflect.DeepEqual(p.Tiles, wantTI) {
				t.Errorf("talking_island_town tiles = %v, want %v", p.Tiles, wantTI)
			}
		}
	}
	if !found {
		t.Error("no talking_island_town restart point")
	}
}
