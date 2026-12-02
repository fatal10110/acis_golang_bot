package charmodel

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSkillDamagePvP checks a physical skill's PvP cast as the server
// deals it to a player (#1001): a blow lands on its landing roll from the
// front (BlowLandRate), divides by 70 instead of 77 (formulas/damage.go
// BlowDamage, IsPvP) and takes pvpPhysSkillsDmg as its PvPMul; a blow and
// a physical skill crit on their STR-scaled critical rate (SkillCritRate),
// doubling the damage; a magic skill is priced as before.
//
// P.Atk 100, DEX 35 (a blow of base 200 lands 46 %), STR 40 (a critical of
// base 15 rolls 18 %).
func TestSkillDamagePvP(t *testing.T) {
	p := Profile{PAtk: 100, DEX: 35, STR: 40, MAtk: 100}
	bonus := map[string]float64{"pvpPhysSkillsDmg": 1.1, "pvpMagicalDmg": 1.2}
	blow := datapack.Skill{Type: "BLOW", Power: 1000, BaseLandRate: 200, HitTime: time.Second, ReuseDelay: 10 * time.Second}
	critBlow := blow
	critBlow.BaseCritRate = 15
	pdam := datapack.Skill{Type: "PDAM", Power: 100, HitTime: time.Second, ReuseDelay: 10 * time.Second}
	critPdam := pdam
	critPdam.BaseCritRate = 15
	noLand := blow
	noLand.BaseLandRate = 0
	tests := []struct {
		name   string
		f      Fighter
		s      datapack.Skill
		target Profile
		want   float64
	}{
		// (100 + 1000) x 70 / 70 = 1100, landing 46 %.
		{"blow", Fighter{Profile: p}, blow, Profile{PDef: 70}, 506},
		// Against P.Def 77 the divisor 70 still holds: 1000 landing 46 %.
		{"blow divisor 70", Fighter{Profile: p}, blow, Profile{PDef: 77}, 460},
		// A soulshot doubles P.Atk: 1200 landing 46 %.
		{"blow soulshot", Fighter{Profile: p, Shot: Soulshot}, blow, Profile{PDef: 70}, 552},
		// pvpPhysSkillsDmg 1.1: 1210 landing 46 %.
		{"blow bonus", Fighter{Profile: p, Mul: bonus}, blow, Profile{PDef: 70}, 556.6},
		// A critical of 18 % doubles it: 506 x 1.18.
		{"blow critical", Fighter{Profile: p}, critBlow, Profile{PDef: 70}, 597.08},
		// A blow of no landing rate never lands.
		{"blow never lands", Fighter{Profile: p}, noLand, Profile{PDef: 70}, 0},
		// A physical skill keeps 77: (100 + 100) x 77 / 77.
		{"pdam", Fighter{Profile: p}, pdam, Profile{PDef: 77}, 200},
		// Its critical of 18 % and pvpPhysSkillsDmg: 200 x 1.1 x 1.18.
		{"pdam critical bonus", Fighter{Profile: p, Mul: bonus}, critPdam, Profile{PDef: 77}, 259.6},
		// Magic unchanged: 91 x sqrt(100) / 91 x 10 x 1.2.
		{"magic", Fighter{Profile: p, Mul: bonus}, datapack.Skill{Type: "MDAM", Magic: true, Power: 10}, Profile{MDef: 91}, 120},
		// A skill type that deals no damage.
		{"buff", Fighter{Profile: p}, datapack.Skill{Type: "BUFF", Power: 100}, Profile{PDef: 77}, 0},
	}
	for _, tt := range tests {
		got := SkillDamage(tt.f, tt.s, Fighter{Profile: tt.target})
		if math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: SkillDamage = %v, want %v", tt.name, got, tt.want)
		}
	}
}
