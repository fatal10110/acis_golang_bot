package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestKillAttackBlow checks what killAttack carries of a skill's
// critical and landing rolls (#983): a blow its baseLandRate and
// baseCritRate, a physical skill its baseCritRate, a magic skill
// neither.
func TestKillAttackBlow(t *testing.T) {
	tests := []struct {
		name string
		sk   datapack.Skill
		want charmodel.Attack
	}{
		{
			"deadly blow",
			datapack.Skill{Type: "BLOW", Power: 1176, HitTime: 1080 * time.Millisecond, ReuseDelay: 11 * time.Second, MPConsume: 37, BaseLandRate: 200},
			charmodel.Attack{Blow: true, LandRate: 200, Power: 1176, HitTime: 1080 * time.Millisecond, Reuse: 11 * time.Second, MPCost: 37},
		},
		{
			"backstab",
			datapack.Skill{Type: "BLOW", Power: 500, BaseLandRate: 300, BaseCritRate: 15},
			charmodel.Attack{Blow: true, LandRate: 300, CritRate: 15, Power: 500},
		},
		{
			"double shot",
			datapack.Skill{Type: "PDAM", Power: 400, BaseLandRate: 50, BaseCritRate: 15},
			charmodel.Attack{CritRate: 15, Power: 400},
		},
		{
			"wind strike",
			datapack.Skill{Type: "MDAM", Power: 12, BaseCritRate: 15},
			charmodel.Attack{Magic: true, Power: 12},
		},
	}
	for _, tt := range tests {
		got, ok := killAttack(Step{}, tt.sk)
		if !ok || got != tt.want {
			t.Errorf("%s: killAttack = %+v, %v; want %+v", tt.name, got, ok, tt.want)
		}
	}
}

// crystalDagger is the C-grade Crystal Dagger (228), what a level 40
// dagger fights with until its B grade.
const crystalDagger int32 = 228

// TestRowDaggerSetsArmed checks the dagger rows' set verdict with the
// model's blows and skill criticals (#983, owner option c), against the
// shipped datapack at 40 with a Crystal Dagger worn, in the Damage role:
// Plated Leather's +4 STR gains against a harmless target for TH and PW
// (Deadly Blow's damage and the melee hits in its reuse grow with P. Atk),
// but against the level's reference monster Mithril Light's +4 evasion
// gains more for TH, PW and AW, so the bots keep Mithril Light. AW's first damage step at 40 is
// Drain Health (magic), which no STR speeds.
//
// The re-run numbers with the melee hits in Deadly Blow's reuse (#1000;
// wardrobe score gain, TH / PW / AW): against the reference monster Plated
// Leather 0.148 / 0.133 / -0.085 and Mithril Light 0.164 / 0.174 / 0.309;
// against a harmless target Plated Leather 0.499 / 0.443 / 0.00003.
func TestRowDaggerSetsArmed(t *testing.T) {
	for _, class := range []int32{8, 23, 36} {
		plated := shippedSetBonusArmed(t, class, 40, RoleDamage, setPlatedLeather, false, 0, crystalDagger)
		mithril := shippedSetBonusArmed(t, class, 40, RoleDamage, setMithrilLight, false, 0, crystalDagger)
		if mithril <= plated {
			t.Errorf("class %d: Mithril Light gain %v, Plated Leather %v; want Mithril Light ahead", class, mithril, plated)
		}
		harmless := shippedSetBonusArmed(t, class, 40, RoleDamage, setPlatedLeather, true, 0, crystalDagger)
		if gains := harmless > statTieBreakOnly; gains != (class != 36) {
			t.Errorf("class %d: Plated Leather gain against a harmless target %v, model gain %v, want %v", class, harmless, gains, class != 36)
		}
		t.Logf("class %d: reference monster Plated Leather %.5f, Mithril Light %.5f; harmless Plated Leather %.5f", class, plated, mithril, harmless)
	}
}
