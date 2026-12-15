package datapack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
)

const condSkillSets = `<set name="target" val="SELF"/><set name="operateType" val="ACTIVE"/><set name="skillType" val="BUFF"/>`

// TestLoadSkillsChargesLiteral checks a Charges value and its attribute name
// are read as the server reads them, an integer literal in any base.
func TestLoadSkillsChargesLiteral(t *testing.T) {
	tests := []struct {
		name, cond string
		want       ChargeCond
	}{
		{"decimal", `<player Charges="2"/>`, ChargeCond{Min: 2}},
		{"hex", `<player Charges="0x2"/>`, ChargeCond{Min: 2}},
		{"octal", `<player Charges="010"/>`, ChargeCond{Min: 8}},
		{"negated hex", `<not><player Charges="0X3"/></not>`, ChargeCond{Min: 3, Not: true}},
		{"lower-case name", `<player charges="4"/>`, ChargeCond{Min: 4}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			skills := loadCleanSkills(t, writeXMLFile(t, "a.xml", `<list><skill id="1" levels="1" name="s">`+
				condSkillSets+`<cond>`+tt.cond+`</cond></skill></list>`))
			if got := skills[SkillRef{ID: 1, Level: 1}].Charges; got != tt.want {
				t.Errorf("Charges = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestLoadConditionProblems checks a skill condition the server cannot use
// is reported and does not fail the load, and that the bot is left without
// the skill it guards: a Charges value that is no literal (the server's
// loader rejects the skill), and a clause the loader takes and the server
// cannot compile (it refuses every cast; a passive has none to refuse).
func TestLoadConditionProblems(t *testing.T) {
	// The server takes the zone as the second child node, so it is written
	// on a line of its own.
	const flat = `<player insidePoly="true">
<zone minZ="0" maxZ="1"><node x="0" y="0"/></zone>
</player>`
	tests := []struct {
		name, file string
		kept       bool
		wantErr    string
	}{
		{
			"charges no literal",
			`<skill id="90001" levels="1" name="s">` + condSkillSets + `<cond><player Charges="two"/></cond></skill>`,
			false, "two",
		},
		{
			"clause does not compile",
			`<skill id="90001" levels="1" name="s">` + condSkillSets +
				`<cond><player Charges="1"/></cond><cond>` + flat + `</cond></skill>`,
			false, "skill 90001 level 1: condition: <player insidePoly=",
		},
		{
			"passive",
			`<skill id="90001" levels="1" name="s"><set name="target" val="SELF"/><set name="operateType" val="PASSIVE"/>` +
				`<set name="skillType" val="BUFF"/><cond>` + flat + `</cond></skill>`,
			true, "skill 90001 level 1: condition: <player insidePoly=",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := testdataCopy(t)
			path := filepath.Join(dir, "skills", "zz.xml")
			if err := os.WriteFile(path, []byte(`<list>`+tt.file+`</list>`), 0o600); err != nil {
				t.Fatal(err)
			}
			dp, err := Load(dir)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if len(dp.Problems) != 1 {
				t.Fatalf("problems = %v, want one", dp.Problems)
			}
			p := dp.Problems[0]
			if p.Kind != sharedxml.RejectedRow || !strings.Contains(p.Err.Error(), tt.wantErr) {
				t.Errorf("problem = %v, want a rejected row naming %q", p, tt.wantErr)
			}
			if _, ok := dp.Skills[SkillRef{ID: 90001, Level: 1}]; ok != tt.kept {
				t.Errorf("skill in Skills = %t, want %t", ok, tt.kept)
			}
		})
	}
}
