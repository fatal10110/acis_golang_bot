package botclient

import (
	"fmt"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// branchGates are the Branch steps' weapon gates that differ from the
// table's on purpose: a branch gate (Step.Branch) on a skill that takes any
// weapon, or more kinds than the branch's. A Branch step of a skill listed
// here holds one of these gates, of any other skill the table's.
var branchGates = map[int32][][]string{
	4:   {{"DAGGER"}},          // Dash
	70:  {{"DAGGER"}},          // Drain Health
	99:  {{"BOW"}},             // Rapid Shot
	102: {{"BOW"}, {"DAGGER"}}, // Entangle
	115: {{"DAGGER"}},          // Power Break
	129: {{"DAGGER"}},          // Poison
	223: {{"DAGGER"}},          // Sting
	297: {{"DUAL"}},            // Duelist Spirit
}

// TestSkillTableRowGates checks that every build's gates equal the table's,
// without the datapack: of every class with a row, at every level of its
// span, in every role and branch choice, the Weapons, Charges, ChargeToMax and
// Undead of its rotation and PvP steps and the Party of its buffs. A Branch
// step's Weapons may differ only as branchGates lists.
func TestSkillTableRowGates(t *testing.T) {
	seen := make(map[string]bool)
	fail := func(format string, args ...any) {
		if msg := fmt.Sprintf(format, args...); !seen[msg] {
			seen[msg] = true
			t.Error(msg)
		}
	}
	listed := make(map[string]bool)
	check := func(row string, bd Build) {
		for _, st := range slices.Concat(bd.Kit.Rotation, bd.Kit.PvP) {
			e, ok := skillTable[st.Skill]
			if !ok {
				fail("%s: step %d has no table entry", row, st.Skill)
				continue
			}
			weapons := slices.Sorted(slices.Values(st.Weapons))
			want := [][]string{e.Weapons}
			if gates, ok := branchGates[st.Skill]; ok && st.Branch {
				want = gates
				listed[fmt.Sprint(st.Skill, weapons)] = true
			}
			if !slices.ContainsFunc(want, func(w []string) bool { return slices.Equal(w, weapons) }) {
				fail("%s: step %d (branch %v) has weapons %v, want one of %v", row, st.Skill, st.Branch, weapons, want)
			}
			// A listed gate still has to fit the skill (weaponsAllowed).
			if e.Weapons != nil && slices.ContainsFunc(weapons, func(w string) bool { return !slices.Contains(e.Weapons, w) }) {
				fail("%s: step %d has weapons %v, the skill takes %v", row, st.Skill, weapons, e.Weapons)
			}
			if st.Charges != e.Charges || st.ChargeToMax != e.ChargeToMax {
				fail("%s: step %d has charges %d to max %v, the table %d and %v", row, st.Skill, st.Charges, st.ChargeToMax, e.Charges, e.ChargeToMax)
			}
			if undead := e.Target == "UNDEAD" || e.Target == "AURA_UNDEAD"; st.Undead != undead {
				fail("%s: step %d has Undead %v, the skill targets %s", row, st.Skill, st.Undead, e.Target)
			}
		}
		for _, bf := range bd.Kit.Buffs {
			e, ok := skillTable[bf.Skill]
			if !ok {
				fail("%s: buff %d has no table entry", row, bf.Skill)
				continue
			}
			if bf.Party != (e.Target == "PARTY") {
				fail("%s: buff %d has Party %v, the skill targets %s", row, bf.Skill, bf.Party, e.Target)
			}
		}
	}
	for class := range int32(lastClassID) {
		start, end, ok := rowSpan(class)
		if !ok {
			continue
		}
		race, _ := datapack.ClassRace(class)
		pins := []int32{0}
		if base, _ := datapack.BaseClass(class); base == class {
			pins = append(pins, BranchPins(class)...)
		}
		for _, role := range []Role{RoleDamage, RoleSupport, RoleCrafter} {
			row := fmt.Sprintf("class %d %v", class, role)
			for level := start; level <= end; level++ {
				for _, pin := range pins {
					for _, servitors := range []bool{false, true} {
						check(row, CompileBuild(race, class, level, role, BranchChoice{Pin: pin, ServitorLines: servitors}))
					}
				}
			}
		}
	}
	for skill, gates := range branchGates {
		for _, gate := range gates {
			if !listed[fmt.Sprint(skill, gate)] {
				t.Errorf("branchGates: no build has a Branch step %d with weapons %v", skill, gate)
			}
		}
	}
}

// TestSkillTableCoversKits checks that every skill a kit casts, its rows',
// toggles' and PvP steps' included, has a table entry. A step without one
// would compile with no weapon or charge gate once CompileBuild fills the
// gates from the table, and the server would refuse its casts.
func TestSkillTableCoversKits(t *testing.T) {
	for _, id := range castSkills(shippedKits) {
		if _, ok := skillTable[id]; !ok {
			t.Errorf("skill %d: a kit casts it, skilltable.go has no entry", id)
		}
	}
}
