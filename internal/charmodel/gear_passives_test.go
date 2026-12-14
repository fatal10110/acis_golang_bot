package charmodel

import (
	"math"
	"os"
	"testing"

	modelskill "github.com/fatal10110/acis_golang/shared/model/skill"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// gradedKit is a D sword and a D chest and head armor.
var gradedKit = []datapack.Item{
	{ID: 1, Type: "Weapon", Kind: "SWORD", BodyPart: "rhand", Grade: 1, Enchants: []string{"pAtk", "mAtk"}, Stats: datapack.Stats{PAtk: 100, MAtk: 50, PAtkSpd: 379, RCrit: 8}},
	{ID: 2, Type: "Armor", Kind: "HEAVY", BodyPart: "chest", Grade: 1, Enchants: []string{"pDef"}, Stats: datapack.Stats{PDef: 100}},
	{ID: 3, Type: "Armor", Kind: "HEAVY", BodyPart: "head", Grade: 1, Enchants: []string{"pDef"}, Stats: datapack.Stats{PDef: 30}},
}

// Gear above the Expertise level costs what the server's grade penalty
// takes: 20 accuracy for the weapon, and for each armor piece 2 evasion and
// 0.84 of the cast and run speed.
func TestModelGradePenalty(t *testing.T) {
	b := Build{Class: humanFighter, Level: 30, Worn: gradedKit, Expertise: 1}
	worn := Model(b)
	b.Expertise = 0
	over := Model(b)
	if got, want := over.Accuracy, worn.Accuracy-20; got != want {
		t.Errorf("accuracy over grade = %v, want %v", got, want)
	}
	if got, want := over.Evasion, worn.Evasion-4; got != want {
		t.Errorf("evasion over grade = %v, want %v", got, want)
	}
	if got, want := over.MAtkSpd, worn.MAtkSpd*0.84*0.84; math.Abs(got-want) > 2 {
		t.Errorf("cast speed over grade = %v, want about %v", got, want)
	}
	if got, want := over.RunSpeed, worn.RunSpeed*0.84*0.84; math.Abs(got-want) > 1 {
		t.Errorf("run speed over grade = %v, want about %v", got, want)
	}
}

// A worn item's enchant level adds its gain to the item's stat, before the
// stat is finalized: the same as an item with that much more of it.
func TestModelEnchant(t *testing.T) {
	stronger := append([]datapack.Item(nil), gradedKit...)
	stronger[0].Stats.PAtk += 2*3 + 4*2 // D sword +5: P. Atk
	stronger[0].Stats.MAtk += 2*3 + 4*2 // and M. Atk
	stronger[1].Stats.PDef += 3 + 3*1   // armor +4: P. Def
	got := Model(Build{Class: humanFighter, Level: 30, Worn: gradedKit, Expertise: 1, Enchant: []int{5, 4}})
	want := Model(Build{Class: humanFighter, Level: 30, Worn: stronger, Expertise: 1})
	if got != want {
		t.Errorf("enchanted profile = %+v, want %+v", got, want)
	}
}

// statPassive is a passive skill of one stat function.
func statPassive(id modelskill.ID, op modelskill.FuncOp, stat string, v float64) *modelskill.Definition {
	return &modelskill.Definition{ID: id, Level: 1, Activation: modelskill.ActivationPassive, Funcs: []modelskill.FuncTemplate{{Op: op, Stat: stat, Value: v}}}
}

// A monster's and a servitor's finals take their template's passives.
func TestTemplatePassives(t *testing.T) {
	n := datapack.NPC{Level: 20, Combat: datapack.Combat{HP: 500, PAtk: 50, PDef: 100, MDef: 80, AtkSpd: 253, Crit: 4, STR: 40, CON: 43, DEX: 30, INT: 21, WIT: 20, MEN: 20}}
	p := n
	p.Combat.Passives = []*modelskill.Definition{
		statPassive(4408, modelskill.FuncMul, "maxHp", 2),
		statPassive(4412, modelskill.FuncMul, "pDef", 1.5),
	}
	for name, finals := range map[string]func(datapack.NPC) Profile{"monster": Monster, "servitor": servitorTemplate} {
		bare, got := finals(n), finals(p)
		if math.Abs(got.MaxHP-2*bare.MaxHP) > 1 || math.Abs(got.PDef-1.5*bare.PDef) > 1 || got.PAtk != bare.PAtk {
			t.Errorf("%s with passives = HP %v P.Def %v P.Atk %v, bare HP %v P.Def %v P.Atk %v",
				name, got.MaxHP, got.PDef, got.PAtk, bare.MaxHP, bare.PDef, bare.PAtk)
		}
	}
}

// The pipeline builds every shipped template's passives, and none of them
// asks a condition the model leaves out.
func TestShippedTemplatePassives(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := datapack.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	with := 0
	for id, n := range dp.NPCs {
		if len(n.Combat.Passives) > 0 {
			with++
		}
		if _, skipped, err := monster(n); err != nil || skipped != 0 {
			t.Errorf("monster finals of %d: %d skipped, %v", id, skipped, err)
		}
		if _, skipped, err := servitorFinals(n); err != nil || skipped != 0 {
			t.Errorf("servitor finals of %d: %d skipped, %v", id, skipped, err)
		}
	}
	if with == 0 {
		t.Error("no shipped template has a passive")
	}
}
