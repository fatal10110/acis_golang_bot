package botclient

import (
	"maps"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Made-up sets of the spot set tests (#1040), the archer and dagger rows'
// two in small: the STR set (Plated Leather's +4 STR, -1 CON) and the
// evasion set (Mithril Light's evasion and max HP), each a chest and legs
// of the class's armor kind with the same P. Def; and two chests of no set
// of that kind, a plain one a little harder and a heavy one much harder.
const (
	strChest     int32 = 92101
	strLegs      int32 = 92102
	evaChest     int32 = 92103
	evaLegs      int32 = 92104
	plainChest   int32 = 92105
	heavyChest   int32 = 92106
	skillStrSet  int32 = 93101
	skillEvaSet  int32 = 93102
	spotSetLevel       = 20
)

// The spots of the spot set tests, by index in the registry.
const (
	spotHarmless = iota
	spotDeadly
	spotNear
)

// spotSetMob is a level 20 monster of a spot set test hitting with P. Atk
// pAtk, count of it spawned.
func spotSetMob(npc int32, pAtk float64, count int) datapack.Mob {
	return datapack.Mob{NPCID: npc, Level: spotSetLevel, Count: count, Combat: datapack.Combat{
		HP: 150, PAtk: pAtk, PDef: 20, MDef: 50, AtkSpd: 250, Crit: 4, STR: 40, CON: 43, DEX: 30, INT: 21, WIT: 20, MEN: 20,
	}}
}

// newSpotSetBrain is a level 20 human fighter in its Damage role carrying
// items, its gear valued by the model (newModelBrain) with the STR and
// evasion sets in the travel map, and three spots: harmless (monsters with
// no P. Atk), deadly (hard hitters) and near, whose monsters hit with
// nearPAtk.
func newSpotSetBrain(t *testing.T, nearPAtk float64, items ...Item) *Brain {
	t.Helper()
	b := newModelBrain(t, 0, spotSetLevel, RoleDamage, nil, nil, items...)
	m := b.cfg.Travel
	kind := b.gearClass().Armor
	tmpl := maps.Clone(modelItems)
	for _, p := range []struct {
		id   int32
		part string
		pDef float64
	}{{strChest, "chest", 40}, {strLegs, "legs", 25}, {evaChest, "chest", 40}, {evaLegs, "legs", 25}, {plainChest, "chest", 44}, {heavyChest, "chest", 80}} {
		tmpl[p.id] = datapack.Item{ID: p.id, Type: "Armor", BodyPart: p.part, Kind: kind, Price: 2000, Stats: datapack.Stats{PDef: p.pDef}}
	}
	sets := maps.Clone(modelSets)
	sets[strChest] = datapack.ArmorSet{Name: "STR Set", Chest: strChest, Legs: strLegs, SkillID: skillStrSet}
	sets[evaChest] = datapack.ArmorSet{Name: "Evasion Set", Chest: evaChest, Legs: evaLegs, SkillID: skillEvaSet}
	m.gear, m.shopGear = indexGear(tmpl, m.cheapest)
	m.sets, m.setPieces = indexSets(sets, m.gear)
	m.setSkills = indexSetSkills(sets)
	m.skills = maps.Clone(modelSkills)
	m.skills[datapack.SkillRef{ID: skillStrSet, Level: 1}] = datapack.Skill{OperateType: "PASSIVE", Funcs: []datapack.StatFunc{
		{Op: "add", Stat: "STR", Value: 4}, {Op: "sub", Stat: "CON", Value: 1},
	}}
	m.skills[datapack.SkillRef{ID: skillEvaSet, Level: 1}] = datapack.Skill{OperateType: "PASSIVE", Funcs: []datapack.StatFunc{
		{Op: "add", Stat: "rEvas", Value: 4}, {Op: "add", Stat: "maxHp", Value: 80},
	}}
	b.cfg.Spots = NewSpotRegistry([]datapack.Spot{
		spotHarmless: {Maker: "harmless", Monsters: []datapack.Mob{spotSetMob(90001, 0, 6)}},
		spotDeadly:   {Maker: "deadly", Monsters: []datapack.Mob{spotSetMob(90002, 400, 4), spotSetMob(90003, 300, 2)}},
		spotNear:     {Maker: "near", Monsters: []datapack.Mob{spotSetMob(90004, nearPAtk, 5)}},
	}, 1)
	return b
}

// farm puts b at spot i, held.
func farm(b *Brain, i int) { b.spot = spotVisit{idx: i, held: true} }

// setItems are the pieces of the set of chest and legs, objects base and
// base+1, worn when worn is set.
func setItems(base, chest, legs int32, worn bool) []Item {
	return []Item{
		{ObjectID: base, TemplateID: chest, Count: 1, BodySlot: bodyParts["chest"], Equipped: worn},
		{ObjectID: base + 1, TemplateID: legs, Count: 1, BodySlot: bodyParts["legs"], Equipped: worn},
	}
}

// setOn is the worn arrangement of b's chest and legs.
func setOn(b *Brain, chest, legs int32) worn {
	var w worn
	m := b.cfg.Travel
	for i, id := range []int32{chest, legs} {
		part := m.gear[id].part
		w[slotOf(part)] = Item{ObjectID: 700 + int32(i), TemplateID: id, Count: 1, BodySlot: part, Equipped: true}
	}
	return w
}

// TestSpotSetPick checks #1040's first acceptance: a bot carrying both
// sets wears the STR set at a harmless spot and the evasion set at a deadly
// one, the one its spot's monsters value higher; with no spot yet, the
// reference monster's (evasion, as before), and after it leaves a spot,
// the last one it farmed.
func TestSpotSetPick(t *testing.T) {
	both := append(setItems(501, strChest, strLegs, false), setItems(511, evaChest, evaLegs, false)...)
	tests := []struct {
		name  string
		spot  int // -1 for none
		leave bool
		want  int32
	}{
		{"harmless spot", spotHarmless, false, strChest},
		{"deadly spot", spotDeadly, false, evaChest},
		{"no spot: the reference monster", -1, false, evaChest},
		{"left the harmless spot", spotHarmless, true, strChest},
		{"left the deadly spot", spotDeadly, true, evaChest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newSpotSetBrain(t, 10, both...)
			if tt.spot >= 0 {
				farm(b, tt.spot)
				b.setValuer()
			}
			if tt.leave {
				b.spot = spotVisit{}
			}
			var naked worn
			plan, ok := b.wearSet(&naked)
			if !ok || plan.pieces[slotBody] != tt.want || plan.missing[slotBody] {
				t.Fatalf("wears chest %d (ok %v, missing %v), want %d", plan.pieces[slotBody], ok, plan.missing[slotBody], tt.want)
			}
			// The gear errand wears the set's pieces (upgrade, beatsBy), the
			// other set's none.
			for _, it := range both {
				if got, want := b.upgrade(it, &naked), it.TemplateID == tt.want || it.TemplateID == tt.want+1; got != want {
					t.Errorf("upgrade(%d) = %v, want %v", it.TemplateID, got, want)
				}
			}
		})
	}
}

// TestSpotSetBand checks the hysteresis (setSwapBand): wearing one set
// whole and carrying the other, the bot keeps the worn one at a spot where
// the other gains, but no more than the band, and takes the other where it
// gains past it, either way.
func TestSpotSetBand(t *testing.T) {
	tests := []struct {
		name     string
		wearsStr bool
		spot     int
		nearPAtk float64
		swap     bool
	}{
		{"STR set at a spot the evasion set wins inside the band", true, spotNear, 10, false},
		{"evasion set at a spot the STR set wins inside the band", false, spotNear, 7, false},
		{"STR set at the deadly spot", true, spotDeadly, 10, true},
		{"evasion set at the harmless spot", false, spotHarmless, 10, true},
		{"STR set at the harmless spot", true, spotHarmless, 10, false},
		{"evasion set at the deadly spot", false, spotDeadly, 10, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			on, off := [2]int32{evaChest, evaLegs}, [2]int32{strChest, strLegs}
			if tt.wearsStr {
				on, off = off, on
			}
			b := newSpotSetBrain(t, tt.nearPAtk, append(setItems(501, on[0], on[1], true), setItems(511, off[0], off[1], false)...)...)
			farm(b, tt.spot)
			w := b.worn()
			other := setOn(b, off[0], off[1])
			gain := b.armorGain(&other, &w)
			if tt.spot == spotNear && (gain <= 0 || gain > setSwapBand) {
				t.Fatalf("the carried set gains %v over the worn one, want inside (0, %v]", gain, setSwapBand)
			}
			plan, ok := b.wearSet(&w)
			if got := ok && plan.pieces[slotBody] == off[0]; got != tt.swap {
				t.Errorf("swaps to chest %d: %v (plan %d, ok %v), want %v; gain %v", off[0], got, plan.pieces[slotBody], ok, tt.swap, gain)
			}
			if got := b.upgrade(b.world.Inventory.Items[511], &w); got != tt.swap {
				t.Errorf("upgrade(carried chest) = %v, want %v", got, tt.swap)
			}
		})
	}
}

