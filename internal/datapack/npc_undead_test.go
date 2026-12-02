package datapack

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadNPCsUndead checks the undead race as the server reads it
// (data/xml/npc.go buildNPCTemplate, npc/race.go): race skill 4290 is
// undead, the last race-marker skill wins, and 4416 sets the race from its
// level (1 undead) only while no marker set one.
func TestLoadNPCsUndead(t *testing.T) {
	for _, tt := range []struct {
		name, skills string
		want         bool
	}{
		{"no skills", ``, false},
		{"undead marker", `<skill id="4071" level="5" type="PASSIVE"/><skill id="4290" level="1" type="PASSIVE"/>`, true},
		{"another race", `<skill id="4292" level="1" type="PASSIVE"/>`, false},
		{"last marker wins", `<skill id="4290" level="1" type="PASSIVE"/><skill id="4295" level="1" type="PASSIVE"/>`, false},
		{"marker after another", `<skill id="4295" level="1" type="PASSIVE"/><skill id="4290" level="1" type="PASSIVE"/>`, true},
		{"race skill level 1", `<skill id="4416" level="1" type="PASSIVE"/>`, true},
		{"race skill level 2", `<skill id="4416" level="2" type="PASSIVE"/>`, false},
		{"race skill after a marker", `<skill id="4292" level="1" type="PASSIVE"/><skill id="4416" level="1" type="PASSIVE"/>`, false},
		{"marker after the race skill", `<skill id="4416" level="3" type="PASSIVE"/><skill id="4290" level="1" type="PASSIVE"/>`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			body := `<list><npc id="1" name="x" type="Monster"><skills>` + tt.skills + `</skills></npc></list>`
			if err := os.WriteFile(filepath.Join(dir, "a.xml"), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := LoadNPCs(dir)
			if err != nil {
				t.Fatalf("LoadNPCs: %v", err)
			}
			if got[1].Undead != tt.want {
				t.Errorf("Undead = %v, want %v", got[1].Undead, tt.want)
			}
		})
	}
}
