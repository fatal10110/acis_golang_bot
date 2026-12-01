package botclient

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Shield, jewelry and class templates of the gear slot tests
// (aCis_datapack/data/xml/items), and one made-up sword.
const (
	leatherShield    int32 = 18
	smallShield      int32 = 19
	buckler          int32 = 20
	necklaceOfMagic  int32 = 118
	necklaceOfKnow   int32 = 906
	apprenticeEar    int32 = 112
	mysticsEar       int32 = 113
	earringStrength  int32 = 114
	magicRing        int32 = 116
	ringOfKnowledge  int32 = 875
	ringOfAnguish    int32 = 876
	willowStaff      int32 = 8
	dagger           int32 = 10
	redSunsetSword   int32 = 981
	cottonRobe       int32 = 427
	testSword24000   int32 = 90001
	shortSpear       int32 = 15
	conjurorsStaff   int32 = 1304
	classHumanFight  int32 = 0
	classWarrior     int32 = 1
	classRogue       int32 = 7
	classMysticHuman int32 = 10
)

// slotTemplates are gearTemplates with the shields, jewelry and class
// pieces of the gear slot tests.
var slotTemplates = func() map[int32]datapack.Item {
	m := maps.Clone(gearTemplates)
	for _, it := range []datapack.Item{
		{ID: leatherShield, Type: "Armor", BodyPart: "lhand", Price: 39, Stats: datapack.Stats{SDef: 47}},
		{ID: smallShield, Type: "Armor", BodyPart: "lhand", Price: 638, Stats: datapack.Stats{SDef: 56}},
		{ID: buckler, Type: "Armor", BodyPart: "lhand", Price: 2780, Stats: datapack.Stats{SDef: 67}},
		{ID: necklaceOfMagic, Type: "Armor", BodyPart: "neck", Price: 66, Stats: datapack.Stats{MDef: 15}},
		{ID: necklaceOfKnow, Type: "Armor", BodyPart: "neck", Price: 1080, Stats: datapack.Stats{MDef: 18}},
		{ID: apprenticeEar, Type: "Armor", BodyPart: "rear;lear", Price: 49, Stats: datapack.Stats{MDef: 11}},
		{ID: mysticsEar, Type: "Armor", BodyPart: "rear;lear", Price: 811, Stats: datapack.Stats{MDef: 13}},
		{ID: earringStrength, Type: "Armor", BodyPart: "rear;lear", Price: 3510, Stats: datapack.Stats{MDef: 16}},
		{ID: magicRing, Type: "Armor", BodyPart: "rfinger;lfinger", Price: 33, Stats: datapack.Stats{MDef: 7}},
		{ID: ringOfKnowledge, Type: "Armor", BodyPart: "rfinger;lfinger", Price: 540, Stats: datapack.Stats{MDef: 9}},
		{ID: ringOfAnguish, Type: "Armor", BodyPart: "rfinger;lfinger", Price: 2340, Stats: datapack.Stats{MDef: 11}},
		{ID: willowStaff, Type: "Weapon", BodyPart: "lrhand", Kind: "BIGBLUNT", Magical: true, Price: 12500, Stats: datapack.Stats{PAtk: 11, MAtk: 12, PAtkSpd: 325}},
		{ID: dagger, Type: "Weapon", BodyPart: "rhand", Kind: "DAGGER", Price: 138, Stats: datapack.Stats{PAtk: 5, MAtk: 5, PAtkSpd: 433}},
		{ID: redSunsetSword, Type: "Weapon", BodyPart: "lrhand", Kind: "BIGSWORD", Price: 25500, Stats: datapack.Stats{PAtk: 16, MAtk: 10, PAtkSpd: 325}},
		{ID: cottonRobe, Type: "Armor", BodyPart: "fullarmor", Kind: "MAGIC", Price: 3550, Stats: datapack.Stats{PDef: 35}},
		{ID: testSword24000, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 24000, Stats: datapack.Stats{PAtk: 12, MAtk: 9, PAtkSpd: 379}},
		{ID: shortSpear, Type: "Weapon", BodyPart: "lrhand", Kind: "POLE", Price: 136000, Stats: datapack.Stats{PAtk: 24, MAtk: 17, PAtkSpd: 325}},
		{ID: conjurorsStaff, Type: "Weapon", BodyPart: "lrhand", Kind: "BIGBLUNT", Price: 66600, Stats: datapack.Stats{PAtk: 15, MAtk: 17, PAtkSpd: 325}},
	} {
		m[it.ID] = it
	}
	return m
}()

