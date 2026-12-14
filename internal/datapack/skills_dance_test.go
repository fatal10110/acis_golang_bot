package datapack

import (
	"os"
	"path/filepath"
	"testing"
)

// A dance or song reads isDance and the nextDanceCost of its level, the MP the
// server adds for each one already up; any other skill has neither.
func TestLoadSkillsDance(t *testing.T) {
	const body = `<list>
<skill id="267" levels="2" name="Song of Warding">
<table name="#next"> 30 40 </table>
<set name="target" val="PARTY"/><set name="operateType" val="ACTIVE"/><set name="skillType" val="BUFF"/>
<set name="isDance" val="true"/><set name="nextDanceCost" val="#next"/><set name="mpConsume" val="60"/>
</skill>
<skill id="1" levels="1" name="Plain"><set name="target" val="SELF"/><set name="operateType" val="ACTIVE"/><set name="skillType" val="BUFF"/><set name="mpConsume" val="5"/></skill>
</list>`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.xml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	skills := loadCleanSkills(t, dir)
	for _, tc := range []struct {
		ref   SkillRef
		dance bool
		next  int
	}{
		{SkillRef{ID: 267, Level: 1}, true, 30},
		{SkillRef{ID: 267, Level: 2}, true, 40},
		{SkillRef{ID: 1, Level: 1}, false, 0},
	} {
		sk, ok := skills[tc.ref]
		if !ok || sk.Dance != tc.dance || sk.NextDanceCost != tc.next {
			t.Errorf("skill %v: ok %v, Dance %v, NextDanceCost %d; want %v, %d", tc.ref, ok, sk.Dance, sk.NextDanceCost, tc.dance, tc.next)
		}
	}
}
