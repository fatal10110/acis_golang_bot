package botclient

import (
	"log/slog"
	"maps"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The gear sets' seam (spec_gear_sets_test.go): game data the external
// package cannot build, the armor sets and the recorded wardrobes of the
// gear tests, indexed the way the gear errand reads them. The gear specs'
// own seam (export_gear_test.go) has no set.

// GearSetsTravel is game data of the set tests: the armor and sets of
// setTemplates and setDefs (set S, a chest, legs, head and a shield; the full
// armor set F), the light armor a human fighter wears with a shield. It has
// no merchant: the gear errand wears what the bot carries.
func GearSetsTravel() *TravelMap {
	gear, shopGear := indexGear(setTemplates, nil)
	sets, pieces := indexSets(setDefs, gear)
	return &TravelMap{gear: gear, shopGear: shopGear, sets: sets, setPieces: pieces}
}

// GearLoopTravel is game data of the recorded wardrobes of #944 (loopTemplates,
// loopSets): the Mithril and Brigandine heavy sets, the Devotion and Knowledge
// robes, with no merchant.
func GearLoopTravel() *TravelMap {
	gear, shopGear := indexGear(loopTemplates, nil)
	sets, pieces := indexSets(loopSets, gear)
	return &TravelMap{gear: gear, shopGear: shopGear, sets: sets, setPieces: pieces, setSkills: indexSetSkills(loopSets)}
}

// GearLog has the brain of cfg log to h: the gear specs read the records of
// the gear errand (a take-off held, #944) from it.
func GearLog(cfg *BrainConfig, h slog.Handler) { cfg.log = slog.New(h) }

// The model seams read the character model (charmodel) over class templates,
// skills and the reference monster of the model tests (modelItems, modelClasses,
// modelSkills, modelTarget): the gear valued by what it does to the build. The
// template ids they name are the fixtures', written out in the specs.

// GearOtherArmorTravel is game data of the OtherArmor tests (#984) for a
// level 40 Gladiator or Paladin in its Damage role: the model tests' light
// pair, and a heavy pair of P. Def top and bottom (chest and legs), the
// classes of the model tests with the Gladiator and the Paladin as human
// fighters, and Heavy Armor Mastery (+20 P. Def in heavy armor). It has no
// merchant.
func GearOtherArmorTravel(top, bottom float64) *TravelMap {
	tmpl := maps.Clone(modelItems)
	tmpl[heavyTop] = datapack.Item{ID: heavyTop, Type: "Armor", BodyPart: "chest", Kind: "HEAVY", Price: 3000, Stats: datapack.Stats{PDef: top}}
	tmpl[heavyBottom] = datapack.Item{ID: heavyBottom, Type: "Armor", BodyPart: "legs", Kind: "HEAVY", Price: 2000, Stats: datapack.Stats{PDef: bottom}}
	gear, shopGear := indexGear(tmpl, nil)
	sets, pieces := indexSets(modelSets, gear)
	classes := maps.Clone(modelClasses)
	classes[classGladiator] = modelClass(classGladiator, 1, 0, 40, 43, 30, 21, 11, 25, 4, 80, 500)
	classes[classPaladin] = modelClass(classPaladin, 4, 0, 40, 43, 30, 21, 11, 25, 4, 80, 500)
	skills := maps.Clone(modelSkills)
	skills[datapack.SkillRef{ID: skillHeavyMasteryGL, Level: 1}] = datapack.Skill{OperateType: "PASSIVE", Funcs: []datapack.StatFunc{
		{Op: "add", Stat: "pDef", Value: otherArmorMasteryDef, Using: []string{"HEAVY"}},
	}}
	return &TravelMap{
		gear: gear, shopGear: shopGear, sets: sets, setPieces: pieces, classes: classes, skills: skills, setSkills: indexSetSkills(modelSets),
		refMobs: map[int]charmodel.Profile{20: modelTarget},
	}
}

// GearSpotSetsTravel is game data of the spot set tests for a level 20 human
// fighter in its Damage role: the model tests' armor and classes, the STR and
// evasion sets with their set skills, and the reference monster of level 20.
// It has no merchant.
func GearSpotSetsTravel() *TravelMap {
	tmpl := maps.Clone(modelItems)
	for _, p := range []struct {
		id   int32
		part string
		pDef float64
	}{{strChest, "chest", 40}, {strLegs, "legs", 25}, {evaChest, "chest", 40}, {evaLegs, "legs", 25}, {plainChest, "chest", 44}, {heavyChest, "chest", 80}} {
		tmpl[p.id] = datapack.Item{ID: p.id, Type: "Armor", BodyPart: p.part, Kind: "LIGHT", Price: 2000, Stats: datapack.Stats{PDef: p.pDef}}
	}
	sets := maps.Clone(modelSets)
	sets[strChest] = datapack.ArmorSet{Name: "STR Set", Chest: strChest, Legs: strLegs, SkillID: skillStrSet}
	sets[evaChest] = datapack.ArmorSet{Name: "Evasion Set", Chest: evaChest, Legs: evaLegs, SkillID: skillEvaSet}
	gear, shopGear := indexGear(tmpl, nil)
	setIndex, pieces := indexSets(sets, gear)
	skills := maps.Clone(modelSkills)
	skills[datapack.SkillRef{ID: skillStrSet, Level: 1}] = datapack.Skill{OperateType: "PASSIVE", Funcs: []datapack.StatFunc{
		{Op: "add", Stat: "STR", Value: 4}, {Op: "sub", Stat: "CON", Value: 1},
	}}
	skills[datapack.SkillRef{ID: skillEvaSet, Level: 1}] = datapack.Skill{OperateType: "PASSIVE", Funcs: []datapack.StatFunc{
		{Op: "add", Stat: "rEvas", Value: 4}, {Op: "add", Stat: "maxHp", Value: 80},
	}}
	return &TravelMap{
		gear: gear, shopGear: shopGear, sets: setIndex, setPieces: pieces, setSkills: indexSetSkills(sets), classes: modelClasses, skills: skills,
		refMobs: map[int]charmodel.Profile{20: modelTarget},
	}
}