// newSlotsBrain is newGearBrain over slotTemplates, of class class.
func newSlotsBrain(t *testing.T, class int32, items ...Item) *Brain {
	t.Helper()
	b := newGearBrain(t, 0, items...)
	b.persona.Gear.Classes = defaultGearClasses()
	b.cfg.Travel.gear, b.cfg.Travel.shopGear = indexGear(slotTemplates, b.cfg.Travel.cheapest)
	b.world.Self.ClassID = class
	return b
}

// wornAt is template id worn, object obj, in body part mask part.
func wornAt(obj, id, part int32) Item {
	return Item{ObjectID: obj, TemplateID: id, Count: 1, Equipped: true, BodySlot: part}
}

// carried is template id carried, object obj, of body part mask part.
func carried(obj, id, part int32) Item {
	return Item{ObjectID: obj, TemplateID: id, Count: 1, BodySlot: part}
}

func TestIndexGearSlots(t *testing.T) {
	gear, _ := indexGear(slotTemplates, nil)
	for id, want := range map[int32]gearItem{
		buckler:         {part: partLHand, tmpl: datapack.Item{Price: 2780}},
		necklaceOfKnow:  {part: partNeck, tmpl: datapack.Item{Price: 1080}},
		mysticsEar:      {part: partLREar, tmpl: datapack.Item{Price: 811}},
		ringOfAnguish:   {part: partLRFinger, tmpl: datapack.Item{Price: 2340}},
		willowStaff:     {part: partLRHand, kind: "BIGBLUNT/MAGIC", tmpl: datapack.Item{Price: 12500}},
		redSunsetSword:  {part: partLRHand, kind: "BIGSWORD", tmpl: datapack.Item{Price: 25500}},
		cottonRobe:      {part: partFullArmor, kind: "MAGIC", tmpl: datapack.Item{Price: 3550}},
		leatherShield:   {part: partLHand, tmpl: datapack.Item{Price: 39}},
		necklaceOfMagic: {part: partNeck, tmpl: datapack.Item{Price: 66}},
	} {
		if g := gear[id]; g.part != want.part || g.kind != want.kind || g.tmpl.Price != want.tmpl.Price {
			t.Errorf("gear[%d] = %+v, want %+v", id, gear[id], want)
		}
	}
	for part, want := range map[int32]gearSlot{
		partLHand: slotShield, partNeck: slotNeck, partLREar: slotEar, partREar: slotEar, partLEar: slotEar,
		partLRFinger: slotFinger, partRFinger: slotFinger, partLFinger: slotFinger,
	} {
		if got := slotOf(part); got != want {
			t.Errorf("slotOf(%#x) = %d, want %d", part, got, want)
		}
	}
}

// swapTable is a class table of one entry wielding swords, blunts and their
// two-handed kinds with a shield: the two-handed trade-off cases' class.
var swapTable = []GearClass{{Weapons: []string{"SWORD", "BLUNT", "BIGSWORD", "BIGBLUNT"}, Armor: "HEAVY", Shield: true, Weights: fighterWeights}}

