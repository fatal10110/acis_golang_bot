package botclient

import (
	"maps"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Made-up heavy pair and the fighter mastery of the other-armor tests
// (#984): Heavy Armor Mastery (231) adds P. Def only in heavy armor.
const (
	heavyTop             int32 = 92005 // HEAVY
	heavyBottom          int32 = 92006 // HEAVY
	skillHeavyMasteryGL  int32 = 231
	otherArmorMasteryDef       = 20
)

// newOtherArmorBrain is newModelBrain for a level 40 bot of class whose
// heavy pair has P. Def top and bottom, with the made-up Gladiator and
// Paladin templates (human fighter bases) and Heavy Armor Mastery in the
// travel map, knowing it when mastery is set; OtherArmor is on when other
// is.
func newOtherArmorBrain(t *testing.T, class int32, other, mastery bool, top, bottom float64, sold []int32, items ...Item) *Brain {
	t.Helper()
	var skills []KnownSkill
	if mastery {
		skills = append(skills, KnownSkill{ID: skillHeavyMasteryGL, Level: 1, Passive: true})
	}
	if class == classHumanMystic {
		skills = append(skills, KnownSkill{ID: skillSpellcraft, Level: 1, Passive: true})
	}
	b := newModelBrain(t, class, 40, RoleDamage, skills, sold, items...)
	b.persona.Gear.OtherArmor = other
	m := b.cfg.Travel
	tmpl := maps.Clone(modelItems)
	tmpl[heavyTop] = datapack.Item{ID: heavyTop, Type: "Armor", BodyPart: "chest", Kind: "HEAVY", Price: 3000, Stats: datapack.Stats{PDef: top}}
	tmpl[heavyBottom] = datapack.Item{ID: heavyBottom, Type: "Armor", BodyPart: "legs", Kind: "HEAVY", Price: 2000, Stats: datapack.Stats{PDef: bottom}}
	m.gear, m.shopGear = indexGear(tmpl, m.cheapest)
	m.sets, m.setPieces = indexSets(modelSets, m.gear)
	m.classes = maps.Clone(modelClasses)
	m.classes[classGladiator] = modelClass(classGladiator, 1, 0, 40, 43, 30, 21, 11, 25, 4, 80, 500)
	m.classes[classPaladin] = modelClass(classPaladin, 4, 0, 40, 43, 30, 21, 11, 25, 4, 80, 500)
	m.skills = maps.Clone(modelSkills)
	m.skills[datapack.SkillRef{ID: skillHeavyMasteryGL, Level: 1}] = datapack.Skill{OperateType: "PASSIVE", Funcs: []datapack.StatFunc{
		{Op: "add", Stat: "pDef", Value: otherArmorMasteryDef, Using: []string{"HEAVY"}},
	}}
	return b
}

// heavyPiece is heavy template id as item obj, worn when worn is set.
func heavyPiece(obj, id int32, worn bool) Item {
	return Item{ObjectID: obj, TemplateID: id, Count: 1, BodySlot: partChest, Equipped: worn}
}

// TestGearOtherArmorPair checks GearPolicy.OtherArmor (#984): a level 40
// Gladiator in a heavy pair takes the carried light pair (P. Def 40 and
// 25: 70.85 at level 40) only with the flag on and only when the model
// values that wardrobe higher, its Heavy Armor Mastery's +20 P. Def
// counted for the heavy pair alone (30 and 20 heavy: 54.5, 74.5 with
// it); with the flag off it always keeps heavy, and a shield class (the
// Paladin) keeps its kind. Worn the other way round, the comparison is
// the same one negated: a light pair is left for a heavy one only when
// the heavy wardrobe values higher, so the bot never swaps back. With the
// flag off a light pair worn stays worn too, unless its class's heavy pair
// values higher, as before the flag.
func TestGearOtherArmorPair(t *testing.T) {
	tests := []struct {
		name        string
		class       int32
		other       bool
		mastery     bool
		top, bottom float64
		lightWorn   bool
		want        bool
	}{
		{"flag off, weak heavy", classGladiator, false, true, 25, 15, false, false},
		{"weak heavy with the mastery", classGladiator, true, true, 25, 15, false, true},
		{"heavy with the mastery", classGladiator, true, true, 30, 20, false, false},
		{"heavy without the mastery", classGladiator, true, false, 30, 20, false, true},
		{"shield class", classPaladin, true, true, 25, 15, false, false},
		{"light worn, weak heavy carried", classGladiator, true, true, 25, 15, true, false},
		{"light worn, heavy carried", classGladiator, true, true, 30, 20, true, true},
		{"light worn, flag off, back to heavy", classGladiator, false, true, 30, 20, true, true},
		{"light worn, flag off, weak heavy", classGladiator, false, true, 25, 15, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			heavy := []Item{heavyPiece(301, heavyTop, !tt.lightWorn), heavyPiece(302, heavyBottom, !tt.lightWorn)}
			heavy[1].BodySlot = partLegs
			light := []Item{carriedPiece(311, lightTop), carriedPiece(312, lightBottom)}
			carried := light
			if tt.lightWorn {
				light = []Item{wornItem(311, lightTop), wornItem(312, lightBottom)}
				carried = heavy
			}
			b := newOtherArmorBrain(t, tt.class, tt.other, tt.mastery, tt.top, tt.bottom, nil, slices.Concat(heavy, light, []Item{adenaStack(1000)})...)
			for _, it := range carried {
				if got := b.wearsNext(it); got != tt.want {
					t.Errorf("wearsNext(%d) = %v, want %v", it.TemplateID, got, tt.want)
				}
			}
		})
	}
}

