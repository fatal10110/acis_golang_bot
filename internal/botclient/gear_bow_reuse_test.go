package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestReportedBowReuse checks the reported profile, which the danger and
// spot models time the bot's own kills with, carries the equipped bow's
// reuse (#1018): UserInfo reports none, so it comes from the weapon's
// template.
func TestReportedBowReuse(t *testing.T) {
	const bowID, swordID = 9001, 9002
	tests := []struct {
		name   string
		weapon int32
		want   time.Duration
	}{
		{"bow", bowID, 1500 * time.Millisecond},
		{"sword", swordID, 0},
		{"unarmed", 0, 0},
	}
	for _, tt := range tests {
		b := newGearBrain(t, 0)
		m := b.cfg.Travel
		m.gear[bowID] = gearItem{part: partLRHand, kind: "BOW", tmpl: datapack.Item{ID: bowID, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Reuse: 1500 * time.Millisecond}}
		m.gear[swordID] = gearItem{part: partRHand, kind: "SWORD", tmpl: datapack.Item{ID: swordID, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD"}}
		if tt.weapon != 0 {
			b.world.Inventory.Items[77] = Item{ObjectID: 77, TemplateID: tt.weapon, Count: 1, Equipped: true, BodySlot: m.gear[tt.weapon].part}
		}
		if got := b.reported().BowReuse; got != tt.want {
			t.Errorf("%s: reported BowReuse = %v, want %v", tt.name, got, tt.want)
		}
	}
	b := newGearBrain(t, 0)
	b.cfg.Travel = nil
	if got := b.reported().BowReuse; got != 0 {
		t.Errorf("no travel map: reported BowReuse = %v, want 0", got)
	}
}

// The C-grade bows a level 40 archer shoots: a fast bow (attack speed 293,
// reuse 1500 ms) and a long bow (227, 820 ms).
const (
	crystallizedIceBow int32 = 281
	akatLongBow        int32 = 283
)

// TestRowArcherSetsArmed checks the archer rows' set verdicts with a bow
// worn and its reuse timing every shot (#1018), against the shipped
// datapack at 40 in the Damage role, as TestRowDaggerSetsArmed does for the
// daggers. Armed, Plated Leather's +4 STR gains against the reference
// monster and against a harmless target, with the fast bow and the long
// bow; Mithril Light's +4 evasion gains more against the reference monster,
// as it did before the reuse was priced, so the archer rows name it first
// and Plated Leather model-chosen (#1036, owner option A as #983).
//
// The numbers (wardrobe score gain, HK / SR / PR; before #1018 in
// brackets): with a Crystallized Ice Bow, against the reference monster
// Plated Leather 0.072 / 0.066 / 0.070 (0.129 / 0.120 / 0.126) and Mithril
// Light 0.118 / 0.126 / 0.125 (0.186 / 0.199 / 0.197), against a harmless
// target Plated Leather 0.333 / 0.313 / 0.363 (0.576 / 0.547 / 0.630); with
// an Akat Long Bow, Plated Leather 0.105 / 0.097 / 0.100 (0.152 / 0.142 /
// 0.145), Mithril Light 0.133 / 0.140 / 0.140 (0.181 / 0.191 / 0.192),
// harmless Plated Leather 0.528 / 0.496 / 0.562 (0.754 / 0.712 / 0.804).
func TestRowArcherSetsArmed(t *testing.T) {
	for _, class := range []int32{9, 24, 37} {
		for _, bow := range []int32{crystallizedIceBow, akatLongBow} {
			plated := shippedSetBonusArmed(t, class, 40, RoleDamage, setPlatedLeather, false, 0, bow)
			mithril := shippedSetBonusArmed(t, class, 40, RoleDamage, setMithrilLight, false, 0, bow)
			harmless := shippedSetBonusArmed(t, class, 40, RoleDamage, setPlatedLeather, true, 0, bow)
			if plated <= statTieBreakOnly || harmless <= statTieBreakOnly {
				t.Errorf("class %d bow %d: Plated Leather gain %v (reference), %v (harmless); want the model's", class, bow, plated, harmless)
			}
			if mithril <= plated {
				t.Errorf("class %d bow %d: Mithril Light gain %v, Plated Leather %v; want Mithril Light ahead", class, bow, mithril, plated)
			}
			t.Logf("class %d bow %d: reference monster Plated Leather %.5f, Mithril Light %.5f; harmless Plated Leather %.5f", class, bow, plated, mithril, harmless)
		}
	}
}

// TestArcherBowKinds checks the model ranks the long bow above the fast
// bow for an archer at 40 once each shot waits its bow's reuse (#1018):
// the Akat Long Bow (P. Atk 316, speed 227, reuse 820 ms) shoots every
// 2202 + 1246 ms, the Crystallized Ice Bow (220, 293, 1500 ms) every
// 1706 + 1766 ms, so the long bow's P. Atk wins. Without the reuse the fast
// bow won against the reference monster (HK 0.785 to 0.762).
func TestArcherBowKinds(t *testing.T) {
	for _, class := range []int32{9, 24, 37} {
		for _, harmless := range []bool{false, true} {
			b := shippedBrain(t, class, 40, RoleDamage, harmless, 0)
			m := b.cfg.Travel
			v := b.valuer()
			if v == nil {
				t.Fatalf("class %d: no gear model", class)
			}
			value := func(bow int32) float64 {
				var w worn
				w[slotWeapon] = Item{ObjectID: 399, TemplateID: bow, Count: 1, Equipped: true}
				return v.value(m, v.dressed(&w, false, charmodel.NoShot))
			}
			fast, long := value(crystallizedIceBow), value(akatLongBow)
			if long <= fast {
				t.Errorf("class %d harmless %v: Akat Long Bow %v, Crystallized Ice Bow %v; want the long bow ahead", class, harmless, long, fast)
			}
			t.Logf("class %d harmless %v: Crystallized Ice Bow %.5f, Akat Long Bow %.5f", class, harmless, fast, long)
		}
	}
}
