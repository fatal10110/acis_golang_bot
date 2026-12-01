package botclient

import (
	"bytes"
	"log/slog"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The pieces of the wardrobes two bots swapped chests in forever on the
// home run of 2026-12-01 (#944), by their real ids, with the stats bots
// read (data/xml/items, armorSets.xml; the Kite Shield is kiteShield,
// S. Def 142). hz19 wore the Mithril Gaiters,
// a Bronze Helmet and a Kite Shield, and swapped the Mithril Breastplate
// and the Brigandine Tunic (the Mithril set wants the Helmet, 47); hz23
// wore the Devotion set whole (chest, stockings, Leather Helmet) and
// swapped its chest and the Tunic of Knowledge.
const (
	mithrilPlate      int32 = 58   // HEAVY chest, D, P. Def 95
	mithrilGaiters    int32 = 59   // HEAVY legs, D, P. Def 61
	bronzeHelmet      int32 = 46   // head, D, P. Def 33
	mithrilHelmet     int32 = 47   // head, D, P. Def 37
	brigandineTunic   int32 = 352  // HEAVY chest, D, P. Def 103
	devotionTunic     int32 = 1101 // MAGIC chest, P. Def 30
	devotionStockings int32 = 1104 // MAGIC legs, P. Def 19
	knowledgeTunic    int32 = 436  // MAGIC chest, D, P. Def 49
	skillDevotionSet  int32 = 3501
)

// loopTemplates are the gear tests' templates and the recorded pieces.
var loopTemplates = func() map[int32]datapack.Item {
	m := maps.Clone(gearTemplates)
	add := func(id int32, part, kind string, grade int, st datapack.Stats) {
		m[id] = datapack.Item{ID: id, Type: "Armor", BodyPart: part, Kind: kind, Grade: grade, Price: 1000, Stats: st}
	}
	add(mithrilPlate, "chest", "HEAVY", 1, datapack.Stats{PDef: 95})
	add(mithrilGaiters, "legs", "HEAVY", 1, datapack.Stats{PDef: 61})
	add(bronzeHelmet, "head", "", 1, datapack.Stats{PDef: 33})
	add(mithrilHelmet, "head", "", 1, datapack.Stats{PDef: 37})
	add(brigandineTunic, "chest", "HEAVY", 1, datapack.Stats{PDef: 103})
	add(kiteShield, "lhand", "", 1, datapack.Stats{SDef: 142})
	add(devotionTunic, "chest", "MAGIC", 0, datapack.Stats{PDef: 30})
	add(devotionStockings, "legs", "MAGIC", 0, datapack.Stats{PDef: 19})
	add(knowledgeTunic, "chest", "MAGIC", 1, datapack.Stats{PDef: 49})
	add(leatherHelmet, "head", "", 0, datapack.Stats{PDef: 23})
	return m
}()

// loopSets are the recorded pieces' sets (armorSets.xml), the Mithril and
// Brigandine sets' skills left out (poison and bleed resistance).
var loopSets = map[int32]datapack.ArmorSet{
	devotionTunic:   {Name: "Devotion Set", Chest: devotionTunic, Legs: devotionStockings, Head: leatherHelmet, SkillID: skillDevotionSet},
	mithrilPlate:    {Name: "Mithril Heavy Set", Chest: mithrilPlate, Legs: mithrilGaiters, Head: mithrilHelmet, Shield: 628},
	brigandineTunic: {Name: "Brigandine Set", Chest: brigandineTunic, Legs: 2378, Head: 2411, Shield: 2493},
	knowledgeTunic:  {Name: "Knowledge Set", Chest: knowledgeTunic, Legs: 469, Gloves: 2447},
}

// loopBrain is a bot of class wearing and carrying items, the recorded
// pieces and sets in its travel map, with D Expertise: its gear scored by
// StatWeights, or with model by the character model at level 20 in its
// Damage role (newModelBrain's classes and target), the Devotion set
// skill's casting speed counted.
func loopBrain(t *testing.T, class int32, model bool, items ...Item) *Brain {
	t.Helper()
	b := newGearBrain(t, 1, items...)
	b.world.Self.ClassID, b.world.Self.Level = class, 20
	m := b.cfg.Travel
	m.gear, m.shopGear = indexGear(loopTemplates, m.cheapest)
	m.sets, m.setPieces = indexSets(loopSets, m.gear)
	if model {
		b.persona.Gear.Classes = nil
		b.persona.Role = RoleDamage
		b.world.Apply(SkillList{Skills: []KnownSkill{
			{ID: expertiseSkill, Level: 1, Passive: true}, {ID: skillSpellcraft, Level: 1, Passive: true}, {ID: skillWindStrike, Level: 1},
		}}, t0)
		skills := maps.Clone(modelSkills)
		skills[datapack.SkillRef{ID: skillDevotionSet, Level: 1}] = datapack.Skill{OperateType: "PASSIVE", Funcs: []datapack.StatFunc{{Op: "mul", Stat: "mAtkSpd", Value: 1.15}}}
		m.classes, m.skills, m.setSkills = modelClasses, skills, indexSetSkills(loopSets)
		m.refMobs = map[int]charmodel.Profile{20: modelTarget}
		if b.valuer() == nil {
			t.Fatal("no gear model")
		}
	}
	return b
}

// loopItem is template id, object obj, worn when on.
func loopItem(obj, id int32, on bool) Item {
	it := Item{ObjectID: obj, TemplateID: id, Count: 1, Equipped: on, BodySlot: bodyParts[loopTemplates[id].BodyPart]}
	return it
}

// settle runs ruleGear a decision every 10 s from at, the server wearing
// each piece used and taking off what it replaces (InventoryUpdate), until
// the rule stops matching; it returns the objects used and the time it
// stopped at. More than limit uses fail the test: a loop.
func settle(t *testing.T, b *Brain, at time.Time, limit int) ([]int32, time.Time) {
	t.Helper()
	var used []int32
	for range limit + 1 {
		at = at.Add(10 * time.Second)
		a, ok := b.ruleGear(at)
		if !ok {
			return used, at
		}
		if a.kind != actUseItem {
			t.Fatalf("gear action %v, want UseItem", a.kind)
		}
		used = append(used, a.object)
		wear(b, a.object, at)
	}
	t.Fatalf("gear still matching after %d UseItems: used %v", limit, used)
	return nil, at
}

// wear is the server using object obj (network/inventory.go
// toggleEquipItem): a worn one comes off; a carried one goes on
// (itemcontainer/inventory.go equipItemLocked), the piece in its slot
// coming off but for an earring or ring, which the bot uses with a side
// free.
func wear(b *Brain, obj int32, at time.Time) {
	it := b.world.Inventory.Items[obj]
	var changes []ItemChange
	s := slotOf(it.BodySlot)
	for _, o := range b.world.Inventory.Items {
		if !it.Equipped && s != slotEar && s != slotFinger && o.Equipped && slotOf(o.BodySlot) == s {
			o.Equipped = false
			changes = append(changes, ItemChange{State: ItemModified, Item: o})
		}
	}
	it.Equipped = !it.Equipped
	b.world.Apply(InventoryUpdate{Changes: append(changes, ItemChange{State: ItemModified, Item: it})}, at)
}

// wornChest is the template of the chest b wears.
func wornChest(b *Brain) int32 {
	w := b.worn()
	return w[slotBody].TemplateID
}

// TestGearLoopRecorded pins #944 on both recorded wardrobes, scored by
// StatWeights and by the model: from either chest worn, the gear errand
// uses at most one piece, ends in the same wardrobe, then stops matching,
// and the take-off guard never has to hold a put-back (the comparison
// itself is antisymmetric).
func TestGearLoopRecorded(t *testing.T) {
	hz19 := []Item{loopItem(2, mithrilGaiters, true), loopItem(3, bronzeHelmet, true), loopItem(4, kiteShield, true)}
	hz23 := []Item{loopItem(2, devotionStockings, true), loopItem(3, leatherHelmet, true)}
	tests := []struct {
		name  string
		class int32
		rest  []Item
		a, b  int32
	}{
		{name: "hz19", class: 4, rest: hz19, a: mithrilPlate, b: brigandineTunic},
		{name: "hz23", class: classHumanMystic, rest: hz23, a: devotionTunic, b: knowledgeTunic},
	}
	for _, tt := range tests {
		for _, model := range []bool{false, true} {
			name := tt.name + "/stats"
			if model {
				name = tt.name + "/model"
			}
			t.Run(name, func(t *testing.T) {
				var ends [2]int32
				for i, start := range [2][2]int32{{tt.a, tt.b}, {tt.b, tt.a}} {
					items := append([]Item{loopItem(1, start[0], true), loopItem(11, start[1], false)}, tt.rest...)
					b := loopBrain(t, tt.class, model, items...)
					used, at := settle(t, b, t0, 1)
					if _, ok := b.ruleGear(at.Add(time.Minute)); ok {
						t.Fatalf("from %d worn: gear matches again after %v", start[0], used)
					}
					if len(b.gear.looped) > 0 {
						t.Errorf("from %d worn: put-backs held %v, want the comparison to settle", start[0], b.gear.looped)
					}
					ends[i] = wornChest(b)
				}
				if ends[0] != ends[1] {
					t.Errorf("ends in chest %d from %d worn, %d from %d: want one wardrobe", ends[0], tt.a, ends[1], tt.b)
				}
			})
		}
	}
}

// TestGearSetBreak checks #944's set case: a stronger single chest
// (strongShirt, P. Def 32 over the set's 30) that breaks the complete set
// S is worn only when the wardrobe after it (62) beats the set's (60 and
// GearPolicy.SetBonus of it), and the set's chest goes back on over it
// exactly when it does not.
func TestGearSetBreak(t *testing.T) {
	set := []Item{wornAt(2, setLegs, partLegs), wornAt(3, setHead, partHead)}
	for _, tt := range []struct {
		bonus float64
		want  bool
	}{
		{bonus: 0, want: true},
		{bonus: 0.02, want: true},  // 60 + 1.2 under 62
		{bonus: 0.05, want: false}, // 60 + 3 over 62
		{bonus: 0.15, want: false},
	} {
		b := newSetBrain(t, nil, append([]Item{wornAt(1, setChest, partChest), carried(11, strongShirt, partChest)}, set...)...)
		b.persona.Gear.SetBonus = tt.bonus
		w := b.worn()
		if got := b.upgrade(b.world.Inventory.Items[11], &w); got != tt.want {
			t.Errorf("bonus %v: strong shirt over the set = %v, want %v", tt.bonus, got, tt.want)
		}
		b = newSetBrain(t, nil, append([]Item{wornAt(1, strongShirt, partChest), carried(11, setChest, partChest)}, set...)...)
		b.persona.Gear.SetBonus = tt.bonus
		w = b.worn()
		if got := b.upgrade(b.world.Inventory.Items[11], &w); got == tt.want {
			t.Errorf("bonus %v: set chest over the strong shirt = %v, want %v", tt.bonus, got, !tt.want)
		}
	}
}

// TestGearLoopGuard checks the take-off guard (#944): once the gear errand
// took the Mithril Breastplate off for the Brigandine Tunic, a comparison
// that flips with nothing changed (here the persona's weights) does not put
// it back: the rule stops matching and warns once, naming both templates.
// A level, a class or a carried piece changed frees it, for one swap.
func TestGearLoopGuard(t *testing.T) {
	looted := loopItem(21, mithrilHelmet, false)
	for _, tt := range []struct {
		name   string
		change func(b *Brain, at time.Time)
		back   bool
	}{
		{name: "nothing changed: held", change: func(*Brain, time.Time) {}},
		{name: "a level gained", change: func(b *Brain, _ time.Time) { b.world.Self.Level++ }, back: true},
		{name: "a class changed", change: func(b *Brain, _ time.Time) { b.world.Self.ClassID = 5 }, back: true},
		{name: "a piece looted", change: func(b *Brain, at time.Time) {
			b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: looted}}}, at)
		}, back: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := loopBrain(t, 4, false, loopItem(1, mithrilPlate, true), loopItem(11, brigandineTunic, false),
				loopItem(2, mithrilGaiters, true), loopItem(3, bronzeHelmet, true), loopItem(4, kiteShield, true))
			var logs bytes.Buffer
			b.log = slog.New(slog.NewTextHandler(&logs, nil))
			used, at := settle(t, b, t0, 1)
			if len(used) != 1 || used[0] != 11 {
				t.Fatalf("used %v, want the Brigandine Tunic (11) once", used)
			}
			// The flip: P. Def now counts against a piece.
			b.persona.Gear.Classes = []GearClass{{Armor: "HEAVY", Shield: true, Weights: StatWeights{PDef: -1, SDef: 0.05}}}
			if w := b.worn(); !b.upgrade(b.world.Inventory.Items[1], &w) {
				t.Fatal("the flipped weights do not wear the Mithril Breastplate back")
			}
			for range 3 {
				at = at.Add(10 * time.Second)
				if a, ok := b.ruleGear(at); ok {
					t.Fatalf("gear %v after the flip, want the put-back held", a)
				}
			}
			if n := strings.Count(logs.String(), "level=WARN"); n != 1 || !strings.Contains(logs.String(), "template=58 over=352") {
				t.Fatalf("logs %q, want one WARN naming 58 over 352", logs.String())
			}
			tt.change(b, at)
			used, _ = settle(t, b, at, 2)
			if back := len(used) > 0 && used[0] == 1; back != tt.back {
				t.Fatalf("used %v after the change, want the Mithril Breastplate back %v", used, tt.back)
			}
		})
	}
}

// TestGearLoopPairSwap checks that the take-off guard leaves the ring pair
// swap alone (TestLiveGearWear's): with two Magic Rings worn, the lesser
// comes off, the Ring of Knowledge goes on in the freed side, and the ring
// taken off, though it would fill that side too, is no loop to warn of.
func TestGearLoopPairSwap(t *testing.T) {
	b := newSlotsBrain(t, classMysticHuman, wornAt(208, magicRing, partLRFinger), wornAt(209, magicRing, partLRFinger), carried(210, ringOfKnowledge, partLRFinger))
	var logs bytes.Buffer
	b.log = slog.New(slog.NewTextHandler(&logs, nil))
	used, _ := settle(t, b, t0, 2)
	if len(used) != 2 || used[1] != 210 {
		t.Fatalf("used %v, want a Magic Ring off, then the Ring of Knowledge (210)", used)
	}
	if strings.Contains(logs.String(), "level=WARN") || len(b.gear.looped) > 0 {
		t.Errorf("logs %q, held %v: want no loop", logs.String(), b.gear.looped)
	}
}
