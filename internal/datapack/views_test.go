package datapack

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/spawn"
)

// requiredStats are the <npc> attributes the server's loader requires and a
// fixture here does not care about.
const requiredStats = ` pAtk="0" mAtk="0" pDef="0" mDef="0" radius="8" height="20" baseDamageRange="0;0;80;120"`

// testdataCopy is a copy of the testdata datapack a test may change.
func testdataCopy(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "xml"))); err != nil {
		t.Fatal(err)
	}
	return dir
}

// loadCleanNPCs is loadCleanItems of LoadNPCs, against the testdata items
// and skills.
func loadCleanNPCs(t *testing.T, dir string) map[int32]NPC {
	t.Helper()
	_, items, err := loadItems(filepath.Join("testdata", "xml", "items"))
	if err != nil {
		t.Fatalf("loadItems: %v", err)
	}
	_, skills, err := loadSkills(filepath.Join("testdata", "xml", "skills"))
	if err != nil {
		t.Fatalf("loadSkills: %v", err)
	}
	got, err := LoadNPCs(dir, items, skills, sharedxml.OnProblem(func(p sharedxml.Problem) { t.Errorf("problem: %s", p) }))
	if err != nil {
		t.Fatalf("LoadNPCs: %v", err)
	}
	return got
}

// TestLoadNPCViews checks what an NPC takes from the server's template: the
// renamed and converted fields, the race read as undead, and the drop and
// escort rows.
func TestLoadNPCViews(t *testing.T) {
	dir := writeXMLFile(t, "a.xml", `<list>
	<npc id="21544" name="Judge of Splendor" type="Monster"`+requiredStats+`>
		<set name="exp" val="531.5"/><set name="hp" val="900"/><set name="crit" val="8"/><set name="rHand" val="6"/>
		<set name="clanRange" val="300"/><set name="corpseTime" val="9"/>
		<drops>
			<category type="DROP" chance="70.5"><drop itemid="57" min="10" max="20" chance="60"/></category>
			<category type="SPOIL"><drop itemid="1" min="1" max="3" chance="100"/></category>
		</drops>
		<privates>
			<private id="21546" weight="2" respawn="100sec"/>
			<private id="21547" weight="1" respawn="no"/>
		</privates>
		<skills><skill id="4290" level="1"/></skills>
		<teachTo classes="0;18"/>
	</npc>
</list>`)
	want := NPC{
		ID: 21544, Name: "Judge of Splendor", Type: "Monster", Level: 1, Exp: 531.5, RunSpeed: 1, RightHand: 6,
		Combat:     Combat{HP: 900, AtkSpd: 300, Crit: 8, STR: 40, CON: 21, DEX: 30, INT: 20, WIT: 43, MEN: 20},
		Undead:     true,
		CorpseTime: 9 * time.Second,
		TeachTo:    []int32{0, 18},
		Drops: []DropCategory{
			{Kind: DropKindDrop, Chance: 70.5, Drops: []Drop{{ItemID: 57, Min: 10, Max: 20, Chance: 60}}},
			{Kind: DropKindSpoil, Chance: 100, Drops: []Drop{{ItemID: 1, Min: 1, Max: 3, Chance: 100}}},
		},
		Privates: []Private{
			{NPCID: 21546, Weight: 2, RespawnDelay: 100 * time.Second},
			{NPCID: 21547, Weight: 1, RespawnDelay: NoRespawn},
		},
	}
	// A clan range with no clan is not read.
	if got := loadCleanNPCs(t, dir)[21544]; !reflect.DeepEqual(got, want) {
		t.Errorf("NPC = %+v, want %+v", got, want)
	}
}

