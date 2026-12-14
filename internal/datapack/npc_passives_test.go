package datapack

import (
	"path/filepath"
	"slices"
	"testing"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/skill"
)

// passiveRefs are the ids and levels of defs, in order.
func passiveRefs(defs []*skill.Definition) []SkillRef {
	var out []SkillRef
	for _, d := range defs {
		out = append(out, SkillRef{ID: int32(d.ID), Level: int32(d.Level)})
	}
	return out
}

// An NPC's passives are the definitions of its template's refs, in the
// template's order; one the skill table lacks is left out, as the server's
// TemplatePassiveMods does.
func TestPassiveSkills(t *testing.T) {
	_, table, err := loadSkills(filepath.Join("testdata", "xml", "skills"), sharedxml.OnProblem(func(sharedxml.Problem) {}))
	if err != nil {
		t.Fatal(err)
	}
	refs := []skill.Ref{{ID: 163, Level: 1}, {ID: 999999, Level: 1}, {ID: 163, Level: 999}, {ID: 163, Level: 1}}
	tests := []struct {
		name  string
		refs  []skill.Ref
		table *skill.Table
		want  []SkillRef
	}{
		{"known refs in order, unknown left out", refs, table, []SkillRef{{ID: 163, Level: 1}, {ID: 163, Level: 1}}},
		{"no refs", nil, table, nil},
		{"no table", refs, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kept := make(map[skill.Ref]*skill.Definition)
			if got := passiveRefs(passiveSkills(tt.refs, tt.table, kept)); !slices.Equal(got, tt.want) {
				t.Errorf("passiveSkills = %v, want %v", got, tt.want)
			}
		})
	}
}
