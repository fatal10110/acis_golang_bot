package charmodel

import (
	"testing"
	"time"
)

// TestBlowRates checks a blow's landing rate from the front
// (BlowSucceeds: base*2*DEXBonus, capped at 800) and a physical skill's
// critical rate (PhysicalSkillCrit: base*10*STRBonus): DEX 35 1.15, STR 40
// 1.2, STR 44 1.38.
func TestBlowRates(t *testing.T) {
	for _, tt := range []struct {
		name string
		got  float64
		want float64
	}{
		{"deadly blow at DEX 35", BlowLandRate(Profile{DEX: 35}, Attack{LandRate: 200}), 460},
		{"capped", BlowLandRate(Profile{DEX: 35}, Attack{LandRate: 500}), 800},
		{"no base rate never lands", BlowLandRate(Profile{DEX: 35}, Attack{}), 0},
		{"critical at STR 40", SkillCritRate(15, 40), 180},
		{"critical at STR 44", SkillCritRate(15, 44), 207},
		{"no base critical", SkillCritRate(0, 44), 0},
		{"capped critical", SkillCritRate(200, 44), 1000},
	} {
		if d := tt.got - tt.want; d < -1e-9 || d > 1e-9 {
			t.Errorf("%s: %v, want %v", tt.name, tt.got, tt.want)
		}
	}
}

// TestBlowDamage checks a landed blow's damage (formulas/damage.go
// BlowDamage, from the front, no critical damage stats): a soulshot
// doubles P. Atk, not the power, and a blow deals at least 1.
func TestBlowDamage(t *testing.T) {
	for _, tt := range []struct {
		name             string
		pAtk, power, def float64
		shot             bool
		want             float64
	}{
		{"plain", 100, 1000, 77, false, 1100},
		{"soulshot", 100, 1000, 77, true, 1200},
		{"floor", 0, 0, 77, false, 1},
		{"no P. Def", 100, 0, 0, false, 7700},
	} {
		if got := BlowDamage(tt.pAtk, tt.power, tt.def, tt.shot); got != tt.want {
			t.Errorf("%s: BlowDamage = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestTimeToKillSkills checks a physical skill's kill time with its
// critical and a blow's with its landing roll: STR speeds a skill that
// crits, DEX a blow, and a blow that never lands never kills. Each skill's
// cast time is its reuse, so no melee hit fits between two casts and the
// skill is priced alone (skillmelee_test.go prices the reuse gap).
func TestTimeToKillSkills(t *testing.T) {
	target := Profile{MaxHP: 5060, PDef: 77}
	blow := Attack{Blow: true, Power: 1000, LandRate: 200, HitTime: 10 * time.Second, Reuse: 10 * time.Second}
	strike := Attack{Power: 100, CritRate: 15, HitTime: 10 * time.Second, Reuse: 10 * time.Second}
	tests := []struct {
		name   string
		p      Profile
		a      Attack
		target Profile
		want   time.Duration
	}{
		// 1100 landing 46 %: 506 a cast, 10 casts 10 s apart.
		{"blow", Profile{PAtk: 100, PAtkSpd: 333, DEX: 35}, blow, target, 100 * time.Second},
		// a blow with no landing rate.
		{"blow never lands", Profile{PAtk: 100, PAtkSpd: 333, DEX: 35}, Attack{Blow: true, Power: 1000, HitTime: 10 * time.Second, Reuse: 10 * time.Second}, target, never},
		// 200 critical 18 %: 236 a cast, 10 casts.
		{"skill critical", Profile{PAtk: 100, PAtkSpd: 333, STR: 40}, strike, Profile{MaxHP: 2360, PDef: 77}, 100 * time.Second},
		// no critical rate: 200 a cast.
		{"skill no critical", Profile{PAtk: 100, PAtkSpd: 333, STR: 40}, Attack{Power: 100, HitTime: 10 * time.Second, Reuse: 10 * time.Second}, Profile{MaxHP: 2000, PDef: 77}, 100 * time.Second},
	}
	for _, tt := range tests {
		got := TimeToKill(tt.p, tt.a, tt.target)
		if d := got - tt.want; d < -time.Microsecond || d > time.Microsecond {
			t.Errorf("%s: TimeToKill = %v, want %v", tt.name, got, tt.want)
		}
	}
}
