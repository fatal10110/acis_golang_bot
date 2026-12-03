package datapack

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// sampleHealSps is testdata/xml/healSps.xml.
var sampleHealSps = HealSpsTable{
	{MagicLevel: 1, Correction: 17, NeededMAtk: 6},
	{MagicLevel: 7, Correction: 27, NeededMAtk: 20},
	{MagicLevel: 14, Correction: 42, NeededMAtk: 30},
	{MagicLevel: 35, Correction: 103, NeededMAtk: 120},
	{MagicLevel: 74, Correction: 281, NeededMAtk: 850},
	{SkillID: 1401, SkillLevel: 11, Correction: 286, NeededMAtk: 875},
	{MagicLevel: 76, Correction: 292.5, NeededMAtk: 900},
}

func TestLoadHealSpsSample(t *testing.T) {
	got, err := LoadHealSps(filepath.Join("testdata", "xml", "healSps.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, sampleHealSps) {
		t.Fatalf("LoadHealSps = %+v, want %+v", got, sampleHealSps)
	}
	dp, err := Load(filepath.Join("testdata", "xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dp.HealSps, sampleHealSps) {
		t.Fatalf("Load HealSps = %+v, want %+v", dp.HealSps, sampleHealSps)
	}
}

// TestLoadHealSpsRejects checks the entries the server's loader refuses
// (data/xml/single_misc.go healSpsElement.build, model/skill NewHealSps).
func TestLoadHealSpsRejects(t *testing.T) {
	for _, tt := range []struct{ name, entry, want string }{
		{"no correction", `<healSps magicLevel="1" neededMatk="6"/>`, "correction"},
		{"no neededMatk", `<healSps magicLevel="1" correction="17"/>`, "neededMatk"},
		{"skillId without skillLevel", `<healSps skillId="1401" correction="286" neededMatk="875"/>`, "skillLevel"},
		{"no selector", `<healSps correction="17" neededMatk="6"/>`, "magicLevel"},
		{"bad correction", `<healSps magicLevel="1" correction="x" neededMatk="6"/>`, "correction"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "healSps.xml")
			if err := os.WriteFile(path, []byte("<list>"+tt.entry+"</list>"), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := LoadHealSps(path)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("LoadHealSps error %v, want one naming %q", err, tt.want)
			}
		})
	}
}

// TestHealSpsEntry checks Entry against the server's lookup
// (model/skill/healsps.go HealSpsTable.Calculate).
func TestHealSpsEntry(t *testing.T) {
	// A skill entry has magic level 0, which the magic level pass also
	// weighs; of equal magic levels the first is kept.
	ties := HealSpsTable{
		{SkillID: 1401, SkillLevel: 11, Correction: 286, NeededMAtk: 875},
		{MagicLevel: 5, Correction: 10, NeededMAtk: 1},
		{MagicLevel: 5, Correction: 20, NeededMAtk: 2},
	}
	for _, tt := range []struct {
		name         string
		table        HealSpsTable
		id, level    int32
		magicLevel   int
		want         HealSps
		wantSelected bool
	}{
		{"skill entry before magic level", sampleHealSps, 1401, 11, 80, sampleHealSps[5], true},
		{"skill entry at magic level 0", sampleHealSps, 1401, 11, 0, sampleHealSps[5], true},
		{"other level of the skill by magic level", sampleHealSps, 1401, 10, 74, sampleHealSps[4], true},
		{"exact magic level", sampleHealSps, 1011, 1, 7, sampleHealSps[1], true},
		{"highest magic level below", sampleHealSps, 1011, 5, 12, sampleHealSps[1], true},
		{"above every magic level", sampleHealSps, 1011, 18, 85, sampleHealSps[6], true},
		{"magic level 0 takes none", sampleHealSps, 1011, 1, 0, HealSps{}, false},
		{"below every magic level", sampleHealSps[1:5], 1011, 1, 3, HealSps{}, false},
		{"empty table", nil, 1011, 1, 30, HealSps{}, false},
		{"skill entry by magic level 0", ties, 1011, 1, 3, ties[0], true},
		{"first of equal magic levels", ties, 1011, 1, 9, ties[1], true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := tt.table.Entry(tt.id, tt.level, tt.magicLevel)
			if ok != tt.wantSelected || got != tt.want {
				t.Fatalf("Entry(%d, %d, %d) = %+v, %v; want %+v, %v", tt.id, tt.level, tt.magicLevel, got, ok, tt.want, tt.wantSelected)
			}
		})
	}
}
