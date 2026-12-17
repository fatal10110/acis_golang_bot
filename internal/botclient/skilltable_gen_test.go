package botclient

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

var updateSkillTable = flag.Bool("update-skill-table", false, "rewrite skilltable.go from BOT_DATAPACK_XML")

const skillTableFile = "skilltable.go"

// skillTableHead is the generated file up to the table's entries.
const skillTableHead = `package botclient

// This file is the datapack's word on every skill a kit casts, compiled in
// because CompileBuild takes no datapack. TestBehaviorRowsShipped checks that
// it equals the datapack; on a machine that has one, rewrite it with
//
//	BOT_DATAPACK_XML=<data/xml> go test ./internal/botclient -run TestBehaviorRowsShipped -update-skill-table
//
// A lane without the datapack that adds a skill to a kit adds its entry here
// by hand; PR CI has the datapack and fails until this file is exactly what
// the command above writes.

// tableSkill is what the table holds of one skill.
type tableSkill struct {
	// Target is the skill's target as the datapack writes it: PARTY is a party
	// skill, UNDEAD and AURA_UNDEAD go at undead targets only.
	Target string
	// Weapons are the weapon kinds of its weaponsAllowed, sorted; nil casts
	// with any weapon.
	Weapons []string
	// Charges is the number of force charges its Charges condition asks for,
	// and ChargeToMax marks a charging skill, which the server refuses from its
	// maximum up (Step.Charges, Step.ChargeToMax).
	Charges     int
	ChargeToMax bool
	// Granted maps a class to the first character level its merged skill tree
	// grants the skill at.
	Granted map[int32]int32
}

// SkillTable is keyed by skill id.
var SkillTable = map[int32]tableSkill{
`

