package datapack

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadSkillReagents checks the item a skill level consumes per cast:
// itemConsumeId as a plain value, itemConsumeCount from a #table by level,
// as Mana Regeneration's Spirit Ore (skills/1000-1099.xml); a skill with
// neither reads 0 for both.
func TestLoadSkillReagents(t *testing.T) {
	dir := t.TempDir()
	body := `<list>
<skill id="1047" levels="4" name="Mana Regeneration">
	<table name="#itemConsumeCount"> 7 9 12 15 </table>
	<set name="itemConsumeId" val="3031"/>
	<set name="itemConsumeCount" val="#itemConsumeCount"/>
	<set name="target" val="ONE"/><set name="operateType" val="ACTIVE"/><set name="skillType" val="BUFF"/>
</skill>
<skill id="1177" levels="1" name="Wind Strike">
	<set name="target" val="ONE"/><set name="operateType" val="ACTIVE"/><set name="skillType" val="MDAM"/>
</skill>
</list>`
	if err := os.WriteFile(filepath.Join(dir, "a.xml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	skills := loadCleanSkills(t, dir)
	for _, tt := range []struct {
		ref   SkillRef
		id    int32
		count int32
	}{
		{SkillRef{ID: 1047, Level: 1}, 3031, 7},
		{SkillRef{ID: 1047, Level: 2}, 3031, 9},
		{SkillRef{ID: 1047, Level: 3}, 3031, 12},
		{SkillRef{ID: 1047, Level: 4}, 3031, 15},
		{SkillRef{ID: 1177, Level: 1}, 0, 0},
	} {
		sk := skills[tt.ref]
		if sk.ItemConsumeID != tt.id || sk.ItemConsumeCount != tt.count {
			t.Errorf("%v consumes %d x%d, want %d x%d", tt.ref, sk.ItemConsumeID, sk.ItemConsumeCount, tt.id, tt.count)
		}
	}
}
