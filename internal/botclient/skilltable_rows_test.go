package botclient

import (
	"maps"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// keptGate is one gate a row writes itself instead of taking skillTable's:
// a Weapons kind of the rotation or PvP steps of skill in class's row.
type keptGate struct {
	class, skill int32
	weapon       string
}

// keptGates are the rows that keep a literal on purpose: branch gates
// (Step.Branch: a row's "Dagger:" or "Bow:" prefix, and Duelist Spirit's
// dual-only stats) on a skill that takes any weapon, or more kinds than the
// gate's.
var keptGates = []keptGate{
	{classGladiator, skillDuelistSpirit, "DUAL"},
	{classRogue, skillDash, "DAGGER"},
	{classRogue, skillRapidShot, "BOW"},
	{classTreasureHunter, skillDash, "DAGGER"},
	{classHawkeye, skillDash, "DAGGER"},
	{classHawkeye, skillRapidShot, "BOW"},
	{classElvenScout, skillRapidShot, "BOW"},
	{classElvenScout, skillEntangle, "BOW"},
	{classElvenScout, skillEntangle, "DAGGER"},
	{classSilverRanger, skillRapidShot, "BOW"},
	{classAssassin, SkillDrainHealth, "DAGGER"},
	{classAssassin, skillRapidShot, "BOW"},
	{classAssassin, skillPowerBreak, "DAGGER"},
	{classAssassin, skillPoison, "DAGGER"},
	{classAssassin, skillSting, "DAGGER"},
	{classPhantomRanger, skillRapidShot, "BOW"},
}

// TestSkillTableRowLiterals checks that the rows leave the gates skillTable
// holds to CompileBuild: no step writes Charges, ChargeToMax or Undead, no
// buff Party, and a step writes Weapons only where it means to differ from
// the skill's, each such row listed here.
func TestSkillTableRowLiterals(t *testing.T) {
	got := map[keptGate]bool{}
	for _, table := range shippedKits {
		for _, class := range slices.Sorted(maps.Keys(table)) {
			kit := table[class]
			for _, st := range slices.Concat(kit.Rotation, kit.PvP) {
				if st.Charges != 0 || st.ChargeToMax || st.Undead {
					t.Errorf("class %d: step %d writes charges %d, to max %v, Undead %v; skilltable.go holds them", class, st.Skill, st.Charges, st.ChargeToMax, st.Undead)
				}
				if st.Weapons == nil {
					continue
				}
				if slices.Equal(slices.Sorted(slices.Values(st.Weapons)), SkillTable[st.Skill].Weapons) {
					t.Errorf("class %d: step %d writes the skill's own weapons %v", class, st.Skill, st.Weapons)
					continue
				}
				for _, w := range st.Weapons {
					got[keptGate{class, st.Skill, w}] = true
				}
			}
			for _, bf := range kit.Buffs {
				if bf.Party {
					t.Errorf("class %d: buff %d writes Party; skilltable.go holds it", class, bf.Skill)
				}
			}
		}
	}
	for _, g := range keptGates {
		if !got[g] {
			t.Errorf("listed gate %+v is in no row", g)
		}
		delete(got, g)
	}
	for g := range got {
		t.Errorf("unlisted gate {%d, %d, %q}", g.class, g.skill, g.weapon)
	}
}

// TestPvPRowTableTableGates checks, without the datapack, that the PvP row
// table reads a raw row's gates from skillTable: a bow skill's step without
// Weapons goes to the bow row only, and an undead-only step to neither.
func TestPvPRowTableTableGates(t *testing.T) {
	const rogue = 7
	kits := []map[int32]ClassKit{{rogue: {
		Rotation: []Step{{Skill: skillDisruptUndead}},
		PvP:      []Step{{Skill: skillPowerShot}},
	}}}
	m := &TravelMap{
		classes: map[int32]datapack.Class{rogue: {Skills: []datapack.SkillGrant{
			{ID: skillPowerShot, Level: 1, MinLevel: 20},
			{ID: skillDisruptUndead, Level: 1, MinLevel: 20},
		}}},
		skills: map[datapack.SkillRef]datapack.Skill{
			{ID: skillPowerShot, Level: 1}:     {Type: "PDAM", Power: 1},
			{ID: skillDisruptUndead, Level: 1}: {Type: "MDAM", Power: 1},
		},
	}
	got := pvpRowTable(m, kits, 20)
	bow, _ := charmodel.ClassRow(rogue, true)
	if len(got) != 1 || len(got[bow]) != 1 {
		t.Errorf("row table %v, want Power Shot alone on the bow row %v", got, bow)
	}
}
