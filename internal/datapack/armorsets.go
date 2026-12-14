package datapack

import (
	"fmt"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/armorset"
)

// ArmorSet is one armor set (armorSets.xml <armorset>): the pieces whose
// wearing together grants the set skill. A piece of 0 is none: the set
// names no piece for that slot, and any piece there keeps it complete
// (model/armorset ContainsAll). A set with no legs is a full armor chest
// and the pieces it names. Chest keys the set: the server finds a worn set
// by its chest.
//
// SkillID is the skill a complete set grants. A set skill has one level:
// what the set grants is the stat functions of
// Skills[SkillRef{SkillID, 1}].Funcs, as for the shield and enchant skills.
// ShieldSkillID is the skill a complete set grants with Shield worn too, 0
// for a set without one, and Enchant6Skill the one it grants with every
// piece it names at +6 or more, 0 for none.
type ArmorSet = armorset.Set

// LoadArmorSets reads armorSets.xml at path with the server's loader: every
// set by its chest template id, a later set of the same chest replacing the
// earlier one. A set that does not build fails the load. A piece no item
// file holds is kept: the set simply never completes.
func LoadArmorSets(path string, opts ...sharedxml.Option) (map[int32]ArmorSet, error) {
	table, err := sharedxml.LoadArmorSets(path, opts...)
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	out := make(map[int32]ArmorSet, table.Len())
	for _, s := range table.InTableOrder() {
		out[s.Chest] = s
	}
	return out, nil
}
