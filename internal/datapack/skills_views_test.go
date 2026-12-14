package datapack

import (
	"reflect"
	"testing"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
)

// TestLoadSkillsSelfEffects checks a Skill holds the effects its definition
// lands on the caster after the ones it lands on the target, and that an
// effect named by a table reads the level's row, as the server's loader
// resolves it.
func TestLoadSkillsSelfEffects(t *testing.T) {
	skills := loadCleanSkills(t, writeXMLFile(t, "a.xml", `<list>
<skill id="321" levels="1" name="Blinding Blow">
	<table name="#name"> Bluff </table>
	<set name="target" val="ONE"/><set name="operateType" val="ACTIVE"/><set name="skillType" val="BLOW"/>
	<for>
		<effect self="1" name="Buff" time="15" val="0" stackType="speed_up_special"/>
		<effect name="#name" val="0"/>
	</for>
</skill>
</list>`))
	want := []Effect{
		{Name: "Bluff", StackType: "none", Time: 1, Count: 1, EffectPower: -1},
		{Name: "Buff", StackType: "speed_up_special", Time: 15, Count: 1, EffectPower: -1},
	}
	sk := skills[SkillRef{ID: 321, Level: 1}]
	if !reflect.DeepEqual(sk.Effects, want) {
		t.Errorf("Effects = %+v, want %+v", sk.Effects, want)
	}
	// A blow that sets no baseCritRate has the server's 0.
	if sk.BaseCritRate != 0 {
		t.Errorf("BaseCritRate = %d, want 0", sk.BaseCritRate)
	}
}

// TestLoadSkillsRejected checks a skill the server's loader rejects is left
// out with the rest of its file and reported, and the load goes on.
func TestLoadSkillsRejected(t *testing.T) {
	const good = `<set name="target" val="SELF"/><set name="operateType" val="ACTIVE"/><set name="skillType" val="BUFF"/>`
	dir := writeXMLFile(t, "a.xml", `<list>
<skill id="1" levels="1" name="Kept">`+good+`</skill>
<skill id="2" levels="1" name="Broken" enchantLevels1="x">`+good+`</skill>
<skill id="3" levels="1" name="Behind">`+good+`</skill>
</list>`)
	var kinds []sharedxml.ProblemKind
	skills, err := LoadSkills(dir, sharedxml.OnProblem(func(p sharedxml.Problem) { kinds = append(kinds, p.Kind) }))
	if err != nil {
		t.Fatalf("LoadSkills: %v", err)
	}
	if _, ok := skills[SkillRef{ID: 1, Level: 1}]; !ok || len(skills) != 1 {
		t.Errorf("Skills = %+v, want skill 1 alone", skills)
	}
	if !reflect.DeepEqual(kinds, []sharedxml.ProblemKind{sharedxml.RejectedRow}) {
		t.Errorf("problems = %v, want one rejected row", kinds)
	}
}
