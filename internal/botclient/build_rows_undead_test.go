package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestBehaviorRowsUndead checks checkRow's undead rule on a fixture tree:
// a step of a skill of datapack target UNDEAD or AURA_UNDEAD passes only
// with its Undead gate, and an Undead step of any other skill fails (#978).
func TestBehaviorRowsUndead(t *testing.T) {
	const nuke, undeadNuke, undeadAura = int32(100), int32(101), int32(102)
	classes := map[int32]datapack.Class{10: {ID: 10, Parent: -1, Skills: []datapack.SkillGrant{
		{ID: nuke, Level: 1, MinLevel: 1}, {ID: undeadNuke, Level: 1, MinLevel: 1}, {ID: undeadAura, Level: 1, MinLevel: 1},
	}}}
	skills := map[datapack.SkillRef]datapack.Skill{
		{ID: nuke, Level: 1}:       {Target: "ONE"},
		{ID: undeadNuke, Level: 1}: {Target: "UNDEAD"},
		{ID: undeadAura, Level: 1}: {Target: "AURA_UNDEAD"},
	}
	for _, tt := range []struct {
		name string
		step Step
		fail bool
	}{
		{"undead skill gated", Step{Skill: undeadNuke, Undead: true}, false},
		{"undead aura gated", Step{Skill: undeadAura, Undead: true}, false},
		{"plain skill ungated", Step{Skill: nuke}, false},
		{"undead skill ungated", Step{Skill: undeadNuke}, true},
		{"plain skill gated", Step{Skill: nuke, Undead: true}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := behaviorRow{name: "fixture", class: 10, start: 1, end: 19, kit: ClassKit{Rotation: []Step{tt.step}}}
			if errs := checkRow(r, classes, skills); (len(errs) > 0) != tt.fail {
				t.Errorf("checkRow = %v, want failing %v", errs, tt.fail)
			}
		})
	}
}