// castSkills are the ids of every skill a kit of kits casts, sorted: its
// rotation and PvP steps, toggles, buffs, heals, summons and servitor casts,
// corpse casts, flee skill, Relax and Sweep.
func castSkills(kits []map[int32]ClassKit) []int32 {
	set := make(map[int32]bool)
	add := func(ids ...int32) {
		for _, id := range ids {
			if id != 0 {
				set[id] = true
			}
		}
	}
	for _, table := range kits {
		for _, k := range table {
			for _, st := range slices.Concat(k.Rotation, k.PvP) {
				add(st.Skill)
			}
			for _, tg := range k.Toggles {
				add(tg.Skill)
			}
			for _, bf := range k.Buffs {
				add(bf.Skill)
			}
			for _, h := range k.Heals {
				add(h.Skill)
			}
			add(k.Summons...)
			add(k.ServitorBuffs...)
			add(k.Corpse.Summons...)
			add(k.ServitorHeal, k.Corpse.Drain, k.Corpse.Burst, k.Flee, k.Relax, k.Sweep)
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// gatesOf is a table entry's part that one level of a skill gives.
func gatesOf(sk datapack.Skill) tableSkill {
	e := tableSkill{Target: sk.Target, ChargeToMax: sk.Charges.Not}
	if len(sk.WeaponsAllowed) > 0 {
		e.Weapons = slices.Sorted(slices.Values(sk.WeaponsAllowed))
	}
	// A charging skill's Min is its maximum, which may grow with its level.
	if !sk.Charges.Not {
		e.Charges = sk.Charges.Min
	}
	return e
}

// skillEntry is the table entry of skill id and the skill's name. It fails
// when no class is granted the skill, a granted level has no template, or two
// granted levels disagree on a gate: one entry cannot hold both.
func skillEntry(id int32, classes map[int32]datapack.Class, skills map[datapack.SkillRef]datapack.Skill) (tableSkill, string, error) {
	granted := make(map[int32]int32)
	var levels []int
	for class, c := range classes {
		if lvl, ok := firstMinLevel(c, id); ok {
			granted[class] = lvl
		}
		for _, g := range c.Skills {
			if g.ID == id {
				levels = append(levels, g.Level)
			}
		}
	}
	if len(levels) == 0 {
		return tableSkill{}, "", fmt.Errorf("skill %d: no class is granted it", id)
	}
	slices.Sort(levels)
	levels = slices.Compact(levels)
	var entry tableSkill
	var name string
	for i, level := range levels {
		sk, ok := skills[datapack.SkillRef{ID: id, Level: int32(level)}]
		if !ok {
			return tableSkill{}, "", fmt.Errorf("skill %d level %d: no template", id, level)
		}
		e := gatesOf(sk)
		if i == 0 {
			entry, name = e, sk.Name
			continue
		}
		if e.Target != entry.Target || !slices.Equal(e.Weapons, entry.Weapons) || e.Charges != entry.Charges || e.ChargeToMax != entry.ChargeToMax {
			return tableSkill{}, "", fmt.Errorf("skill %d: levels %d and %d disagree: %+v and %+v", id, levels[0], level, entry, e)
		}
	}
	entry.Granted = granted
	return entry, name, nil
}

// renderSkillTable is the source of skilltable.go for the skills ids.
func renderSkillTable(ids []int32, classes map[int32]datapack.Class, skills map[datapack.SkillRef]datapack.Skill) ([]byte, error) {
	var b strings.Builder
	b.WriteString(skillTableHead)
	for _, id := range ids {
		e, name, err := skillEntry(id, classes, skills)
		if err != nil {
			return nil, err
		}
		fields := []string{fmt.Sprintf("Target: %q", e.Target)}
		if e.Weapons != nil {
			fields = append(fields, fmt.Sprintf("Weapons: %#v", e.Weapons))
		}
		if e.Charges != 0 {
			fields = append(fields, fmt.Sprintf("Charges: %d", e.Charges))
		}
		if e.ChargeToMax {
			fields = append(fields, "ChargeToMax: true")
		}
		fields = append(fields, fmt.Sprintf("Granted: %#v", e.Granted))
		fmt.Fprintf(&b, "// %s\n%d: {%s},\n", name, id, strings.Join(fields, ", "))
	}
	b.WriteString("}\n")
	return format.Source([]byte(b.String()))
}

// checkSkillTable checks skilltable.go against the datapack's classes and
// skills, or rewrites it with -update-skill-table.
func checkSkillTable(t *testing.T, classes map[int32]datapack.Class, skills map[datapack.SkillRef]datapack.Skill) {
	t.Helper()
	want, err := renderSkillTable(castSkills(shippedKits), classes, skills)
	if err != nil {
		t.Fatal(err)
	}
	if *updateSkillTable {
		if err := os.WriteFile(skillTableFile, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.ReadFile(skillTableFile); err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s is not the skill table of the datapack (err %v): run with -update-skill-table", skillTableFile, err)
	}
}

// TestSkillTableEntries checks what an entry added by hand must hold at
// least, without the datapack: a target, a granted class, and one of the two
// charge gates at most.
func TestSkillTableEntries(t *testing.T) {
	for id, e := range SkillTable {
		if e.Target == "" || len(e.Granted) == 0 || e.ChargeToMax && e.Charges != 0 {
			t.Errorf("skill %d: incomplete or contradictory entry %+v", id, e)
		}
	}
}

// TestSkillTableGenerator checks the generator on a fixture: it takes every
// cast of a kit, one entry per skill with the levels' gates and each class's
// first granted level, and fails rather than pick between two levels.
func TestSkillTableGenerator(t *testing.T) {
	kits := []map[int32]ClassKit{{1: {
		Rotation: []Step{{Skill: 1}}, PvP: []Step{{Skill: 2}, {Skill: 1}},
		Toggles: []Toggle{{Skill: 3}}, Buffs: []Buff{{Skill: 4}}, Heals: []Heal{{Skill: 5}},
		Summons: []int32{6}, ServitorHeal: 7, ServitorBuffs: []int32{8},
		Corpse: CorpseKit{Summons: []int32{9}, Drain: 10, Burst: 11},
		Flee:   12, Relax: 13, Sweep: 14,
		Skills: []int32{99},
	}}}
	if got, want := castSkills(kits), []int32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14}; !slices.Equal(got, want) {
		t.Errorf("casts %v, want %v", got, want)
	}

	classes := map[int32]datapack.Class{
		0: {Skills: []datapack.SkillGrant{{ID: 1, Level: 2, MinLevel: 10}, {ID: 1, Level: 1, MinLevel: 5}}},
		1: {Skills: []datapack.SkillGrant{{ID: 2, Level: 1, MinLevel: 20}}},
	}
	charging := func(max int) datapack.Skill {
		return datapack.Skill{Name: "Focus", Target: "SELF", Charges: datapack.ChargeCond{Min: max, Not: true}}
	}
	strike := datapack.Skill{Name: "Strike", Target: "ONE", WeaponsAllowed: []string{"SWORD", "BLUNT"}, Charges: datapack.ChargeCond{Min: 3}}
	skills := map[datapack.SkillRef]datapack.Skill{
		{ID: 1, Level: 1}: charging(1),
		{ID: 1, Level: 2}: charging(2),
		{ID: 2, Level: 1}: strike,
	}
	got, err := renderSkillTable([]int32{1, 2}, classes, skills)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\t// Focus\n\t1: {Target: \"SELF\", ChargeToMax: true, Granted: map[int32]int32{0: 5}},\n",
		"\t// Strike\n\t2: {Target: \"ONE\", Weapons: []string{\"BLUNT\", \"SWORD\"}, Charges: 3, Granted: map[int32]int32{1: 20}},\n",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("no entry %q in\n%s", want, got)
		}
	}

	for _, tc := range []struct {
		name string
		id   int32
		set  func(map[datapack.SkillRef]datapack.Skill)
		want string
	}{
		{"granted to no class", 3, func(map[datapack.SkillRef]datapack.Skill) {}, "no class is granted it"},
		{"no template", 1, func(s map[datapack.SkillRef]datapack.Skill) { delete(s, datapack.SkillRef{ID: 1, Level: 2}) }, "no template"},
		{"levels disagree", 1, func(s map[datapack.SkillRef]datapack.Skill) { s[datapack.SkillRef{ID: 1, Level: 2}] = strike }, "disagree"},
	} {
		s := maps.Clone(skills)
		tc.set(s)
		if _, err := renderSkillTable([]int32{tc.id}, classes, s); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want %q", tc.name, err, tc.want)
		}
	}
}
