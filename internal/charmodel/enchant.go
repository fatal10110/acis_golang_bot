package charmodel

import (
	"slices"

	"github.com/fatal10110/acis_golang/shared/model/item"
	"github.com/fatal10110/acis_golang/shared/skill/modbuild"
	"github.com/fatal10110/acis_golang/shared/skill/modifier"
	"github.com/fatal10110/acis_golang/shared/skill/stat"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// EnchantGain is how much enchant level enchant adds to the stat named name
// (as the files spell it: pAtk, mAtk, pDef, mDef, ...) of it, by the server's
// enchant function (skill/modifier); 0 when none of its <enchant> entries
// names the stat. It is for a score that reads an item alone: the model wears
// the item at its level (Build.Enchant).
func EnchantGain(it datapack.Item, name string, enchant int) float64 {
	if enchant <= 0 || !slices.Contains(it.Enchants, name) {
		return 0
	}
	s, err := stat.ByName(name)
	if err != nil {
		return 0
	}
	t := &item.Template{ID: it.ID, Crystal: crystal(it)}
	if it.Type == "Weapon" {
		kind, _ := item.ParseWeaponType(it.Kind)
		t.Weapon = &item.WeaponDetail{Type: kind}
	}
	chain := modifier.NewCalculator[modbuild.Owner](nil)
	chain.AddMod(modifier.Mod[modbuild.Owner]{
		Stat: s, Op: modifier.OpEnchant,
		Owner: modbuild.OwnerItem(modbuild.ItemOwner{Inst: instanceAt(enchant), Tmpl: t}),
	})
	// An enchant function reads its item alone: no creature, target or skill.
	return chain.Calc(nil, 0, nil, nil)
}