// TestSpotSetModel checks the set model's life (setValuer): the gear model
// itself with no spot; one valued against the spot's monsters, the same
// while the spot holds, so the plan cache's key (planInputsOf) holds too,
// and a new one, a new plan key and a new gear stamp at another spot.
func TestSpotSetModel(t *testing.T) {
	b := newSpotSetBrain(t, 10)
	ref := b.valuer()
	if ref == nil || b.setValuer() != ref {
		t.Fatalf("set model without a spot is not the gear model")
	}
	st0, key0 := b.gearStamp(), b.planInputsOf(0).key
	farm(b, spotHarmless)
	v := b.setValuer()
	if v == ref || len(v.mobs) != 1 || v.mobs[0].n != 6 {
		t.Fatalf("set model at the harmless spot = %p (gear model %p), mobs %+v", v, ref, v.mobs)
	}
	if len(ref.mobs) != 0 {
		t.Fatalf("the gear model took the spot's monsters: %+v", ref.mobs)
	}
	key := b.planInputsOf(0).key
	if b.setValuer() != v || b.planInputsOf(0).key != key || key == key0 || b.gearStamp() == st0 {
		t.Fatalf("set model or plan key not kept at the same spot, or the stamp kept from no spot")
	}
	st := b.gearStamp()
	farm(b, spotDeadly)
	if d := b.setValuer(); d == v || len(d.mobs) != 2 || b.planInputsOf(0).key == key || b.gearStamp() == st {
		t.Fatalf("set model, plan key or gear stamp kept at another spot")
	}
}

// TestSpotSetGearLoop checks the gear errand end to end: wearing the
// evasion set and carrying the STR set, the bot uses a STR set piece at the
// harmless spot and nothing at the deadly one.
func TestSpotSetGearLoop(t *testing.T) {
	for _, tt := range []struct {
		spot int
		use  bool
	}{{spotHarmless, true}, {spotDeadly, false}} {
		b := newSpotSetBrain(t, 10, append(setItems(501, evaChest, evaLegs, true), setItems(511, strChest, strLegs, false)...)...)
		farm(b, tt.spot)
		a, ok := b.ruleGear(t0)
		if got := ok && (a.object == 511 || a.object == 512); got != tt.use {
			t.Errorf("spot %d: ruleGear = %+v, %v; want a STR set piece used %v", tt.spot, a, ok, tt.use)
		}
	}
}
