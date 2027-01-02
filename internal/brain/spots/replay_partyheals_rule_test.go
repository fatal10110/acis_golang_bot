package spots_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestReplayPartyHealsRule checks which heals TestReplayPartyHeals leaves out of a class tree and
// when a member then turns from healer to attacker.
func TestReplayPartyHealsRule(t *testing.T) {
	heal := datapack.Skill{Type: "HEAL", Power: 100, MPConsume: 10}
	skills := map[datapack.SkillRef]datapack.Skill{
		{ID: 1015, Level: 1}: heal,
		{ID: 1401, Level: 1}: heal,
		{ID: 1401, Level: 2}: heal,
		{ID: 262, Level: 1}:  heal,
		{ID: 58, Level: 1}:   heal,
		{ID: 1040, Level: 1}: {Type: "BUFF", MPConsume: 10},
	}
	books := map[int32]int32{1015: 1050, 1401: 8401, 262: 3053, 1040: 9999}
	sold := map[int32]bool{1050: true}
	grant := func(id int32, level, at int) datapack.SkillGrant {
		return datapack.SkillGrant{ID: id, Level: level, MinLevel: at}
	}
	const bishop, paladin = 16, 5
	tests := []struct {
		name   string
		class  int32
		grants []datapack.SkillGrant
		want   []int32 // the skill ids left, in order
		turns  bool
	}{
		{name: "a sold book", class: bishop, grants: []datapack.SkillGrant{grant(1015, 1, 14)}, want: []int32{1015}},
		{
			name: "an unsold book, every level of the skill", class: bishop,
			grants: []datapack.SkillGrant{grant(1015, 1, 14), grant(1401, 1, 56), grant(1401, 2, 58)}, want: []int32{1015},
		},
		{name: "no book", class: bishop, grants: []datapack.SkillGrant{grant(58, 1, 40)}, want: []int32{58}},
		{name: "a buff with an unsold book stays", class: bishop, grants: []datapack.SkillGrant{grant(1040, 1, 7)}, want: []int32{1040}},
		{
			name: "a paladin loses the one heal of its kit, another heal of its tree left", class: paladin,
			grants: []datapack.SkillGrant{grant(262, 1, 40), grant(58, 1, 40)}, want: []int32{58}, turns: true,
		},
		{
			name: "a paladin before its heal turns nothing", class: paladin,
			grants: []datapack.SkillGrant{grant(262, 1, 70)},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			classes := map[int32]datapack.Class{tc.class: {ID: tc.class, Skills: slices.Clone(tc.grants)}}
			out, _, dropped := learnableClasses(classes, skills, books, sold)
			var got []int32
			for _, g := range out[tc.class].Skills {
				got = append(got, g.ID)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("skills left %v, want %v (dropped %v)", got, tc.want, slices.Collect(maps.Keys(dropped)))
			}
			if !slices.Equal(classes[tc.class].Skills, tc.grants) {
				t.Errorf("the shipped tree changed to %v", classes[tc.class].Skills)
			}
			if got := turns(classes[tc.class], skills, 60, dropped); got != tc.turns {
				t.Errorf("turns %v, want %v", got, tc.turns)
			}
		})
	}
}
