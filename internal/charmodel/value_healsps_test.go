package charmodel

import (
	"math"
	"testing"
	"time"

	modelskill "github.com/fatal10110/acis_golang/shared/model/skill"
)

// TestValueHealSps checks the healSps correction in a support's Value
// (#1022): a charged HEAL adds its entry's correction less half the M. Atk
// short of the entry's needed M. Atk, 0.41 of it under a plain spiritshot
// and all of it under a blessed one (formulas/heal.go HealAmount,
// model/skill/healsps.go HealSpsTable.Calculate); an uncharged HEAL and a
// HEAL_STATIC add nothing.
func TestValueHealSps(t *testing.T) {
	monster := Profile{MaxHP: 900, PDef: 77, MDef: 91, PAtk: 77, PAtkSpd: 250}
	// 20 casts of 10 MP from 200, M. Atk 400: 100 s of casts uncharged, 70 s
	// charged, and 100 s of rest.
	healer := Profile{MaxHP: 1386, MaxMP: 200, PDef: 77, MAtk: 400, MAtkSpd: 333}
	heal := Role{Kind: Support, HealPower: 100, HealMP: 10, HealHitTime: 5 * time.Second, RestTime: 100 * time.Second, SurvivalFloor: 30 * time.Second, HealMAtk: true}
	with := func(r Role, s Shot, c SpsCorrection) Role {
		r.Attack.Shot, r.HealSps = s, c
		return r
	}
	static := heal
	static.HealMAtk = false
	// healSps.xml magic levels 35 (met), 74 (450 short) and a made-up entry
	// 200 short, which takes HP off.
	entry := func(correction float64, neededMAtk int) SpsCorrection {
		table, err := modelskill.NewHealSpsTable([]modelskill.HealSps{{SkillID: 1, SkillLevel: 1, Correction: correction, NeededMAtk: neededMAtk}})
		if err != nil {
			t.Fatal(err)
		}
		return SpsCorrection{Table: table, Skill: 1, Level: 1}
	}
	met, short, under := entry(103, 120), entry(281, 850), entry(42, 600)
	charged := func(each float64) float64 { return 20 * each * 60 / 170 }
	tests := []struct {
		name string
		role Role
		want float64
	}{
		{"uncharged adds nothing", with(heal, NoShot, met), 20 * (100 + math.Sqrt(400)) * 60 / 200},
		{"spiritshot adds 0.41", with(heal, Soulshot, met), charged(100 + 0.41*103 + math.Sqrt(800))},
		{"blessed spiritshot adds all", with(heal, BlessedSpiritshot, met), charged(100 + 103 + math.Sqrt(1600))},
		{"blessed spiritshot short of M. Atk", with(heal, BlessedSpiritshot, short), charged(100 + (281 - 450.0/2) + math.Sqrt(1600))},
		{"spiritshot short of M. Atk", with(heal, Soulshot, short), charged(100 + 0.41*(281-450.0/2) + math.Sqrt(800))},
		{"far short takes HP off", with(heal, Soulshot, under), charged(100 + 0.41*(42-200.0/2) + math.Sqrt(800))},
		{"no entry adds nothing", with(heal, BlessedSpiritshot, SpsCorrection{}), charged(100 + math.Sqrt(1600))},
		{"static heal adds nothing", with(static, BlessedSpiritshot, met), charged(100)},
	}
	for _, tt := range tests {
		if got := Value(healer, tt.role, monster); math.Abs(got-tt.want) > 1e-6 {
			t.Errorf("%s: Value = %v, want %v", tt.name, got, tt.want)
		}
	}
}
