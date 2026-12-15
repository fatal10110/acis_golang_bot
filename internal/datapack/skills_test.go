package datapack

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// TestLoadSkills checks the Skill derived from each definition of the
// fixtures.
func TestLoadSkills(t *testing.T) {
	dp, err := Load(filepath.Join("testdata", "xml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	haste := func(order, speed float64) []Effect {
		return []Effect{{
			Name: "Buff", StackType: "attack_time_down", StackOrder: order, Time: 1200, Count: 1,
			Funcs: []StatFunc{{Op: "mul", Stat: "pAtkSpd", Value: speed}},
		}}
	}
	hot := func(order, val float64) []Effect {
		return []Effect{{Name: "HealOverTime", StackType: "hp_recover", StackOrder: order, Time: 2, Count: 7, Value: val}}
	}
	magicHaste := func(order, speed float64) []Effect {
		return []Effect{{
			Name: "Buff", StackType: "casting_time_down", StackOrder: order, Time: 1200, Count: 1,
			Funcs: []StatFunc{{Op: "mul", Stat: "mAtkSpd", Value: speed}},
		}}
	}
	// The stack order of 1086 and 2169 and the cast range of 4110 differ
	// by level (#stackOrder, #castRange); 1086's enchanted levels are left
	// out; 4327 keeps its last declaration.
	buff := func(name, target string, effects []Effect) Skill {
		return Skill{Name: name, Type: "BUFF", OperateType: "ACTIVE", Target: target, Effects: effects}
	}
	want := map[SkillRef]Skill{
		{ID: 1177, Level: 1}: {Name: "Wind Strike", Type: "MDAM", OperateType: "ACTIVE", Target: "ONE", CastRange: 600},
		{ID: 4110, Level: 1}: {Name: "Breath Attack", Type: "PDAM", OperateType: "ACTIVE", Target: "ONE", CastRange: 500},
		{ID: 4110, Level: 2}: {Name: "Breath Attack", Type: "PDAM", OperateType: "ACTIVE", Target: "ONE", CastRange: 1000},
		{ID: 2013, Level: 1}: {Name: "Scroll of Escape", Type: "TELEPORT", OperateType: "ACTIVE", Target: "SELF"},
		{ID: 4327, Level: 1}: buff("Haste for Beginners", "SELF", []Effect{{
			Name: "Buff", StackType: "attack_time_down", StackOrder: 2, Time: 3600, Count: 1,
			Funcs: []StatFunc{{Op: "mul", Stat: "pAtkSpd", Value: 1.15}},
		}}),
	}
	for level, v := range []struct{ order, speed float64 }{{1, 1.15}, {2, 1.33}} {
		sk := buff("Haste", "ONE", haste(v.order, v.speed))
		sk.CastRange = 400
		want[SkillRef{ID: 1086, Level: int32(level + 1)}] = sk
	}
	potion := func(name string, effects []Effect) Skill {
		sk := buff(name, "SELF", effects)
		sk.Potion = true
		return sk
	}
	want[SkillRef{ID: 2002, Level: 1}] = potion("Healing Drug", []Effect{{Name: "HealOverTime", StackType: "hp_recover", StackOrder: 1.5, Time: 5, Count: 4, Value: 1.5}})
	want[SkillRef{ID: 2012, Level: 1}] = potion("Potion of Alacrity", haste(1, 1.15))
	want[SkillRef{ID: 2031, Level: 1}] = potion("Lesser Healing Potion", hot(1, 16))
	want[SkillRef{ID: 2032, Level: 1}] = potion("Healing potion", hot(2, 48))
	want[SkillRef{ID: 2037, Level: 1}] = potion("Greater Healing Potion", hot(3, 100))
	want[SkillRef{ID: 2169, Level: 1}] = potion("Magic Haste Potion", magicHaste(2, 1.23))
	want[SkillRef{ID: 2169, Level: 2}] = potion("Magic Haste Potion", magicHaste(3, 1.3))
	// Combat fields, charges and stat functions: maxCharges, the
	// <not><player Charges> of 50 and the val of 142 differ by level
	// (#maxCharges, #rEvas); 256's
	// effect count is hex and its <add> inside the effect is the effect's.
	focused := func(max int) Skill {
		return Skill{
			Name: "Focused Force", Type: "BUFF", OperateType: "ACTIVE", Target: "SELF", WeaponsAllowed: []string{"DUALFIST"},
			HitTime: 900 * time.Millisecond, ReuseDelay: time.Second, MPConsume: 5,
			StaticHitTime: true, StaticReuse: true,
			NumCharges: 1, MaxCharges: max, Charges: ChargeCond{Min: max, Not: true},
		}
	}
	hurricane := func(mp, initMP int, power float64, cool time.Duration) Skill {
		return Skill{
			Name: "Hurricane Assault", Type: "CHARGEDAM", OperateType: "ACTIVE", Target: "ONE", WeaponsAllowed: []string{"DUALFIST"},
			CastRange: 40, HitTime: 1360 * time.Millisecond, CoolTime: cool, ReuseDelay: 17 * time.Second, MPConsume: mp, MPInitialConsume: initMP, Power: power,
			BaseCritRate: 15, NumCharges: 2, Charges: ChargeCond{Min: 2},
		}
	}
	passive := func(name string, funcs ...StatFunc) Skill {
		return Skill{Name: name, Type: "BUFF", OperateType: "PASSIVE", Target: "SELF", Funcs: funcs}
	}
	pDef := func(v float64) StatFunc { return StatFunc{Op: "add", Stat: "pDef", Value: v} }
	rEvas := func(v float64) StatFunc {
		return StatFunc{Op: "add", Stat: "rEvas", Value: v, Using: []string{"LIGHT", "HEAVY"}}
	}
	want[SkillRef{ID: 50, Level: 1}] = focused(1)
	want[SkillRef{ID: 50, Level: 2}] = focused(2)
	want[SkillRef{ID: 142, Level: 1}] = passive("Armor Mastery", pDef(9), rEvas(0))
	want[SkillRef{ID: 142, Level: 2}] = passive("Armor Mastery", pDef(11), rEvas(3))
	want[SkillRef{ID: 163, Level: 1}] = passive("Spellcraft", StatFunc{Op: "mul", Stat: "mAtkSpd", Value: 0.5, Using: []string{"MAGIC"}, NotUsing: true})
	want[SkillRef{ID: 256, Level: 1}] = Skill{
		Name: "Accuracy", Type: "CONT", OperateType: "TOGGLE", Target: "SELF", MPConsume: 1,
		Effects: []Effect{{
			Name: "ManaDamOverTime", StackType: "none", Time: 5, Count: 0x7fffffff, Value: 4.8,
			Funcs: []StatFunc{{Op: "add", Stat: "accCombat", Value: 3}},
		}},
	}
	want[SkillRef{ID: 284, Level: 1}] = hurricane(49, 12, 501, 600*time.Millisecond)
	want[SkillRef{ID: 284, Level: 2}] = hurricane(50, 13, 535, 660*time.Millisecond)
	want[SkillRef{ID: 290, Level: 1}] = passive("Final Frenzy", StatFunc{Op: "add", Stat: "pAtk", Value: 2, OtherCond: true})
	want[SkillRef{ID: 3502, Level: 1}] = passive("Mithril Heavy Armor Set", StatFunc{Op: "addMul", Stat: "poisonVuln", Value: 20})
	// None of these sets a landing or cure field: each reads its default.
	// The damage skills are offensive by their type, and only a PDAM or
	// BLOW skill has a critical rate of 0 when it sets none.
	for ref, sk := range want {
		sk.ID = ref.ID
		sk.Radius, sk.AbnormalLevel, sk.EffectAbnormalLevel, sk.NegateLevel = 80, -1, -1, -1
		sk.Offensive = sk.Type == "CHARGEDAM" || sk.Type == "MDAM" || sk.Type == "PDAM"
		if sk.BaseCritRate == 0 && sk.Type != "PDAM" {
			sk.BaseCritRate = -1
		}
		for i := range sk.Effects {
			sk.Effects[i].EffectPower = -1
		}
		want[ref] = sk
	}
	if !reflect.DeepEqual(dp.Skills, want) {
		t.Errorf("Skills = %+v, want %+v", dp.Skills, want)
	}
}
