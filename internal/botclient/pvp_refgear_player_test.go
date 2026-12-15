package botclient

import (
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestRefGearPlayerWeapon checks the reference weapon is the median of the
// weapons a player can get: one a spawned merchant sells, a multisell list
// gives (the list's NPC does not matter) or a recipe makes. The D swords of
// refItems cost 100 to 400: with the 200 one a monster's, the median is the
// 300 one. It leaves m.unworn unset, so shields and jewelry are not filtered here;
// TestRefGearPlayerArmor covers them.
func TestRefGearPlayerWeapon(t *testing.T) {
	m := refTravel()
	m.unwielded = indexUnwielded(m.gear,
		map[int32]bool{refSword1: true},
		[]datapack.Multisell{{Rows: []datapack.MultisellRow{{Products: []datapack.MultisellItem{{ItemID: refSword4, Count: 1}}}}}},
		map[int32]bool{refSword3: true})
	want := []int32{refSwordC, refBigSword, refWand, refSword2, refDagger, refBow}
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(m.unwielded)); !slices.Equal(got, want) {
		t.Errorf("unwielded %v, want %v", got, want)
	}
	items, _ := m.refGear(gearClassOf(defaultGearClasses(), 0), 1)
	var got []int32
	for _, it := range items {
		if slot := slotOf(bodyParts[it.BodyPart]); slot == slotWeapon || slot == slotShield || slot == slotNeck {
			got = append(got, it.ID)
		}
	}
	slices.Sort(got)
	if want := []int32{refSword3, refShield3, refNeck2}; !slices.Equal(got, want) {
		t.Errorf("weapon, shield and necklace %v, want %v", got, want)
	}
}

// shippedMonsterWeapons are weapons of the shipped datapack that only a
// monster holds, graded and priced there like players' ones: the list is
// read from the files, not from the rule under test.
var shippedMonsterWeapons = []int32{
	749,                          // "0", a D big blunt
	2507,                         // Lizardspear
	1376, 1472, 3937, 3938, 3939, // guard poles
	1471, 4028, 5127, 5128, 5130, 5131, 5132, // P. Atk 5 daggers
	5129,                                                             // Doll Knife
	5791, 5792, 5793, 5794, 5795, 5796, 5797, 5798, 5800, 5801, 5802, // Tomb Guards and Savants
	6719, 6722, 6723, // "Monster Only"
}

// TestRefGearPlayerWeaponShipped checks the reference weapon of every
// weapon type at every grade, D to S, is a player's one in the shipped
// datapack (BOT_DATAPACK_XML): none of the known monster weapons, and of at
// least a third of the best P. Atk a player's weapon of the type and grade
// has (#1209).
func TestRefGearPlayerWeaponShipped(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	m, err := shippedTravel()
	if err != nil {
		t.Fatal(err)
	}
	type pool struct {
		kind  string
		grade int32
	}
	best := make(map[pool]float64)
	for id, g := range m.gear {
		if slotOf(g.part) != slotWeapon || g.grade == 0 {
			continue
		}
		p := pool{g.kind, g.grade}
		if _, ok := best[p]; !ok {
			best[p] = 0
		}
		if !slices.Contains(shippedMonsterWeapons, id) {
			best[p] = max(best[p], g.tmpl.Stats.PAtk)
		}
	}
	for _, p := range slices.SortedFunc(maps.Keys(best), func(a, b pool) int {
		if a.kind != b.kind {
			if a.kind < b.kind {
				return -1
			}
			return 1
		}
		return int(a.grade - b.grade)
	}) {
		items, _ := m.refGear(GearClass{Weapons: []string{p.kind}}, p.grade)
		var weapon int32
		var pAtk float64
		for _, it := range items {
			if slotOf(bodyParts[it.BodyPart]) == slotWeapon {
				weapon, pAtk = it.ID, it.Stats.PAtk
			}
		}
		switch {
		case weapon == 0:
			t.Errorf("%s grade %d: no reference weapon", p.kind, p.grade)
		case slices.Contains(shippedMonsterWeapons, weapon):
			t.Errorf("%s grade %d: reference weapon %d %q is a monster's", p.kind, p.grade, weapon, m.gear[weapon].tmpl.Name)
		case 3*pAtk < best[p]:
			t.Errorf("%s grade %d: reference weapon %d %q P. Atk %v, the best %v", p.kind, p.grade, weapon, m.gear[weapon].tmpl.Name, pAtk, best[p])
		}
	}
}