// TestGearSlotsBeats checks shields, jewelry, the two-handed trade-off,
// the warrior's two-handers without a shield and the class table's empty
// slots.
func TestGearSlotsBeats(t *testing.T) {
	sword := wornAt(201, shortSword, partRHand)
	wand := wornAt(201, apprenticeWand, partRHand)
	twoHander := wornAt(201, redSunsetSword, partLRHand)
	shield := func(id int32) Item { return wornAt(204, id, partLHand) }
	ear := func(obj, id int32) Item { return wornAt(obj, id, partLREar) }
	tests := []struct {
		name      string
		class     int32
		noJewelry bool
		noTable   bool
		table     []GearClass
		items     []Item
		id        int32
		want      bool
	}{
		{name: "unarmed fighter takes a sword", class: classHumanFight, id: longSword, want: true},
		{name: "unarmed fighter, a dagger", class: classHumanFight, id: dagger},
		{name: "unarmed rogue takes a dagger", class: classRogue, id: dagger, want: true},
		{name: "unarmed rogue, a sword", class: classRogue, id: longSword},
		{name: "unarmed mystic takes a wand", class: classMysticHuman, id: wandOfAdept, want: true},
		{name: "unarmed mystic, a sword", class: classMysticHuman, id: longSword},
		{name: "unarmed, no class table", class: classHumanFight, noTable: true, id: longSword},
		{name: "no shield without a class table", class: classHumanFight, noTable: true, items: []Item{sword}, id: smallShield},
		{name: "bare mystic takes a robe", class: classMysticHuman, items: []Item{wand}, id: cottonRobe, want: true},
		{name: "bare mystic, heavy armor", class: classMysticHuman, items: []Item{wand}, id: bronzePlate},
		{name: "bare rogue takes a light shirt", class: classRogue, id: leatherShirt22, want: true},
		{name: "bare warrior takes heavy armor", class: classWarrior, id: bronzePlate, want: true},
		{name: "shield with a sword", class: classHumanFight, items: []Item{sword}, id: smallShield, want: true},
		{name: "shield unarmed", class: classHumanFight, id: smallShield, want: true},
		{name: "no shield for a mystic", class: classMysticHuman, items: []Item{wand}, id: smallShield},
		{name: "no shield for a rogue", class: classRogue, id: smallShield},
		{name: "no shield over a two-hander", class: classWarrior, items: []Item{twoHander}, id: smallShield},
		{name: "no shield for an unarmed warrior", class: classWarrior, id: smallShield},
		{name: "unarmed warrior takes a two-handed blunt", class: classWarrior, id: conjurorsStaff, want: true},
		{name: "unarmed warrior takes a pole", class: classWarrior, id: shortSpear, want: true},
		{name: "unarmed warrior, a sword", class: classWarrior, id: longSword},
		{name: "unarmed warrior, a two-handed sword", class: classWarrior, id: redSunsetSword},
		{name: "warrior's pole over sword and shield", class: classWarrior, items: []Item{sword, shield(buckler)}, id: shortSpear, want: true},
		{name: "warrior's sword under a pole", class: classWarrior, items: []Item{wornAt(201, shortSpear, partLRHand)}, id: testSword24000},
		{name: "better shield", class: classHumanFight, items: []Item{sword, shield(leatherShield)}, id: buckler, want: true},
		{name: "cheaper shield", class: classHumanFight, items: []Item{sword, shield(buckler)}, id: smallShield},
		{name: "enchanted shield under a better one", class: classHumanFight, items: []Item{sword, {ObjectID: 204, TemplateID: leatherShield, Equipped: true, BodySlot: partLHand, Enchant: 1}}, id: buckler, want: true},
		{name: "two-hander over sword and shield", class: classKnight, table: swapTable, items: []Item{sword, shield(buckler)}, id: redSunsetSword, want: true},
		{name: "two-hander under sword and carried shield", class: classKnight, table: swapTable, items: []Item{wornAt(201, testSword24000, partRHand), carried(220, buckler, partLHand)}, id: redSunsetSword},
		{name: "two-hander under long sword", class: classKnight, table: swapTable, items: []Item{wornAt(201, longSword, partRHand)}, id: redSunsetSword},
		{name: "two-hander over sword and enchanted shield", class: classKnight, table: swapTable, items: []Item{sword, {ObjectID: 204, TemplateID: buckler, Equipped: true, BodySlot: partLHand, Enchant: 2}}, id: redSunsetSword, want: true},
		{name: "no two-hander for a first fighter", class: classHumanFight, items: []Item{sword}, id: redSunsetSword},
		{name: "sword under a two-hander", class: classKnight, table: swapTable, items: []Item{twoHander}, id: testSword24000},
		{name: "sword and carried shield over a two-hander", class: classKnight, table: swapTable, items: []Item{twoHander, carried(220, buckler, partLHand)}, id: testSword24000, want: true},
		{name: "staff over a wand", class: classMysticHuman, items: []Item{wand}, id: willowStaff, want: true},
		{name: "jewelry fills the neck", class: classMysticHuman, id: necklaceOfMagic, want: true},
		{name: "jewelry off", class: classMysticHuman, noJewelry: true, id: necklaceOfMagic},
		{name: "better necklace", class: classMysticHuman, items: []Item{wornAt(205, necklaceOfMagic, partNeck)}, id: necklaceOfKnow, want: true},
		{name: "cheaper necklace", class: classMysticHuman, items: []Item{wornAt(205, necklaceOfKnow, partNeck)}, id: necklaceOfMagic},
		{name: "earring in the free side", class: classMysticHuman, items: []Item{ear(206, earringStrength)}, id: apprenticeEar, want: true},
		{name: "earring over the lesser of a pair", class: classMysticHuman, items: []Item{ear(206, earringStrength), ear(207, apprenticeEar)}, id: mysticsEar, want: true},
		{name: "earring under both of a pair", class: classMysticHuman, items: []Item{ear(206, earringStrength), ear(207, mysticsEar)}, id: apprenticeEar},
		{name: "enchanted lesser earring replaced", class: classMysticHuman, items: []Item{ear(206, earringStrength), {ObjectID: 207, TemplateID: apprenticeEar, Equipped: true, BodySlot: partLREar, Enchant: 1}}, id: mysticsEar, want: true},
		{name: "ring over the lesser of a pair", class: classMysticHuman, items: []Item{wornAt(208, magicRing, partLRFinger), wornAt(209, ringOfAnguish, partLRFinger)}, id: ringOfKnowledge, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newSlotsBrain(t, tt.class, tt.items...)
			b.persona.Gear.Jewelry = !tt.noJewelry
			if tt.noTable {
				b.persona.Gear.Classes = []GearClass{}
			}
			if tt.table != nil {
				b.persona.Gear.Classes = tt.table
			}
			w := b.worn()
			if got := b.beats(tt.id, &w); got != tt.want {
				t.Fatalf("beats(%d) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}

// TestBrainGearPairSwap replaces the lesser ring of a full pair: it takes
// that ring off, then wears the new one in the freed side.
func TestBrainGearPairSwap(t *testing.T) {
	low, high := wornAt(208, magicRing, partLRFinger), wornAt(209, ringOfAnguish, partLRFinger)
	ring := carried(210, ringOfKnowledge, partLRFinger)
	b := newSlotsBrain(t, classMysticHuman, high, low, ring)
	if _, junk := b.junk()[ring.ObjectID]; junk {
		t.Fatal("the ring to wear is junk")
	}
	runTrainerSteps(t, b, []trainerStep{
		{name: "take the lesser ring off", at: time.Second, wantRule: "gear", wantKind: actUseItem, wantPayload: botwire.EncodeUseItem(low.ObjectID)},
		{name: "wait for it", at: 2 * time.Second},
		{
			name: "wear the new ring", at: 3 * time.Second,
			events:   []Event{InventoryUpdate{Changes: []ItemChange{{State: ItemModified, Item: carried(208, magicRing, partLRFinger)}}}},
			wantRule: "gear", wantKind: actUseItem, wantPayload: botwire.EncodeUseItem(ring.ObjectID),
		},
		{
			name: "worn", at: 4 * time.Second,
			events: []Event{InventoryUpdate{Changes: []ItemChange{{State: ItemModified, Item: wornAt(210, ringOfKnowledge, partLRFinger)}}}},
		},
	})
	junk := b.junk()
	if _, ok := junk[low.ObjectID]; !ok || len(junk) != 1 {
		t.Errorf("junk = %v, want the magic ring", junk)
	}
}

// TestBrainGearPairStuck gives up on a ring when the server does not take
// the lesser one off within gearTimeout twice, the retry included (#928).
func TestBrainGearPairStuck(t *testing.T) {
	low, high := wornAt(208, magicRing, partLRFinger), wornAt(209, ringOfAnguish, partLRFinger)
	b := newSlotsBrain(t, classMysticHuman, high, low, carried(210, ringOfKnowledge, partLRFinger))
	runTrainerSteps(t, b, []trainerStep{
		{name: "take off", at: time.Second, wantRule: "gear", wantKind: actUseItem, wantPayload: botwire.EncodeUseItem(low.ObjectID)},
		{name: "waiting", at: time.Second + gearTimeout - time.Millisecond},
		{name: "retry", at: time.Second + gearTimeout, wantRule: "gear", wantKind: actUseItem, wantPayload: botwire.EncodeUseItem(low.ObjectID)},
		{name: "still worn", at: time.Second + 2*gearTimeout},
		{name: "not again", at: time.Minute},
	})
	if !b.gear.refused[ringOfKnowledge] || b.gear.refused[magicRing] {
		t.Errorf("refused = %v, want the ring of knowledge", b.gear.refused)
	}
}

// TestBrainGearTwoHander has a warrior wear a two-handed blunt over a sword
// and shield: the server takes the shield off, and both are junk.
func TestBrainGearTwoHander(t *testing.T) {
	sword, shield := wornAt(201, shortSword, partRHand), wornAt(204, buckler, partLHand)
	b := newSlotsBrain(t, classWarrior, sword, shield, carried(220, conjurorsStaff, partLRHand))
	runTrainerSteps(t, b, []trainerStep{
		{name: "wear the two-hander", at: time.Second, wantRule: "gear", wantKind: actUseItem, wantPayload: botwire.EncodeUseItem(220)},
		{
			name: "worn, shield off", at: 2 * time.Second,
			events: []Event{InventoryUpdate{Changes: []ItemChange{
				{State: ItemModified, Item: carried(204, buckler, partLHand)},
				{State: ItemModified, Item: carried(201, shortSword, partRHand)},
				{State: ItemModified, Item: wornAt(220, conjurorsStaff, partLRHand)},
			}}},
		},
	})
	junk := b.junk()
	if _, ok := junk[201]; !ok {
		t.Errorf("junk = %v, want the sword", junk)
	}
	if _, ok := junk[204]; !ok || len(junk) != 2 {
		t.Errorf("junk = %v, want the sword and the shield", junk)
	}
}

// TestGearClassesDefault checks the default class table: no class in two
// entries, the catch-all last, and only armor types the bot indexes.
func TestGearClassesDefault(t *testing.T) {
	classes := defaultGearClasses()
	seen := make(map[int32]int)
	for i, c := range classes {
		if len(c.Classes) == 0 && i != len(classes)-1 {
			t.Errorf("entry %d is for every class but not last", i)
		}
		for _, id := range c.Classes {
			if j, ok := seen[id]; ok {
				t.Errorf("class %d in entries %d and %d", id, j, i)
			}
			seen[id] = i
		}
		if !slices.Contains([]string{"LIGHT", "HEAVY", "MAGIC"}, c.Armor) {
			t.Errorf("entry %d armor %q", i, c.Armor)
		}
		if len(c.Weapons) == 0 {
			t.Errorf("entry %d weapons %v: want some", i, c.Weapons)
		}
		bows := slices.Contains(c.Weapons, "BOW")
		for _, id := range c.Classes {
			if archer := slices.Contains([]int32{9, 24, 37, 92, 102, 109}, id); archer != bows {
				t.Errorf("class %d: bow %v, want %v (archers only)", id, bows, archer)
			}
		}
	}
}

// TestGearClassesShipped checks every class id and weapon and armor type
// of the default class table against a real datapack when
// BOT_DATAPACK_XML names its data/xml directory, and skips otherwise.
func TestGearClassesShipped(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := datapack.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := NewTravelMap(dp, DefaultSupplyConfig())
	kinds := make(map[string]bool)
	for _, g := range m.gear {
		kinds[g.kind] = true
	}
	files, err := filepath.Glob(filepath.Join(dir, "classes", "*.xml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("class files: %v, %v", files, err)
	}
	classID := regexp.MustCompile(`<class>(?:\s*<!--[^>]*-->)?\s*<set id="(\d+)"`)
	known := make(map[int32]bool)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range classID.FindAllSubmatch(data, -1) {
			id, _ := strconv.Atoi(string(m[1]))
			known[int32(id)] = true
		}
	}
	for i, c := range defaultGearClasses() {
		for _, id := range c.Classes {
			if !known[id] {
				t.Errorf("entry %d: class %d not in the datapack", i, id)
			}
		}
		for _, k := range append([]string{c.Armor}, c.Weapons...) {
			if !kinds[k] {
				t.Errorf("entry %d: no wearable %q in the datapack", i, k)
			}
		}
	}
	t.Logf("classes=%d kinds=%d", len(known), len(kinds))
}