// TestGearOtherArmorBuy checks the gear errand's purchases under
// OtherArmor (#984, #944's rule): a Gladiator in a heavy pair buys a light
// pair for sale, whole, only when the wardrobe after it values higher than
// the one it wears, and never with the flag off; a mystic in robes buys
// none.
func TestGearOtherArmorBuy(t *testing.T) {
	tests := []struct {
		name        string
		class       int32
		other       bool
		top, bottom float64
		want        []int32
	}{
		{"light pair beats", classGladiator, true, 25, 15, []int32{lightTop, lightBottom}},
		{"light pair loses to the mastery", classGladiator, true, 30, 20, nil},
		{"flag off", classGladiator, false, 25, 15, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			worn := []Item{heavyPiece(301, heavyTop, true), heavyPiece(302, heavyBottom, true)}
			worn[1].BodySlot = partLegs
			b := newOtherArmorBrain(t, tt.class, tt.other, true, tt.top, tt.bottom, []int32{lightTop, lightBottom}, append(worn, adenaStack(100000))...)
			var buy []int32
			for _, r := range b.gearWants() {
				buy = append(buy, r.Item)
			}
			slices.Sort(buy)
			if !slices.Equal(buy, tt.want) {
				t.Errorf("buys %v, want %v", buy, tt.want)
			}
		})
	}
	b := newOtherArmorBrain(t, classHumanMystic, true, false, 25, 15, []int32{lightTop, lightBottom},
		wornItem(301, robeTop), wornItem(302, robeBottom), adenaStack(100000))
	if rows := b.gearWants(); len(rows) != 0 {
		t.Errorf("mystic with OtherArmor buys %v, want nothing", rows)
	}
}

// TestRowGLOtherArmor checks the acceptance of #984 against the shipped
// datapack: a Gladiator carrying Full Plate (356 with its helmet) and Doom
// Light (2392 with its helmet, gloves and boots), naked otherwise, wears
// Doom Light (the model values it higher) with OtherArmor on, and Full
// Plate with it off. Doom Light is B grade, so the bot is level 52, where
// it wears both; the level 40 case of the issue is TestGearOtherArmorPair.
func TestRowGLOtherArmor(t *testing.T) {
	fullPlate, doomLight := []int32{356, 2414}, []int32{2392, 2417, 5723, 5739}
	var items []Item
	for i, id := range slices.Concat(fullPlate, doomLight) {
		items = append(items, Item{ObjectID: 500 + int32(i), TemplateID: id, Count: 1})
	}
	for _, other := range []bool{false, true} {
		b := shippedBrain(t, classGladiator, 52, RoleDamage, false, 0, items...)
		b.persona.Gear.OtherArmor = other
		m := b.cfg.Travel
		wearing := func(ids []int32) worn {
			var w worn
			for _, id := range ids {
				part := m.gear[id].part
				w[slotOf(part)] = Item{ObjectID: id, TemplateID: id, Count: 1, BodySlot: part, Equipped: true}
			}
			return w
		}
		var naked worn
		plate, doom := wearing(fullPlate), wearing(doomLight)
		plateGain, doomGain := b.armorGain(&plate, &naked), b.armorGain(&doom, &naked)
		// The shipped verdict: Doom Light 7.45 against Full Plate 6.96, so
		// the flag turns the Gladiator to Doom Light.
		want := int32(356)
		if other {
			want = 2392
			if doomGain <= plateGain {
				t.Errorf("Doom Light gain %v, Full Plate %v; want Doom Light ahead", doomGain, plateGain)
			}
		}
		plan, ok := b.wearSet(&naked)
		if !ok || plan.pieces[slotBody] != want {
			t.Errorf("OtherArmor %v: wears chest %d (ok %v), want %d; Full Plate gain %v, Doom Light %v",
				other, plan.pieces[slotBody], ok, want, plateGain, doomGain)
		}
		t.Logf("OtherArmor %v: Full Plate gain %.4f, Doom Light %.4f", other, plateGain, doomGain)
	}
}
