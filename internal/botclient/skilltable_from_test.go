package botclient

import (
	"maps"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSkillTableRowFrom checks that no row writes a step's or a toggle's From:
// CompileBuild fills it from skillTable (grantedFrom). A buff's and a heal's
// From stay written.
func TestSkillTableRowFrom(t *testing.T) {
	for _, table := range shippedKits {
		for _, class := range slices.Sorted(maps.Keys(table)) {
			kit := table[class]
			for _, st := range slices.Concat(kit.Rotation, kit.PvP) {
				if st.From != 0 {
					t.Errorf("class %d: step %d writes From %d; skilltable.go holds it", class, st.Skill, st.From)
				}
			}
			for _, tg := range kit.Toggles {
				if tg.From != 0 {
					t.Errorf("class %d: toggle %d writes From %d; skilltable.go holds it", class, tg.Skill, tg.From)
				}
			}
		}
	}
}

// TestCompileBuildFromAfterDelevel checks that a bot a death dropped a level
// under its class's first one keeps the steps and toggles of the skills it got
// there: the server keeps them, and only a From above the row's first level
// filters on the level.
func TestCompileBuildFromAfterDelevel(t *testing.T) {
	for _, c := range []struct {
		class, level, skill int32
		toggle              bool
	}{
		{class: classWarrior, level: 19, skill: skillStunAttack},
		{class: classRogue, level: 19, skill: skillViciousStance, toggle: true},
		{class: classGladiator, level: 39, skill: skillTripleSlash},
	} {
		race, _ := datapack.ClassRace(c.class)
		kit := CompileBuild(race, c.class, c.level, RoleDamage, BranchChoice{}).Kit
		var has bool
		if c.toggle {
			has = slices.ContainsFunc(kit.Toggles, func(tg Toggle) bool { return tg.Skill == c.skill })
		} else {
			has = slices.ContainsFunc(kit.Rotation, func(st Step) bool { return st.Skill == c.skill })
		}
		if !has {
			t.Errorf("class %d level %d: skill %d is left out", c.class, c.level, c.skill)
		}
	}
}
