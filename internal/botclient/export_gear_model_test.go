package botclient

import (
	"maps"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The seam of the specs of the gear the character model values
// (spec_gear_model_test.go): game data with the class templates, skills and
// reference monster of the model tests (modelItems, modelClasses,
// modelSkills, modelTarget), so a bot's gear is scored by what it does to its
// build, not by the StatWeights alone.

// The classes, armor and skills of the model tests, as the specs name them.
const (
	GearModelDarkMystic = classDarkMystic
	GearModelOrcMystic  = classOrcMystic

	GearModelRobeTop     = robeTop
	GearModelRobeBottom  = robeBottom
	GearModelLightTop    = lightTop
	GearModelLightBottom = lightBottom

	// The robe pairs of the specs' own sets: the STR pair's ids are the
	// lower, so a tie of the two goes to it, and its skill adds nothing a
	// mystic uses; the INT pair's adds a nuke's stat.
	GearModelStrChest = 92101
	GearModelStrLegs  = 92102
	GearModelIntChest = 92111
	GearModelIntLegs  = 92112

	GearModelSpellcraft = skillSpellcraft
	GearModelLightMast  = skillLightArmorMastery
	GearModelWindStrike = skillWindStrike
)

// The skills of the specs' own sets (gmSetSkills).
const (
	gmStrSetSkill int32 = 92190
	gmIntSetSkill int32 = 92191
)

// GearModelTravel is game data the model values gear by: the robe, light,
// Demon and Doom Robe armor and the two sets, the specs' own STR and INT
// robe sets, the classes of the model tests
// (the human, dark and orc mystics, the human fighter and knight), their
// skills, and the monster of level 20 every level is valued against. It
// has no merchant: the gear errand wears what the bot carries.
func GearModelTravel() *TravelMap {
	tmpl := maps.Clone(modelItems)
	for _, p := range []struct {
		id   int32
		part string
		pDef float64
	}{{GearModelStrChest, "chest", 50}, {GearModelStrLegs, "legs", 30}, {GearModelIntChest, "chest", 50}, {GearModelIntLegs, "legs", 30}} {
		tmpl[p.id] = datapack.Item{ID: p.id, Type: "Armor", BodyPart: p.part, Kind: "MAGIC", Price: 5000, Stats: datapack.Stats{PDef: p.pDef}}
	}
	defs := maps.Clone(modelSets)
	defs[GearModelStrChest] = datapack.ArmorSet{Name: "STR Robe", Chest: GearModelStrChest, Legs: GearModelStrLegs, SkillID: gmStrSetSkill}
	defs[GearModelIntChest] = datapack.ArmorSet{Name: "INT Robe", Chest: GearModelIntChest, Legs: GearModelIntLegs, SkillID: gmIntSetSkill}
	skills := maps.Clone(modelSkills)
	for id, stat := range map[int32]string{gmStrSetSkill: "STR", gmIntSetSkill: "INT"} {
		skills[datapack.SkillRef{ID: id, Level: 1}] = datapack.Skill{OperateType: "PASSIVE", Funcs: []datapack.StatFunc{{Op: "add", Stat: stat, Value: 4}}}
	}
	gear, shopGear := indexGear(tmpl, nil)
	sets, pieces := indexSets(defs, gear)
	return &TravelMap{
		gear: gear, shopGear: shopGear, sets: sets, setPieces: pieces, classes: modelClasses, skills: skills,
		setSkills: indexSetSkills(defs), refMobs: map[int]charmodel.Profile{20: modelTarget},
	}
}

// GearModelVitals are the maximum HP and MP the class templates of the model
// tests give a bot of class at level, which a bot's own report must agree with
// for the model's calibration to leave its values alone.
func GearModelVitals(class, level int32) (hp, mp int32) {
	c := modelClasses[class]
	return int32(c.HPTable[level-1]), int32(c.MPTable[level-1])
}

// GearModelOff takes the class templates off m: the model cannot value the
// bot's gear then, and every score is the StatWeights score alone.
func GearModelOff(m *TravelMap) *TravelMap {
	m.classes = nil
	return m
}

// The ledger specs' cast (ledger_sources.go): the arrows of the D bow, the
// plain enchant scrolls of the D weapon and armor, and what makes them.
const (
	GearLedgerBow       = strengthenedBow
	GearLedgerBoneArrow = boneArrow
	GearLedgerScrollW   = scrollWD
	GearLedgerBlessedW  = blessedScrollWD
	GearLedgerScrollA   = scrollAD
	GearLedgerSwordD    = artisansSword
	GearLedgerMailD     = salamanderMail
)

// GearLedgerSources is how the items of the ledger specs come: sold by a
// spawned NPC, and, as the game data has them, crafted (the arrows) or
// dropped (the arrows and the D scrolls). The D armor scroll is sold by an
// NPC unless ArmorScrollDropped makes it a drop.
type GearLedgerSources struct {
	ArrowsSold, ArrowsCrafted, ArrowsDropped bool
	WeaponScrollSold                         bool
	ArmorScrollDropped                       bool
}

// GearLedgerTravel is game data with the D weapons, the armor, the bows and
// the arrows of the gear tests, the prices of the arrows and the D scrolls,
// and the sources src names. It has no merchant: the bot only publishes what
// it lacks.
func GearLedgerTravel(src GearLedgerSources) *TravelMap {
	gear, shopGear := indexGear(arrowTemplates, nil)
	m := &TravelMap{
		gear: gear, shopGear: shopGear, arrows: indexArrows(arrowTemplates),
		prices:      map[int32]int32{boneArrow: 3, woodenArrow: 2, scrollWD: 50000, scrollAD: 6000},
		spawnedSold: map[int32]bool{boneArrow: src.ArrowsSold, woodenArrow: true, scrollWD: src.WeaponScrollSold, scrollAD: !src.ArmorScrollDropped},
		drops:       map[int32][]ItemDrop{},
	}
	if src.ArrowsCrafted {
		m.recipes = map[int32]datapack.Recipe{srcArrowRecipe: {
			ID: srcArrowRecipe, ScrollID: srcArrowScroll, Level: 1, SuccessRate: 100, Dwarven: true,
			Product: datapack.Ingredient{ItemID: boneArrow, Count: 500},
		}}
	}
	if src.ArrowsDropped {
		m.drops[srcNPC] = append(m.drops[srcNPC], ItemDrop{item: boneArrow, each: 0.3})
	}
	m.drops[srcNPC] = append(m.drops[srcNPC], ItemDrop{item: scrollWD, each: 0.001})
	if src.ArmorScrollDropped {
		m.drops[srcNPC] = append(m.drops[srcNPC], ItemDrop{item: scrollAD, each: 0.001})
	}
	return m
}

// The dye specs' seam of the model: the first-profession symbols of
// hennas.xml with the class lists of the model tests (modelHennas), valued by
// the model.

// DyeModelTravel is GearModelTravel with one Symbol Maker spawned at maker,
// the symbols 1 to 12, 16 and 20 of hennas.xml and every dye sold at 100
// adena, so a bot with no persona table draws the symbols the model values.
func DyeModelTravel(maker Point) *TravelMap {
	m := GearModelTravel()
	m.spawns = map[int32][]Point{makerNPC: {maker}}
	m.setHennas(modelHennas)
	m.cheapest = make(map[int32]int32)
	for _, h := range modelHennas {
		m.cheapest[h.DyeID] = 100
	}
	return m
}

// DyeModelSymbols are the ids of the symbols DyeModelTravel holds, sorted.
func DyeModelSymbols() []int32 {
	var ids []int32
	for id := range modelHennas {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// DyeModelSymbol is the dye of symbol id and its draw price.
func DyeModelSymbol(id int32) (dye, price int32) {
	h := modelHennas[id]
	return h.DyeID, int32(h.DrawPrice)
}

// AddDyes puts the symbols of the dye tests (testHennas) on m, so the dyes
// of a symbol the bot draws are kept out of its junk.
func AddDyes(m *TravelMap) { m.setHennas(testHennas()) }

// DyePrice is what the merchant of the dye tests sells a dye of the table
// for (buyLists.xml).
const DyePrice = dyePrice
