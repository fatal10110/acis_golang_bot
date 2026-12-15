package botclient

import (
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestRefGearPlayerArmor checks the reference armor and jewelry are the
// median of what a player can get (#1292): a piece a spawned merchant
// sells, a multisell list gives, a recipe makes or a non-boss NPC drops or
// spoils. A set counts when every piece does; a piece only a boss drops, or
// a herb category, or nothing, is none.
func TestRefGearPlayerArmor(t *testing.T) {
	m := refTravel()
	sold := make(map[int32]bool)
	for id := range m.gear {
		sold[id] = true
	}
	for _, id := range []int32{refShield1, refShield2, refNeck2, refRing1, refRing2, refLight2Legs, refSword2} {
		delete(sold, id)
	}
	npcs := map[int32]datapack.NPC{
		20001: {Drops: []datapack.DropCategory{
			{Kind: datapack.DropKindSpoil, Drops: []datapack.Drop{{ItemID: refRing1}}},
			{Kind: datapack.DropKindHerb, Drops: []datapack.Drop{{ItemID: refRing2}}},
		}},
		25001: {Drops: []datapack.DropCategory{{Kind: datapack.DropKindDrop, Drops: []datapack.Drop{{ItemID: refNeck2}, {ItemID: refShield1}}}}},
	}
	bosses := map[int32]bool{25001: true}
	multisells := []datapack.Multisell{{Rows: []datapack.MultisellRow{{Products: []datapack.MultisellItem{{ItemID: refShield2, Count: 1}}}}}}
	m.unworn = indexUnworn(m.gear, sold, multisells, nil, npcs, bosses)
	want := []int32{refShield1, refNeck2, refRing2, refLight2Legs}
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(m.unworn)); !slices.Equal(got, want) {
		t.Errorf("unworn %v, want %v: a weapon is never in it, and a piece a spoil, a multisell or a sale gives is not", got, want)
	}
	items, _ := m.refGear(gearClassOf(defaultGearClasses(), 0), 1)
	var got []int32
	for _, it := range items {
		if slotOf(bodyParts[it.BodyPart]) != slotWeapon {
			got = append(got, it.ID)
		}
	}
	slices.Sort(got)
	// The middle set is out for its legs: the two left, the lower one, its
	// set has no shield, so the shields' median (the multisell's) is worn;
	// the necklaces and rings leave one or two pieces.
	want = []int32{refShield2, refLight1, refLight1Legs, refNeck1, refEar, refEar, refRing1, refRing1}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("armor and jewelry %v, want %v", got, want)
	}
}

// shippedUnwornJewelry are pieces of the shipped datapack that no player
// gets, graded and priced there like the others: 936, 874 and 905 are only
// in shop lists no NPC opens, and 6656 is only a grand boss's drop. The
// list is read from the files, not from the rule under test.
var shippedUnwornJewelry = []int32{
	936,  // Necklace of Blessing
	874,  // Earring of Blessing
	905,  // Ring of Blessing
	6656, // Earring of Antharas
}

// TestRefGearPlayerArmorShipped checks the reference armor and jewelry of
// every default build at every grade, D to S, are pieces a player wears in
// the shipped datapack (BOT_DATAPACK_XML): none of the known unobtainable
// ones, and of at least a third of the best M. Def a piece of the slot and
// grade has, which pins the medians the rule moved (#1292).
func TestRefGearPlayerArmorShipped(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	m, err := shippedTravel()
	if err != nil {
		t.Fatal(err)
	}
	type pool struct {
		slot  gearSlot
		grade int32
	}
	best := make(map[pool]float64)
	for id, g := range m.gear {
		if s := slotOf(g.part); (s == slotNeck || s == slotEar || s == slotFinger) && g.grade > 0 && !slices.Contains(shippedUnwornJewelry, id) {
			p := pool{s, g.grade}
			best[p] = max(best[p], g.tmpl.Stats.MDef)
		}
	}
	// The medians of grade B and of the S earring, which the rule moved
	// from 936, 874, 905 and 6656.
	pinned := map[pool]int32{
		{slotNeck, 3}: 922, {slotEar, 3}: 856, {slotFinger, 3}: 891, {slotEar, 5}: 6724,
	}
	seen := make(map[pool]int32)
	// The D sets whose boots or gloves only a monster's drop gives (2422,
	// 2447): a rule blind to drops would move them.
	chests := map[string]int32{"LIGHT": 394, "MAGIC": 436, "HEAVY": 58}
	seenChest := make(map[string]int32)
	for _, gc := range defaultGearClasses() {
		for grade := int32(1); grade <= 5; grade++ {
			items, _ := m.refGear(gc, grade)
			for _, it := range items {
				s := slotOf(bodyParts[it.BodyPart])
				if s == slotWeapon {
					continue
				}
				if slices.Contains(shippedUnwornJewelry, it.ID) {
					t.Errorf("%v %s grade %d: %d %q is no piece a player gets", gc.Weapons, gc.Armor, grade, it.ID, it.Name)
				}
				if m.unworn[it.ID] {
					t.Errorf("%v %s grade %d: %d %q has no source", gc.Weapons, gc.Armor, grade, it.ID, it.Name)
				}
				if s == slotBody && grade == 1 {
					seenChest[gc.Armor] = it.ID
				}
				p := pool{s, grade}
				if s == slotNeck || s == slotEar || s == slotFinger {
					seen[p] = it.ID
					if 3*it.Stats.MDef < best[p] {
						t.Errorf("slot %d grade %d: %d %q M. Def %v, the best %v", s, grade, it.ID, it.Name, it.Stats.MDef, best[p])
					}
				}
			}
		}
	}
	for armor, id := range chests {
		if seenChest[armor] != id {
			t.Errorf("%s grade 1: reference chest %d, want %d", armor, seenChest[armor], id)
		}
	}
	for p, id := range pinned {
		if seen[p] != id {
			t.Errorf("slot %d grade %d: reference piece %d, want %d", p.slot, p.grade, seen[p], id)
		}
	}
}