// TestLoadSpawnlistViews checks what a Maker takes from the server's: its
// territories, shared between makers, the parameters bots read, the spawn
// time and the counts as declared.
func TestLoadSpawnlistViews(t *testing.T) {
	dir := writeXMLFile(t, "a.xml", `<list>
	<territory name="t" minZ="-5" maxZ="5"><node x="0" y="0"/><node x="10" y="0"/><node x="0" y="10"/></territory>
	<npcmaker name="event_maker" territory="T" maximumNpcs="2" spawnTime="door_open(8)">
		<ai type="event_maker">
			<set name="EventName" val="extra_mob"/><set name="maker_name1" val="@linked_a"/><set name="Seal" val="@SEAL_REVELATION"/>
		</ai>
		<npc id="21544" total="2" respawn="100sec"><privates><private id="21546" weight="2"/></privates></npc>
		<npc id="20001" total="1" respawn="no" pos="1;2;3;4"/>
	</npcmaker>
	<npcmaker name="plain" ban="t" maximumNpcs="1" spawnTime="no_such_kind(1)"/>
</list>`)
	sl, err := LoadSpawnlist(dir, sharedxml.OnProblem(func(p sharedxml.Problem) { t.Errorf("problem: %s", p) }))
	if err != nil {
		t.Fatalf("LoadSpawnlist: %v", err)
	}
	if len(sl.Makers) != 2 {
		t.Fatalf("got %d makers, want 2", len(sl.Makers))
	}
	first, second := sl.Makers[0], sl.Makers[1]
	territory := &Territory{Name: "t", MinZ: -5, MaxZ: 5, Nodes: []Point{{0, 0}, {10, 0}, {0, 10}}}
	if !reflect.DeepEqual(first.Territories, []*Territory{territory}) || first.Banned != nil {
		t.Errorf("territories = %+v, banned = %+v", first.Territories, first.Banned)
	}
	if len(second.Banned) != 1 || len(first.Territories) != 1 || second.Banned[0] != first.Territories[0] {
		t.Error("makers naming one territory do not share it")
	}
	if want := map[string]string{"EventName": "extra_mob", "maker_name1": "linked_a"}; !reflect.DeepEqual(first.Params, want) {
		t.Errorf("Params = %v, want %v", first.Params, want)
	}
	if first.SpawnTime.Kind == spawn.SpawnTimeNone || second.SpawnTime.Kind != spawn.SpawnTimeNone {
		t.Errorf("SpawnTime kinds = %v, %v, want one and none", first.SpawnTime.Kind, second.SpawnTime.Kind)
	}
	wantSpawns := []Spawn{
		{NPCID: 21544, Total: 2, Respawn: 100 * time.Second, Privates: []Private{{NPCID: 21546, Weight: 2}}},
		{NPCID: 20001, Total: 1, Respawn: NoRespawn, Positions: []Position{{X: 1, Y: 2, Z: 3, Heading: 4}}},
	}
	if first.MaximumNPCs != 2 || !reflect.DeepEqual(first.Spawns, wantSpawns) {
		t.Errorf("MaximumNPCs = %d, Spawns = %+v; want 2, %+v", first.MaximumNPCs, first.Spawns, wantSpawns)
	}
}

// TestLoadTemplateProblems checks that what the NPC and spawnlist loaders
// leave out or cannot resolve reaches Datapack.Problems.
func TestLoadTemplateProblems(t *testing.T) {
	dir := testdataCopy(t)
	files := map[string]string{
		"npcs/z.xml": `<list><npc id="1" name="x" type="Monster" shiny="1"` + requiredStats + `>
	<drops><category type="DROP"><drop itemid="999999" min="1" max="1" chance="1"/></category></drops>
	<skills><skill id="999999" level="1" type="PASSIVE"/></skills>
</npc></list>`,
		"spawnlist/z.xml": `<list>
	<territory name="two_nodes" minZ="0" maxZ="1"><node x="0" y="0"/><node x="1" y="0"/></territory>
	<npcmaker name="z" territory="two_nodes" maximumNpcs="1"/>
</list>`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dp, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	type problem struct {
		kind sharedxml.ProblemKind
		file string
	}
	var got []problem
	for _, p := range dp.Problems {
		file, err := filepath.Rel(dir, p.File)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, problem{p.Kind, filepath.ToSlash(file)})
	}
	want := []problem{
		{sharedxml.UnknownAttribute, "npcs/z.xml"},
		{sharedxml.RejectedRow, "npcs/z.xml"}, // the drop of an undefined item
		{sharedxml.RejectedRow, "npcs/z.xml"}, // the undefined skill
		{sharedxml.RejectedRow, "spawnlist/z.xml"},
		{sharedxml.UnresolvedValue, "spawnlist/z.xml"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("problems = %v, want %v: %v", got, want, dp.Problems)
	}
	if n := dp.NPCs[1]; len(n.Drops) != 1 || len(n.Drops[0].Drops) != 0 {
		t.Errorf("Drops = %+v, want a category without the undefined item", n.Drops)
	}
}
