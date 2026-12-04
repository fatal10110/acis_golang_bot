package botclient

import (
	"runtime/debug"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Made-up templates of the pair tests: a no-grade sword with soulshot
// room, two earrings and two rings of different M. Def, and a ring the
// travel map does not know.
const (
	pairSword    int32 = 93001
	pairEarHigh  int32 = 93002 // M. Def 13
	pairEarLow   int32 = 93003 // M. Def 9
	pairRingHigh int32 = 93004 // M. Def 11
	pairRingLow  int32 = 93005 // M. Def 7
	pairRingOdd  int32 = 93006 // unknown to the travel map
)

var pairTemplates = map[int32]datapack.Item{
	pairSword:    {ID: pairSword, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 100000, Soulshots: 1, Spiritshots: 1, Stats: datapack.Stats{PAtk: 30, MAtk: 20, PAtkSpd: 379}},
	pairEarHigh:  {ID: pairEarHigh, Type: "Armor", BodyPart: "rear;lear", Price: 900, Stats: datapack.Stats{MDef: 13}},
	pairEarLow:   {ID: pairEarLow, Type: "Armor", BodyPart: "rear;lear", Price: 600, Stats: datapack.Stats{MDef: 9}},
	pairRingHigh: {ID: pairRingHigh, Type: "Armor", BodyPart: "rfinger;lfinger", Price: 800, Stats: datapack.Stats{MDef: 11}},
	pairRingLow:  {ID: pairRingLow, Type: "Armor", BodyPart: "rfinger;lfinger", Price: 500, Stats: datapack.Stats{MDef: 7}},
}

// newPairBrain is newModelBrain for a human fighter at 20 in its Damage
// role, auto shots on, the pair templates and the shipped shot table on its
// travel map, no shot source, and a soulshot stock of Min 100 (shotTarget).
func newPairBrain(t *testing.T, items ...Item) *Brain {
	t.Helper()
	b := newModelBrain(t, classHumanFight, 20, RoleDamage, nil, nil)
	b.persona.AutoShots = true
	b.persona.Shop.Soulshots = ShotStock{Min: 100, Max: 200}
	m := b.cfg.Travel
	for id, g := range indexGearOnly(pairTemplates) {
		m.gear[id] = g
	}
	m.shots, m.weapons = builtinShots, indexWeapons(pairTemplates)
	b.world.Apply(ItemList{Items: items}, t0)
	return b
}

// indexGearOnly is indexGear's gear of templates, none of them sold.
func indexGearOnly(templates map[int32]datapack.Item) map[int32]gearItem {
	gear, _ := indexGear(templates, nil)
	return gear
}

// pairPiece is template id worn, object obj, in body part mask part.
func pairPiece(obj, id int32) Item {
	return wornAt(obj, id, bodyParts[pairTemplates[id].BodyPart])
}

// TestWornPairsNoRecursion reproduces the home run's crash (#1078): a bot
// valued by the gear model, wearing two earrings, two rings and a weapon,
// and carrying a soulshot of that weapon, fewer than its shotTarget and
// sourced nowhere. worn scores the pairs (paired, pieceScore), the score
// charges the weapon (shotIn, shotsBacked), and shotsBacked reads the
// wielded weapon: through worn, that recursed until the stack overflowed.
// The calls run in a goroutine under a small stack limit, so a recursion
// fails fast.
func TestWornPairsNoRecursion(t *testing.T) {
	b := newPairBrain(t,
		pairPiece(1, pairSword),
		pairPiece(2, pairEarHigh), pairPiece(3, pairEarLow),
		pairPiece(4, pairRingHigh), pairPiece(5, pairRingLow),
		shotStack(10, soulshotNoGrade, 1),
	)
	if b.valuer() == nil {
		t.Fatal("no gear model")
	}
	if b.persona.Gear.ShotFactor <= 1 {
		t.Fatalf("shot factor %v, want above 1", b.persona.Gear.ShotFactor)
	}
	wp := b.weaponOf(pairSword)
	if have, target := b.carriedShots(wp), b.shotTarget(wp); have != 1 || target <= 1 {
		t.Fatalf("carried %d of a target %d, want 1 of more", have, target)
	}

	defer debug.SetMaxStack(debug.SetMaxStack(16 << 20))
	type result struct {
		w   worn
		use int32
	}
	done := make(chan result)
	go func() {
		w := b.worn()
		b.ruleShots(t0)
		done <- result{w, b.useShot()}
	}()
	got := <-done
	if got.w[slotWeapon].TemplateID != pairSword {
		t.Errorf("worn weapon %d, want %d", got.w[slotWeapon].TemplateID, pairSword)
	}
	if got.use != soulshotNoGrade {
		t.Errorf("useShot = %d, want %d", got.use, soulshotNoGrade)
	}
}

// TestWornPairs checks the piece of each worn pair worn reports, the one a
// new piece replaces: the lower scoring, whichever object id it has; the
// lower object id between equal ones; and of a known and an unknown piece,
// the known one, the gear errand never replacing what it cannot score. The
// weapon slot is the raw equipment's (rawWorn).
func TestWornPairs(t *testing.T) {
	tests := []struct {
		name       string
		items      []Item
		ear, ring  int32 // object ids worn reports
		shotsCarry int32
	}{
		{
			name:  "lower scoring piece with the higher object id",
			items: []Item{pairPiece(2, pairEarHigh), pairPiece(3, pairEarLow), pairPiece(4, pairRingHigh), pairPiece(5, pairRingLow)},
			ear:   3, ring: 5,
		},
		{
			name:  "lower scoring piece with the lower object id",
			items: []Item{pairPiece(3, pairEarHigh), pairPiece(2, pairEarLow), pairPiece(5, pairRingHigh), pairPiece(4, pairRingLow)},
			ear:   2, ring: 4,
		},
		{
			name:  "equal pieces: the lower object id",
			items: []Item{pairPiece(3, pairEarLow), pairPiece(2, pairEarLow), pairPiece(5, pairRingLow), pairPiece(4, pairRingLow)},
			ear:   2, ring: 4,
		},
		{
			name:  "an unknown ring: the known one",
			items: []Item{pairPiece(2, pairEarHigh), pairPiece(3, pairEarLow), wornAt(4, pairRingOdd, partLRFinger), pairPiece(5, pairRingLow)},
			ear:   3, ring: 5,
		},
		{
			name:  "a free side: no pair",
			items: []Item{pairPiece(2, pairEarHigh), pairPiece(4, pairRingLow)},
		},
		{
			name:  "few carried shots, none sourced",
			items: []Item{pairPiece(2, pairEarHigh), pairPiece(3, pairEarLow), pairPiece(4, pairRingHigh), pairPiece(5, pairRingLow)},
			ear:   3, ring: 5, shotsCarry: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := append([]Item{pairPiece(1, pairSword)}, tt.items...)
			if tt.shotsCarry > 0 {
				items = append(items, shotStack(10, soulshotNoGrade, tt.shotsCarry))
			}
			b := newPairBrain(t, items...)
			w := b.worn()
			if got := w[slotEar].ObjectID; got != tt.ear {
				t.Errorf("earring %d, want %d", got, tt.ear)
			}
			if got := w[slotFinger].ObjectID; got != tt.ring {
				t.Errorf("ring %d, want %d", got, tt.ring)
			}
			if raw := b.rawWorn(); w[slotWeapon] != raw[slotWeapon] || w[slotWeapon].ObjectID != 1 {
				t.Errorf("weapon %+v, want the raw equipment's %+v", w[slotWeapon], raw[slotWeapon])
			}
		})
	}
}
