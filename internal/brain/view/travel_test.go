package view

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

func knows(w *botclient.World, skills map[int32]int32) {
	w.Skills = make(map[int32]botclient.KnownSkill)
	for id, lvl := range skills {
		w.Skills[id] = botclient.KnownSkill{Level: lvl}
	}
}

func TestSkillLookups(t *testing.T) {
	m := travelMap()
	w := newWorld(t)
	knows(w, map[int32]int32{lureSkill: 1, 28: 1, danceSkill: 1, 999: 1})
	if s, ok := SkillAt(m, danceSkill, 2); !ok || !s.Dance {
		t.Errorf("SkillAt(dance, 2) = %+v %v", s, ok)
	}
	for _, tt := range []struct {
		name string
		m    *botclient.TravelMap
		fn   func(*botclient.TravelMap) bool
		want bool
	}{
		{"SkillAt no entry at that level", m, func(m *botclient.TravelMap) bool { _, ok := SkillAt(m, danceSkill, 1); return ok }, false},
		{"SkillAt without a travel map", nil, func(m *botclient.TravelMap) bool { _, ok := SkillAt(m, danceSkill, 2); return ok }, false},
		{"SkillData at the known level", m, func(m *botclient.TravelMap) bool { _, ok := SkillData(w, m, lureSkill); return ok }, true},
		{"SkillData of a level the datapack lacks", m, func(m *botclient.TravelMap) bool { _, ok := SkillData(w, m, danceSkill); return ok }, false},
		{"SkillData of an unknown skill", m, func(m *botclient.TravelMap) bool { _, ok := SkillData(w, m, 12345); return ok }, false},
		{"MonsterOnly of Lure", m, func(m *botclient.TravelMap) bool { return MonsterOnly(w, m, lureSkill) }, true},
		{"MonsterOnly of Aggression, which lands on a player", m, func(m *botclient.TravelMap) bool { return MonsterOnly(w, m, 28) }, false},
		{"MonsterOnly of a skill with no entry", m, func(m *botclient.TravelMap) bool { return MonsterOnly(w, m, 999) }, false},
		{"MonsterOnly without a travel map", nil, func(m *botclient.TravelMap) bool { return MonsterOnly(w, m, lureSkill) }, false},
	} {
		if got := tt.fn(tt.m); got != tt.want {
			t.Errorf("%s = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestPrices(t *testing.T) {
	m := travelMap()
	for _, tt := range []struct {
		name string
		got  int64
		want int64
	}{
		{"MerchantPays is half", MerchantPays(m, 5000), 500},
		{"MerchantPays of an unpriced one", MerchantPays(m, 1), 0},
		{"BuyPrice at 150 %", int64(BuyPrice(m, 5000, 150)), 1501},
		{"BuyPrice is at least 1", int64(BuyPrice(m, 1, 150)), 1},
		{"BuyPrice of a tiny markup", int64(BuyPrice(m, potionItem, 1)), 1},
		{"BuyPrice caps at the largest int32", int64(BuyPrice(m, 5000, 1<<40)), 1<<31 - 1},
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %d, want %d", tt.name, tt.got, tt.want)
		}
	}
	for _, tt := range []struct {
		name string
		item int32
		want bool
	}{
		{"priced, sold by no spawned merchant", 5000, true},
		{"priced, sold by a spawned merchant", potionItem, false},
		{"unpriced", 1, false},
	} {
		if got := BuyListable(m, tt.item); got != tt.want {
			t.Errorf("BuyListable %s = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestIsShadowAndBows(t *testing.T) {
	m := travelMap()
	if !IsShadow(m, shadowItem) || IsShadow(m, bowItem) || IsShadow(nil, shadowItem) {
		t.Errorf("IsShadow wrong: shadow %v bow %v no map %v", IsShadow(m, shadowItem), IsShadow(m, bowItem), IsShadow(nil, shadowItem))
	}
	if _, ok := m.Arrows()[bowItem]; !ok {
		t.Fatalf("the fixture's bow has no arrows in the travel map: %v", m.Arrows())
	}
	bowOnly, bowAndArrows := newWorld(t), newWorld(t)
	carry(bowOnly, 10, bowItem, 1, true)
	carry(bowAndArrows, 10, bowItem, 1, true)
	carry(bowAndArrows, 11, arrowItem, 50, false)
	bowCarried := newWorld(t)
	carry(bowCarried, 10, bowItem, 1, false)
	bowItemRow := botclient.Item{ObjectID: 10, TemplateID: bowItem}
	for _, tt := range []struct {
		name string
		got  bool
		want bool
	}{
		{"BowEquipped, wielded", BowEquipped(bowOnly, m), true},
		{"BowEquipped, carried only", BowEquipped(bowCarried, m), false},
		{"BowEquipped, no travel map", BowEquipped(bowOnly, nil), false},
		{"BowWaits, no arrows", BowWaits(bowOnly, m, bowItemRow), true},
		{"BowWaits, arrows carried", BowWaits(bowAndArrows, m, bowItemRow), false},
		{"BowWaits, not a bow", BowWaits(bowOnly, m, botclient.Item{TemplateID: shadowItem}), false},
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %v, want %v", tt.name, tt.got, tt.want)
		}
	}
}

func TestSoldNear(t *testing.T) {
	m := travelMap()
	seen := newWorld(t)
	seen.Apply(botclient.NPCInfo{ObjectID: 40, NPCID: merchantNPC, Pos: botclient.Point{X: 50000}}, t0)
	deadSeen := newWorld(t)
	deadSeen.Apply(botclient.NPCInfo{ObjectID: 40, NPCID: merchantNPC, Pos: botclient.Point{X: 50000}, Dead: true}, t0)
	alone := newWorld(t)
	for _, tt := range []struct {
		name  string
		w     *botclient.World
		reach int32
		item  int32
		want  bool
	}{
		{"in sight", seen, 100, potionItem, true},
		{"in sight, another item", seen, 100, 12345, false},
		{"a dead one in sight, spawned far", deadSeen, 100, potionItem, false},
		{"spawned within Reach of where the bot heads", alone, 1000, potionItem, true},
		{"spawned past Reach", alone, 999, potionItem, false},
		{"within Reach but another item", alone, 1000, 12345, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := botclient.DefaultPersona()
			p.Shop.Reach = tt.reach
			if got := SoldNear(tt.w, &p, m, tt.item); got != tt.want {
				t.Errorf("SoldNear = %v, want %v", got, tt.want)
			}
		})
	}
	p := botclient.DefaultPersona()
	p.Shop.Reach = 1000
	if !SoldWithin(&p, m, potionItem, botclient.Point{X: 2000}) || SoldWithin(&p, m, potionItem, botclient.Point{X: 2001}) {
		t.Error("SoldWithin does not stop at Reach from the given point")
	}
}

func TestSupplyPotionAndCures(t *testing.T) {
	m := travelMap()
	w := newWorld(t)
	w.Self.Level = 30
	p := botclient.DefaultPersona()
	p.Potions = []int32{1539, potionItem}
	p.Shop.Reach = 100 // the merchant, spawned 1000 away, is not near
	if got := SupplyPotion(w, &p, m); got != potionItem {
		t.Errorf("SupplyPotion (a spawned merchant sells it) = %d, want %d", got, potionItem)
	}
	p.Potions = []int32{1539}
	if got := SupplyPotion(w, &p, m); got != 0 {
		t.Errorf("SupplyPotion of potions nobody sells = %d, want 0", got)
	}
	if got := SupplyPotion(w, &p, nil); got != 0 {
		t.Errorf("SupplyPotion without a travel map = %d, want 0", got)
	}

	p.Shop.Reach = 2000
	for _, tt := range []struct {
		name  string
		stock int
		level int32
		m     *botclient.TravelMap
		want  []int32
	}{
		{"no cure stock", 0, 30, m, nil},
		{"a low level", 1, cureGreaterLevel - 1, m, []int32{itemAntidote, itemBandage}},
		{"greater cures sold near", 1, cureGreaterLevel, m, []int32{itemAntidote, itemBandage, itemGreaterAntidote}},
		{"no travel map", 1, 30, nil, []int32{itemAntidote, itemBandage}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.Self.Level = tt.level
			p.PvP.CureStock = int32(tt.stock)
			if got := SupplyCures(w, &p, tt.m); !slices.Equal(got, tt.want) {
				t.Errorf("SupplyCures = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestKeepsPvPItem(t *testing.T) {
	w := newWorld(t)
	for _, tt := range []struct {
		name  string
		cures int
		cp    bool
		signs bool
		item  int32
		want  bool
	}{
		{"a cure with stock", 1, false, false, itemBandage, true},
		{"a cure with no stock", 0, true, true, itemAntidote, false},
		{"a CP potion kept", 0, true, false, itemGreaterCPPotion, true},
		{"a CP potion not kept", 1, false, false, itemCPPotion, false},
		{"a seal stone in member mode", 0, false, true, itemRedSealStone, true},
		{"a seal stone otherwise", 1, true, false, itemBlueSealStone, false},
		{"anything else", 1, true, true, 57, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := botclient.DefaultPersona()
			p.PvP.CureStock, p.PvP.KeepCPPotions, p.SevenSigns.Members = int32(tt.cures), tt.cp, nil
			if tt.signs {
				p.SevenSigns.Members = []string{"bot"}
			}
			if got := KeepsPvPItem(w, &p, tt.item); got != tt.want {
				t.Errorf("KeepsPvPItem = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGearClassAndDuals(t *testing.T) {
	var b facts.Build
	b.Kit.Gear = botclient.GearClass{Weapons: []string{kindDual}}
	gc := GearClass(b)
	if !slices.Equal(gc.Weapons, []string{kindDual}) {
		t.Fatalf("GearClass = %+v", gc)
	}
	p := botclient.DefaultPersona()
	p.Gear.Buy, p.Gear.Equip = true, true
	// The fixture's datapack has no dual swords list: the plan ranks none.
	if DualsOn(&p, travelMap(), gc) || DualsOn(&p, nil, gc) {
		t.Error("DualsOn with no dual gear in the map")
	}
	if got := GearClass(facts.Build{}); len(got.Weapons) != 0 {
		t.Errorf("GearClass of an empty build = %+v, want zero", got)
	}
}

func TestSummons(t *testing.T) {
	m := travelMap()
	for _, tt := range []struct {
		name    string
		crystal int32
		known   map[int32]int32
		list    []int32
		want    int32 // skill id, 0 for none
	}{
		{"cast plus one upkeep step carried", 3, map[int32]int32{summonSkill: 1}, []int32{summonSkill}, summonSkill},
		{"the cast alone is not enough", 2, map[int32]int32{summonSkill: 1}, []int32{summonSkill}, 0},
		{"a skill the bot does not know", 9, nil, []int32{summonSkill}, 0},
		{"an XP penalty at the maximum", 9, map[int32]int32{71: 1}, []int32{71}, 0},
		{"the first that qualifies", 3, map[int32]int32{71: 1, summonSkill: 1}, []int32{71, summonSkill}, summonSkill},
		{"not a summon", 9, map[int32]int32{lureSkill: 1}, []int32{lureSkill}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			knows(w, tt.known)
			carry(w, 10, crystalItem, tt.crystal, false)
			if got := SummonFrom(w, m, tt.list); got.ID != tt.want {
				t.Errorf("SummonFrom = %+v, want skill %d", got, tt.want)
			}
		})
	}
	if got := SummonFrom(newWorld(t), nil, []int32{summonSkill}); got.ID != 0 {
		t.Errorf("SummonFrom without a travel map = %+v, want zero", got)
	}
}

// TestBuffDue checks the stack rule: a buff is due unless the patient holds an
// effect of its stack type at an equal or higher order, and a song or dance is
// renewed inside SongRebuffBefore.
func TestBuffDue(t *testing.T) {
	m := travelMap()
	end := func(d time.Duration) time.Time { return t0.Add(d) }
	tests := []struct {
		name   string
		skill  int32
		buffs  botclient.Buffs
		levels map[int32]int32
		want   bool
	}{
		{"nothing held", midBuff, nil, nil, true},
		{"a weaker effect is upgraded", midBuff, botclient.Buffs{weakBuff: end(time.Hour)}, map[int32]int32{weakBuff: 1}, true},
		{"an equal order other skill blocks it", midBuff, botclient.Buffs{midBuff + 100: end(time.Hour)}, nil, true},
		{"a stronger effect blocks it", midBuff, botclient.Buffs{strongBuff: end(time.Hour)}, map[int32]int32{strongBuff: 1}, false},
		{"its own effect, plenty left", midBuff, botclient.Buffs{midBuff: end(time.Hour)}, map[int32]int32{midBuff: 1}, false},
		{"its own effect, ending within RebuffBefore", midBuff, botclient.Buffs{midBuff: end(5 * time.Second)}, map[int32]int32{midBuff: 1}, true},
		{"a skill with no stack type: missing", lureSkill, nil, nil, true},
		{"a skill with no stack type: held", lureSkill, botclient.Buffs{lureSkill: end(time.Hour)}, nil, false},
		{"a dance ending within SongRebuffBefore", danceSkill, botclient.Buffs{danceSkill: end(20 * time.Second)}, nil, true},
		{"a dance with more left", danceSkill, botclient.Buffs{danceSkill: end(40 * time.Second)}, nil, false},
		{"a non-dance with 20 s left", lureSkill, botclient.Buffs{lureSkill: end(20 * time.Second)}, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			knows(w, map[int32]int32{weakBuff: 1, midBuff: 1, strongBuff: 1, lureSkill: 1, danceSkill: 2})
			p := botclient.DefaultPersona()
			p.RebuffBefore, p.SongRebuffBefore = 10*time.Second, 30*time.Second
			if got := BuffDue(w, &p, m, tt.buffs, tt.levels, tt.skill, t0); got != tt.want {
				t.Errorf("BuffDue = %v, want %v", got, tt.want)
			}
		})
	}
	w := newWorld(t)
	knows(w, map[int32]int32{lureSkill: 1})
	if BuffDueWithin(w, m, botclient.Buffs{lureSkill: t0.Add(time.Second)}, nil, lureSkill, 0, t0) {
		t.Error("BuffDueWithin(0) of a buff still running")
	}
	if !BuffDueWithin(w, nil, botclient.Buffs{lureSkill: t0.Add(time.Second)}, nil, lureSkill, 2*time.Second, t0) {
		t.Error("BuffDueWithin without a travel map did not use the margin")
	}
}
