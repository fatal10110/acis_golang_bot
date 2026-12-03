package datapack

import (
	"errors"
	"fmt"
)

// HealSps is one healSps.xml entry (model/skill/healsps.go HealSps): the
// correction a heal charged with a spiritshot adds, for one skill level
// (SkillID and SkillLevel) or for a magic level (MagicLevel, 0 on a skill
// entry), and the M. Atk under which it shrinks (NeededMAtk).
type HealSps struct {
	SkillID, SkillLevel int32
	MagicLevel          int
	Correction          float64
	NeededMAtk          int
}

// HealSpsTable is the healSps.xml entries in file order.
type HealSpsTable []HealSps

type healSpsFile struct {
	Entries []attrsElement `xml:"healSps"`
}

// LoadHealSps reads healSps.xml at path: every entry in file order.
// correction and neededMatk are required; skillLevel is required with
// skillId, and an entry names skillId or magicLevel, as on the server
// (data/xml/single_misc.go LoadHealSps, model/skill NewHealSps).
func LoadHealSps(path string) (HealSpsTable, error) {
	var f healSpsFile
	if err := decodeFile(path, &f); err != nil {
		return nil, err
	}
	out := make(HealSpsTable, 0, len(f.Entries))
	for _, e := range f.Entries {
		h, err := buildHealSps(e)
		if err != nil {
			return nil, fmt.Errorf("datapack: %s: %w", path, err)
		}
		out = append(out, h)
	}
	return out, nil
}

// buildHealSps builds one <healSps> from its attributes.
func buildHealSps(e attrsElement) (HealSps, error) {
	a := foldAttrs(e.Attrs)
	h := HealSps{Correction: a.float("correction"), NeededMAtk: a.int("neededMatk")}
	_, hasSkill := a.vals["skillId"]
	_, hasMagic := a.vals["magicLevel"]
	if hasSkill {
		h.SkillID, h.SkillLevel = a.int32("skillId"), a.int32("skillLevel")
	}
	if hasMagic {
		h.MagicLevel = a.int("magicLevel")
	}
	if a.err != nil {
		return HealSps{}, a.err
	}
	if !hasSkill && !hasMagic {
		return HealSps{}, errors.New("healSps: need skillId/skillLevel or magicLevel")
	}
	return h, nil
}

// Entry is the entry the server corrects a heal cast of skill id at level
// with by (model/skill/healsps.go HealSpsTable.Calculate): the entry of that
// skill id and level, else, for a magicLevel above 0, the entry of the
// highest magic level not above magicLevel (the first of equal ones); false
// when none applies.
func (t HealSpsTable) Entry(id, level int32, magicLevel int) (HealSps, bool) {
	for _, e := range t {
		if e.SkillID == id && e.SkillLevel == level {
			return e, true
		}
	}
	if magicLevel <= 0 {
		return HealSps{}, false
	}
	var selected *HealSps
	for i := range t {
		e := &t[i]
		if e.MagicLevel > magicLevel {
			continue
		}
		if selected == nil || e.MagicLevel > selected.MagicLevel {
			selected = e
		}
	}
	if selected == nil {
		return HealSps{}, false
	}
	return *selected, true
}
