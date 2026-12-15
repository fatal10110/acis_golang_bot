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
// TestLoadNullConditionProblems covers a clause that compiles to nothing.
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

// loadCondFixture loads the testdata with skills/zz.xml set to body.
func loadCondFixture(t *testing.T, body string) *Datapack {
	t.Helper()
	dir := testdataCopy(t)
	if err := os.WriteFile(filepath.Join(dir, "skills", "zz.xml"), []byte(`<list>`+body+`</list>`), 0o600); err != nil {
		t.Fatal(err)
	}
	dp, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return dp
}

// TestLoadNullConditionProblems checks a clause that holds no condition,
// which the server's loader takes and its compiler turns into a nil root
// (a cast of the skill is refused whatever the other clauses say), is
// reported and leaves its level out unless it is passive, as a clause that
// does not compile is. One row per shape the compiler names, mirroring the
// server's null fixtures, and the neighbours that hold a condition and stay.
func TestLoadNullConditionProblems(t *testing.T) {
	tests := []struct {
		name, conds string
		wantErr     string // "" when the clauses hold a condition
	}{
		{"unknown element", `<cond><bogus level="1"/></cond>`, "<bogus> holds no condition"},
		{"player without attribute", `<cond><player/></cond>`, "<player> holds no condition"},
		{"player unknown attribute", `<cond><player bogus="1"/></cond>`, "<player> holds no condition"},
		{"empty target", `<cond><target/></cond>`, "<target> holds no condition"},
		{"target unknown attribute", `<cond><target bogus="1"/></cond>`, "<target> holds no condition"},
		{"using unknown attribute", `<cond><using bogus="1"/></cond>`, "<using> holds no condition"},
		{"game chance", `<cond><game chance="50"/></cond>`, "<game> holds no condition"},
		{"not without child", `<cond><not/></cond>`, "<not> holds no condition"},
		{"not around unknown", `<cond><not><bogus/></not></cond>`, "<not> holds no condition"},
		{"not around empty not", `<cond><not><not/></not></cond>`, "<not> holds no condition"},
		{"not around a condition", `<cond><not><player level="1"/></not></cond>`, ""},
		{"zero seeds", `<cond><player seed_fire="0"/></cond>`, "<player> holds no condition"},
		{"forces sum zero", `<cond><player battle_force="-1" spell_force="1"/></cond>`, "<player> holds no condition"},
		{"empty clause", `<cond></cond>`, "holds no condition"},
		{"second clause null", `<cond><player level="1"/></cond><cond><bogus/></cond>`, "<bogus> holds no condition"},
		{"unknown attribute beside a known one", `<cond><player bogus="1" level="1"/></cond>`, ""},
		{"empty and", `<cond><and/></cond>`, ""},
		{"using kind empty", `<cond><using kind=""/></cond>`, ""},
	}
	// The skill's operate type is a set, so one row runs as an active
	// skill, which a null clause leaves out, and as a passive, which stays.
	for _, tt := range tests {
		for _, passive := range []bool{false, true} {
			name, operate := tt.name+"/active", "ACTIVE"
			if passive {
				name, operate = tt.name+"/passive", "PASSIVE"
			}
			t.Run(name, func(t *testing.T) {
				dp := loadCondFixture(t, `<skill id="90001" levels="1" name="s"><set name="target" val="SELF"/>`+
					`<set name="operateType" val="`+operate+`"/><set name="skillType" val="BUFF"/>`+tt.conds+`</skill>`)
				if tt.wantErr == "" {
					if len(dp.Problems) != 0 {
						t.Fatalf("problems = %v, want none", dp.Problems)
					}
				} else {
					if len(dp.Problems) != 1 {
						t.Fatalf("problems = %v, want one", dp.Problems)
					}
					p := dp.Problems[0]
					if p.Kind != sharedxml.RejectedRow || p.Element != "list/skill/cond" ||
						!strings.Contains(p.Err.Error(), "skill 90001 level 1: condition: ") ||
						!strings.Contains(p.Err.Error(), tt.wantErr) {
						t.Errorf("problem = %v, want a rejected row of skill 90001 level 1 naming %q", p, tt.wantErr)
					}
				}
				_, ok := dp.Skills[SkillRef{ID: 90001, Level: 1}]
				if want := tt.wantErr == "" || passive; ok != want {
					t.Errorf("skill in Skills = %t, want %t", ok, want)
				}
			})
		}
	}
}

// TestLoadNullConditionEveryLevel checks a null clause is reported for each
// level that holds it, and for no level of another skill. A clause cannot be
// null for one level only: the loader resolves a table reference in none of
// the attributes that could make it so.
func TestLoadNullConditionEveryLevel(t *testing.T) {
	dp := loadCondFixture(t, `<skill id="90001" levels="2" name="s">`+condSkillSets+`<cond><player bogus="1"/></cond></skill>`+
		`<skill id="90002" levels="1" name="s">`+condSkillSets+`<cond><player level="1"/></cond></skill>`)
	if len(dp.Problems) != 2 {
		t.Fatalf("problems = %v, want one per level of skill 90001", dp.Problems)
	}
	for i, p := range dp.Problems {
		want := "skill 90001 level " + string(rune('1'+i)) + ": "
		if p.Kind != sharedxml.RejectedRow || !strings.Contains(p.Err.Error(), want) {
			t.Errorf("problem %d = %v, want a rejected row naming %q", i, p, want)
		}
	}
	for ref, want := range map[SkillRef]bool{{ID: 90001, Level: 1}: false, {ID: 90001, Level: 2}: false, {ID: 90002, Level: 1}: true} {
		if _, ok := dp.Skills[ref]; ok != want {
			t.Errorf("%+v in Skills = %t, want %t", ref, ok, want)
		}
	}
}

// TestShippedSkillConditionsHoldOne checks the shipped datapack has no skill
// level whose clause holds no condition, which the server would refuse to
// cast.
func TestShippedSkillConditionsHoldOne(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, p := range dp.Problems {
		if p.Element == "list/skill/cond" && strings.Contains(p.Err.Error(), "holds no condition") {
			t.Errorf("shipped skill clause holds no condition: %v", p)
		}
	}
}
