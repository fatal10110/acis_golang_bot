package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestReportedDualSwing checks the reported profile, which the danger and
// spot models time the bot's own kills with, marks an equipped dual sword
// or dual fists (#1034): UserInfo reports no weapon kind, so it comes from
// the weapon's template.
func TestReportedDualSwing(t *testing.T) {
	const dualID, fistID, swordID = 9001, 9002, 9003
	tests := []struct {
		name   string
		weapon int32
		want   bool
	}{
		{"dual swords", dualID, true},
		{"dual fists", fistID, true},
		{"sword", swordID, false},
		{"unarmed", 0, false},
	}
	for _, tt := range tests {
		b := newGearBrain(t, 0)
		m := b.cfg.Travel
		m.gear[dualID] = gearItem{part: partLRHand, kind: "DUAL", tmpl: datapack.Item{ID: dualID, Type: "Weapon", BodyPart: "lrhand", Kind: "DUAL"}}
		m.gear[fistID] = gearItem{part: partLRHand, kind: "DUALFIST", tmpl: datapack.Item{ID: fistID, Type: "Weapon", BodyPart: "lrhand", Kind: "DUALFIST"}}
		m.gear[swordID] = gearItem{part: partRHand, kind: "SWORD", tmpl: datapack.Item{ID: swordID, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD"}}
		if tt.weapon != 0 {
			b.world.Inventory.Items[77] = Item{ObjectID: 77, TemplateID: tt.weapon, Count: 1, Equipped: true, BodySlot: m.gear[tt.weapon].part}
		}
		if got := b.reported().Dual; got != tt.want {
			t.Errorf("%s: reported Dual = %v, want %v", tt.name, got, tt.want)
		}
	}
	b := newGearBrain(t, 0)
	b.cfg.Travel = nil
	if got := b.reported().Dual; got {
		t.Error("no travel map: reported Dual = true, want false")
	}
}

// The dual weapons a dual row wears for its armed verdicts: GL and BD's
// C-grade Stormbringer*Stormbringer and TY's Fisted Blade at 40, MO's
// D-grade Scallop Jamadhr at 30 (each at attack speed 325).
const (
	stormbringerDual int32 = 2561
	fistedBlade      int32 = 265
	scallopJamadhr   int32 = 262
)

// TestRowDualSetsArmed re-runs the dual rows' set verdicts with their dual
// weapon worn, each swing finishing at three quarters of the attack time
// (#1034), against the shipped datapack in the Damage role. The verdicts
// hold: GL and BD's Full Plate gains against the reference monster and is
// model-chosen against a harmless target; TY's Plated Leather gains
// against both, ahead of Mithril Light against the reference monster; MO's
// Manticore Skin and Reinforced Leather gain against a harmless target and
// are model-chosen against the reference monster.
//
// The numbers (wardrobe score gain, reference monster / harmless target;
// before #1034 in brackets): GL Full Plate 0.193 (0.154); BD Full Plate
// 0.349 (0.349); TY Plated Leather 0.187 / 0.950 (0.143 / 0.732), Mithril
// Light 0.142 (0.113); MO Manticore Skin 1.356 (1.063) and Reinforced
// Leather 1.201 (0.941) against a harmless target.
func TestRowDualSetsArmed(t *testing.T) {
	for _, tt := range []struct {
		name              string
		class, level      int32
		weapon, chest     int32
		refGain, idleGain bool
	}{
		{"GL Full Plate", 2, 40, stormbringerDual, setFullPlate, true, false},
		{"BD Full Plate", 34, 40, stormbringerDual, setFullPlate, true, false},
		{"TY Plated Leather", 48, 40, fistedBlade, setPlatedLeather, true, true},
		{"TY Mithril Light", 48, 40, fistedBlade, setMithrilLight, true, false},
		{"MO Manticore", 47, 30, scallopJamadhr, setManticore, false, true},
		{"MO Reinforced", 47, 30, scallopJamadhr, setReinforced, false, true},
	} {
		ref := shippedSetBonusArmed(t, tt.class, tt.level, RoleDamage, tt.chest, false, 0, tt.weapon)
		harmless := shippedSetBonusArmed(t, tt.class, tt.level, RoleDamage, tt.chest, true, 0, tt.weapon)
		if got := ref > statTieBreakOnly; got != tt.refGain {
			t.Errorf("%s: reference monster gain %v, model gain %v, want %v", tt.name, ref, got, tt.refGain)
		}
		if got := harmless > statTieBreakOnly; got != tt.idleGain {
			t.Errorf("%s: harmless gain %v, model gain %v, want %v", tt.name, harmless, got, tt.idleGain)
		}
		t.Logf("%s: reference monster %.5f, harmless %.5f", tt.name, ref, harmless)
	}
	plated := shippedSetBonusArmed(t, 48, 40, RoleDamage, setPlatedLeather, false, 0, fistedBlade)
	mithril := shippedSetBonusArmed(t, 48, 40, RoleDamage, setMithrilLight, false, 0, fistedBlade)
	if plated <= mithril {
		t.Errorf("TY: Plated Leather gain %v, Mithril Light %v; want Plated Leather ahead", plated, mithril)
	}
}
