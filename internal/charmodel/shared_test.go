package charmodel

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestModelSharedInputs checks what the adapters to the shared pipeline
// leave out rather than let it refuse the whole character, and what the
// pipeline does otherwise than the bot's copy of it did. The base is a level
// 20 human fighter: STR 40 1.2, level factor 1.09, P.Atk 4*1.2*1.09 =
// 5.232, P.Def 80*1.09 = 87.2.
func TestModelSharedInputs(t *testing.T) {
	sword := datapack.Item{ID: 1, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Stats: datapack.Stats{PAtk: 100}}
	other := datapack.Item{ID: 2, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Stats: datapack.Stats{PAtk: 500}}
	petArmor := datapack.Item{ID: 3, Type: "Armor", BodyPart: "wolf", Stats: datapack.Stats{PDef: 50}}
	formal := datapack.Item{ID: 4, Type: "Armor", BodyPart: "alldress"}
	ring := datapack.Item{ID: 5, Type: "Armor", BodyPart: "rfinger;lfinger", Stats: datapack.Stats{MDef: 5}}
	tests := []struct {
		name       string
		worn       []datapack.Item
		funcs      []datapack.StatFunc
		pAtk, pDef float64
		mDef       float64
	}{
		{name: "naked", pAtk: 5, pDef: 87, mDef: 57},
		// M.Def 41*1.28*1.09 = 57.2 at MEN 25. 100*1.2*1.09 = 130.8; the
		// second weapon's position is taken.
		{name: "two weapons", worn: []datapack.Item{sword, other}, pAtk: 130, pDef: 87, mDef: 57},
		{name: "a pet's armor", worn: []datapack.Item{petArmor}, pAtk: 5, pDef: 87, mDef: 57},
		// It sits in the chest position, which takes 31: (80-31)*1.09.
		{name: "formal wear", worn: []datapack.Item{formal}, pAtk: 5, pDef: 53, mDef: 57},
		// Two fingers: two rings add 10 and take 10, the third is left
		// out, so M.Def stays.
		{name: "three rings", worn: []datapack.Item{ring, ring, ring}, pAtk: 5, pDef: 87, mDef: 57},
		{name: "functions the pipeline cannot build", funcs: []datapack.StatFunc{
			{Op: "add", Stat: "noSuchStat", Value: 100},
			{Op: "noSuchOp", Stat: "pAtk", Value: 100},
			{Op: "enchant", Stat: "pAtk"},
		}, pAtk: 5, pDef: 87, mDef: 57},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Model(Build{Class: humanFighter, Level: 20, Worn: tt.worn, Funcs: tt.funcs})
			if got.PAtk != tt.pAtk || got.PDef != tt.pDef || got.MDef != tt.mDef {
				t.Errorf("PAtk, PDef, MDef = %v %v %v, want %v %v %v", got.PAtk, got.PDef, got.MDef, tt.pAtk, tt.pDef, tt.mDef)
			}
		})
	}
}

// TestCalibratedWholeStats checks that the fight model hands the shared
// formulas a calibrated stat rounded to the whole number the server holds:
// an evasion off by the ratio's rounding reads as itself.
func TestCalibratedWholeStats(t *testing.T) {
	if got, want := HitRate(80, 69.99999999999999), HitRate(80, 70); got != want {
		t.Errorf("HitRate(80, 70-) = %v, want %v", got, want)
	}
	if got := HitRate(80.4, 70); got != 980 {
		// 90+2*10 = 110 percent, held to 98.
		t.Errorf("HitRate(80.4, 70) = %v, want 980", got)
	}
	a := Attack{Magic: true, HitTime: 4000e6}
	if got, want := castTime(Profile{MAtkSpd: 399.99999999999994}, a), castTime(Profile{MAtkSpd: 400}, a); got != want {
		t.Errorf("cast time at 400- = %v, want %v", got, want)
	}
}
