package botclient

import (
	"fmt"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSkillTableRowGates checks that every build's gates equal the table's,
// without the datapack: of every class with a row, at every level of its
// span, in every role and branch choice, the Weapons, Charges, ChargeToMax and
// Undead of its rotation and PvP steps, the From of those and of its toggles,
// and the Party of its buffs: what CompileBuild fills from the table. A Branch
// step's Weapons may differ only as keptGates lists. The From is compared from
// the row's first level up, and a class the table grants a step's or a
// toggle's skill at no level fails: its From would fill as 0.
func TestSkillTableRowGates(t *testing.T) {
	seen := make(map[string]bool)
	fail := func(format string, args ...any) {
		if msg := fmt.Sprintf(format, args...); !seen[msg] {
			seen[msg] = true
			t.Error(msg)
		}
	}
	kept := make(map[int32][]string)
	for _, g := range keptGates {
		kept[g.skill] = append(kept[g.skill], g.weapon)
	}
	check := func(class, start int32, row string, bd Build) {
		from := func(kind string, skill, got int32) {
			want, ok := SkillTable[skill].Granted[class]
			if !ok {
				fail("%s: %s %d is granted to the class at no level", row, kind, skill)
			} else if max(start, got) != max(start, want) {
				fail("%s: %s %d starts at %d, the class is granted it at %d", row, kind, skill, got, want)
			}
		}
		for _, tg := range bd.Kit.Toggles {
			from("toggle", tg.Skill, tg.From)
		}
		for _, st := range slices.Concat(bd.Kit.Rotation, bd.Kit.PvP) {
			e, ok := SkillTable[st.Skill]
			if !ok {
				fail("%s: step %d has no table entry", row, st.Skill)
				continue
			}
			weapons := slices.Sorted(slices.Values(st.Weapons))
			if gates := kept[st.Skill]; st.Branch && gates != nil {
				if len(weapons) != 1 || !slices.Contains(gates, weapons[0]) {
					fail("%s: step %d has the branch gate %v, want one of %v", row, st.Skill, weapons, gates)
				}
			} else if !slices.Equal(weapons, e.Weapons) {
				fail("%s: step %d has weapons %v, the table %v", row, st.Skill, weapons, e.Weapons)
			}
			// A listed gate still has to fit the skill (weaponsAllowed).
			if e.Weapons != nil && slices.ContainsFunc(weapons, func(w string) bool { return !slices.Contains(e.Weapons, w) }) {
				fail("%s: step %d has weapons %v, the skill takes %v", row, st.Skill, weapons, e.Weapons)
			}
			if st.Charges != e.Charges || st.ChargeToMax != e.ChargeToMax {
				fail("%s: step %d has charges %d to max %v, the table %d and %v", row, st.Skill, st.Charges, st.ChargeToMax, e.Charges, e.ChargeToMax)
			}
			from("step", st.Skill, st.From)
			if undead := e.Target == "UNDEAD" || e.Target == "AURA_UNDEAD"; st.Undead != undead {
				fail("%s: step %d has Undead %v, the skill targets %s", row, st.Skill, st.Undead, e.Target)
			}
		}
		for _, bf := range bd.Kit.Buffs {
			e, ok := SkillTable[bf.Skill]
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
						check(class, start, row, CompileBuild(race, class, level, role, BranchChoice{Pin: pin, ServitorLines: servitors}))
					}
				}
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
		if _, ok := SkillTable[id]; !ok {
			t.Errorf("skill %d: a kit casts it, skilltable.go has no entry", id)
		}
	}
}
