package datapack

import (
	"fmt"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/actor/player"
)

// Class is what bots derive from a profession's shared template
// (player.Template) to plan a character with: its line, its base stats, its
// HP, MP and CP by level and the skills it may learn.
type Class struct {
	ID int32
	// Parent is the profession ID upgrades from, -1 for a base class.
	Parent int32
	// Race is the client race ordinal of the class's line (0 Human, 1 Elf,
	// 2 Dark Elf, 3 Orc, 4 Dwarf), as UserInfo sends it.
	Race int32
	// STR to MEN are the six base stats, at the server's defaults (40, 21,
	// 30, 20, 43, 20) where the template leaves one out.
	STR, CON, DEX, INT, WIT, MEN int
	// PAtk, PDef, MAtk and MDef are the naked base combat stats.
	PAtk, PDef, MAtk, MDef float64
	// RunSpeed is runSpd, 1 when absent.
	RunSpeed float64
	// HPTable, MPTable and CPTable are the base max HP, MP and CP by
	// character level: entry i is level i+1's.
	HPTable, MPTable, CPTable []float64
	// Skills is the skill tree: the class's own grants in file order, then
	// its parent's merged tree, as the server's NewTemplateTable merges it
	// (a profession keeps what its line learned before it).
	Skills []SkillGrant
}

// SkillGrant is one <skill> of a class's skill tree: level Level of skill
// ID, learnable from character level MinLevel for Cost SP.
type SkillGrant struct {
	ID              int32
	Level, MinLevel int
	Cost            int
}

// baseClassRaces is the race of each base class, which its whole line
// shares (the server's ClassRace, which its shared module does not hold).
var baseClassRaces = map[int32]int32{
	0: 0, 10: 0, 18: 1, 25: 1, 31: 2, 38: 2, 44: 3, 49: 3, 53: 4,
}

// ClassParent is the profession id upgrades from, -1 for a base class; ok
// is false for an id the server's profession table (player.ClassParent) does
// not hold.
func ClassParent(id int32) (parent int32, ok bool) {
	p, ok := player.ClassParent(int(id))
	return int32(p), ok
}

// BaseClass is the base class of profession id's line (id itself for a
// base class); ok is false for an id the profession table does not hold.
func BaseClass(id int32) (base int32, ok bool) {
	parent, ok := ClassParent(id)
	if !ok {
		return 0, false
	}
	for parent >= 0 {
		id = parent
		parent, _ = ClassParent(id)
	}
	return id, true
}

// ParentClass is the profession id upgrades from, -1 for a base class; ok
// is false for an id the profession table does not hold.
func ParentClass(id int32) (parent int32, ok bool) {
	return ClassParent(id)
}

// ClassRace is the race of profession id's line (0 Human, 1 Elf, 2 Dark
// Elf, 3 Orc, 4 Dwarf); ok is false for an id the profession table does not
// hold.
func ClassRace(id int32) (race int32, ok bool) {
	base, ok := BaseClass(id)
	if !ok {
		return 0, false
	}
	return baseClassRaces[base], true
}

// LoadClasses reads the class templates under dir with the server's loader
// (sharedxml.LoadPlayerTemplates, which merges each profession's skill tree
// with its line's) and derives a Class from each, keyed by class ID. As on
// the server, a file that is not well-formed is left out and reported to
// opts (sharedxml.OnProblem), and a template of an id 58 to 87, which the
// profession table does not hold, is tolerated: bots get no Class of it.
func LoadClasses(dir string, opts ...sharedxml.Option) (map[int32]Class, error) {
	table, err := sharedxml.LoadPlayerTemplates(dir, opts...)
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	classes := make(map[int32]Class, table.Len())
	for _, t := range table.All() {
		id := int32(t.ID)
		parent, ok := ClassParent(id)
		if !ok {
			continue
		}
		race, _ := ClassRace(id)
		c := Class{
			ID: id, Parent: parent, Race: race,
			STR: t.STR, CON: t.CON, DEX: t.DEX, INT: t.INT, WIT: t.WIT, MEN: t.MEN,
			PAtk: t.PAtk, PDef: t.PDef, MAtk: t.MAtk, MDef: t.MDef,
			RunSpeed: t.RunSpeed,
			HPTable:  t.HPTable, MPTable: t.MPTable, CPTable: t.CPTable,
		}
		for _, g := range t.Skills {
			c.Skills = append(c.Skills, SkillGrant{ID: int32(g.SkillID), Level: g.Level, MinLevel: g.MinLevel, Cost: g.Cost})
		}
		classes[id] = c
	}
	return classes, nil
}
