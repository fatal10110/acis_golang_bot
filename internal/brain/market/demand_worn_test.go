package market

import (
	"reflect"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The worn-grade fixture: a light set (chest and legs) and a sword of each grade, no grade (0) and D to S, ids
// wornBase + grade*10 + 1 to 3, all dropped by one monster, and an A full armor.
const (
	wornBase    = int32(93000)
	wornMob     = int32(93900)
	wornFullA   = int32(93999)
	partChest   = int32(0x0400)
	partLegs    = int32(0x0800)
	partRHand   = int32(0x0080)
	partFullArm = int32(0x8000)
)

func wornChest(grade int32) int32 { return wornBase + grade*10 + 1 }
func wornLegs(grade int32) int32  { return wornBase + grade*10 + 2 }
func wornSword(grade int32) int32 { return wornBase + grade*10 + 3 }

// wornPrice is the reference price of a piece of grade: 1000 a grade, 500 for the no-grade
// gear a level 10 bot's selector must not ask for.
func wornPrice(grade int32) int32 { return max(1000*grade, 500) }

// wornSet is the chest and legs of grade; wornAll adds its sword.
func wornSet(grade int32) []int32 { return []int32{wornChest(grade), wornLegs(grade)} }
func wornAll(grade int32) []int32 { return append(wornSet(grade), wornSword(grade)) }

// equipped is the bot wearing template id.
func equipped(id, part int32) botclient.Item {
	return botclient.Item{ObjectID: 5000 + id%1000, TemplateID: id, Count: 1, Equipped: true, BodySlot: part}
}

// wearSet is the bot wearing the chest, legs and sword of grade.
func wearSet(grade int32) []botclient.Item {
	return []botclient.Item{equipped(wornChest(grade), partChest), equipped(wornLegs(grade), partLegs), equipped(wornSword(grade), partRHand)}
}

// TestGradePiecesWornGrade holds the pieces a customer publishes under Persona.DemandWornGrade
// (#1500): the best grade it can wear, not the one above its Expertise; in the grade jump's
// window the next grade; the pieces it does not wear at that grade slot by slot, a full armor
// covering the legs; none below, none with no source, none past the persona's top grade. With
// the switch off the grade above its Expertise, whatever it wears.
func TestGradePiecesWornGrade(t *testing.T) {
	tests := []struct {
		name      string
		off       bool  // the switch off
		level     int32 // the bot's level
		expertise int32 // its Expertise skill level
		max       int32 // GearPolicy.MaxGrade, 5 when 0
		noSource  int32 // the grade whose pieces no monster drops
		noArmor   int32 // the grade whose armor set no monster drops, its sword still dropped (A in the datapack)
		fullAt    int32 // the grade whose set is a full armor and no legs
		wears     []botclient.Item
		want      []int32 // by item
	}{
		{name: "off: a level 63 bot in A asks the S grade", off: true, level: 63, expertise: 4, wears: wearSet(1), want: wornAll(5)},
		{name: "off: wearing its grade it still asks the grade above", off: true, level: 63, expertise: 4, wears: wearSet(4), want: wornAll(5)},
		{name: "a level 63 bot in D gear asks the A set and sword, not S", level: 63, expertise: 4, wears: wearSet(1), want: wornAll(4)},
		{name: "a level 63 bot wearing nothing asks A too", level: 63, expertise: 4, want: wornAll(4)},
		{name: "the window opens two levels below the Expertise level: 74 asks S", level: 74, expertise: 4, wears: wearSet(1), want: wornAll(5)},
		{name: "75 asks S", level: 75, expertise: 4, wears: wearSet(4), want: wornAll(5)},
		{name: "73 is out of the window", level: 73, expertise: 4, wears: wearSet(1), want: wornAll(4)},
		{name: "the window needs the persona's top grade to allow the grade", level: 74, expertise: 4, max: 4, wears: wearSet(1), want: wornAll(4)},
		{name: "S Expertise asks S", level: 76, expertise: 5, wears: wearSet(4), want: wornAll(5)},
		{name: "a bot wearing its grade's set and weapon asks nothing", level: 63, expertise: 4, wears: wearSet(4)},
		{name: "wearing a higher grade it asks nothing", level: 63, expertise: 4, wears: wearSet(5)},
		{name: "the sword alone is missing", level: 63, expertise: 4, wears: append(wearSet(4)[:2], equipped(wornSword(2), partRHand)), want: []int32{wornSword(4)}},
		{name: "the legs alone are missing", level: 63, expertise: 4, wears: []botclient.Item{equipped(wornChest(4), partChest), equipped(wornSword(4), partRHand)}, want: []int32{wornLegs(4)}},
		{name: "a lower grade piece does not cover the slot", level: 63, expertise: 4, wears: []botclient.Item{equipped(wornChest(3), partChest), equipped(wornLegs(4), partLegs), equipped(wornSword(4), partRHand)}, want: []int32{wornChest(4)}},
		{name: "a full armor of the grade covers the legs", level: 63, expertise: 4, wears: []botclient.Item{equipped(wornFullA, partFullArm), equipped(wornSword(4), partRHand)}},
		{name: "the persona's top grade bounds the grade", level: 63, expertise: 4, max: 3, wears: wearSet(1), want: wornAll(3)},
		{name: "a grade with no source asks the grade below", level: 63, expertise: 4, noSource: 4, wears: wearSet(1), want: wornAll(3)},
		{name: "the datapack's A: a sword and no armor set, so the A sword and the B armor", level: 63, expertise: 4, noArmor: 4, wears: wearSet(1), want: []int32{wornSword(4), wornChest(3), wornLegs(3)}},
		{name: "wearing the B armor it asks the A sword and no C", level: 63, expertise: 4, noArmor: 4, wears: []botclient.Item{equipped(wornChest(3), partChest), equipped(wornLegs(3), partLegs), equipped(wornSword(1), partRHand)}, want: []int32{wornSword(4)}},
		{name: "wearing the A sword and the B armor it asks nothing", level: 63, expertise: 4, noArmor: 4, wears: []botclient.Item{equipped(wornChest(3), partChest), equipped(wornLegs(3), partLegs), equipped(wornSword(4), partRHand)}},
		{name: "a full armor asked at B adds no C chest or legs", level: 63, expertise: 4, noArmor: 4, fullAt: 3, wears: []botclient.Item{equipped(wornSword(4), partRHand)}, want: []int32{wornChest(3)}},
		{name: "a full armor worn at B covers the legs for the C set", level: 63, expertise: 4, noArmor: 4, fullAt: 3, wears: []botclient.Item{equipped(wornChest(3), partFullArm), equipped(wornSword(4), partRHand)}},
		{name: "the chest worn at C, the legs asked at C", level: 63, expertise: 4, noSource: 4, max: 4, wears: []botclient.Item{equipped(wornChest(3), partChest), equipped(wornSword(3), partRHand)}, want: []int32{wornLegs(3)}},
		{name: "nothing hunted above what it wears asks nothing", level: 63, expertise: 4, noArmor: 4, wears: []botclient.Item{equipped(wornChest(3), partChest), equipped(wornLegs(3), partLegs), equipped(wornSword(4), partRHand)}},
		{name: "a level 19 bot in the D window asks D", level: 19, expertise: 0, want: wornAll(1)},
		{name: "a level 10 bot with no grade asks nothing, not the no-grade gear", level: 10, expertise: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dp := datapackOf()
			var drops []datapack.Drop
			for grade := int32(0); grade <= 5; grade++ {
				price := wornPrice(grade)
				add := func(id int32, typ, part, kind string) {
					dp.Items[id] = datapack.Item{ID: id, Type: typ, BodyPart: part, Kind: kind, Grade: int(grade), Price: price, Weight: 1}
					dp.Prices[id] = price
					if (tt.noSource == 0 || grade != tt.noSource) && (typ == "Weapon" || tt.noArmor == 0 || grade != tt.noArmor) {
						drops = append(drops, datapack.Drop{ItemID: id, Min: 1, Max: 1, Chance: 100})
					}
				}
				chestPart, set := "chest", datapack.ArmorSet{Name: "S", Chest: wornChest(grade), Legs: wornLegs(grade)}
				if grade == tt.fullAt {
					chestPart, set.Legs = "fullarmor", 0
				}
				add(wornChest(grade), "Armor", chestPart, "LIGHT")
				if set.Legs != 0 {
					add(wornLegs(grade), "Armor", "legs", "LIGHT")
				}
				add(wornSword(grade), "Weapon", "rhand", "SWORD")
				dp.ArmorSets = nilOr(dp.ArmorSets)
				dp.ArmorSets[wornChest(grade)] = set
			}
			dp.Items[wornFullA] = datapack.Item{ID: wornFullA, Type: "Armor", BodyPart: "fullarmor", Kind: "LIGHT", Grade: 4, Price: 9000, Weight: 1}
			dp.NPCs[wornMob] = datapack.NPC{ID: wornMob, Type: "Monster", Drops: []datapack.DropCategory{{Kind: datapack.DropKindDrop, Chance: 100, Drops: drops}}}
			r := newRigDP(t, dp, nil, append([]botclient.Item{adena(1_000_000)}, tt.wears...)...)
			r.useGear()
			r.p.Gear.MaxGrade = cmpOr(tt.max, 5)
			r.p.Gear.SaveBefore = 2
			r.p.DemandWornGrade = !tt.off
			r.w.Self.Level = tt.level
			r.w.Skills[botclient.ExpertiseSkill] = botclient.KnownSkill{ID: botclient.ExpertiseSkill, Level: tt.expertise}
			r.m.d.Build = func() facts.Build {
				return facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{Gear: botclient.GearClass{Armor: "LIGHT", Weapons: []string{"SWORD"}}}}}
			}
			r.cfg.Market = botclient.NewStoreRegistry([]Point{{}}, r.tm, 5, 150)
			// Each at its reference price, 1000 a grade, which the adena carried pays.
			var want []botclient.GradePiece
			for _, id := range slices.Sorted(slices.Values(tt.want)) {
				price := int64(wornPrice((id - wornBase) / 10))
				want = append(want, gradePiece(id, price, price))
			}
			if got := r.m.gradePieces(); !reflect.DeepEqual(got, want) {
				t.Fatalf("gradePieces = %v, want %v", got, want)
			}
		})
	}
}

func nilOr(m map[int32]datapack.ArmorSet) map[int32]datapack.ArmorSet {
	if m == nil {
		return map[int32]datapack.ArmorSet{}
	}
	return m
}

func cmpOr(v, def int32) int32 {
	if v == 0 {
		return def
	}
	return v
}
