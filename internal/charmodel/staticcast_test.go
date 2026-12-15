package charmodel

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestStaticCast checks a static cast's hit, cool and reuse times are the
// skill's own, whatever the caster's speed (cast/controller.go buildPlan),
// and a fusion channel's and a timed signet's are static without the flags.
func TestStaticCast(t *testing.T) {
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	p := Profile{PAtkSpd: 999, MAtkSpd: 999}
	sk := datapack.Skill{Type: "PDAM", HitTime: ms(900), CoolTime: ms(600), ReuseDelay: ms(6000)}
	hitStatic, reuseStatic, fusion, signet := sk, sk, sk, sk
	hitStatic.StaticHitTime = true
	reuseStatic.StaticReuse = true
	fusion.Type = "FUSION"
	signet.Type = "SIGNET_CASTTIME"
	tests := []struct {
		name         string
		s            datapack.Skill
		cast, period time.Duration
	}{
		{"scaled", sk, ms(700), ms(2000)},
		{"static hit time", hitStatic, ms(1500), ms(2000)},
		{"static reuse", reuseStatic, ms(700), ms(6000)},
		{"fusion", fusion, ms(1500), ms(6000)},
		{"signet", signet, ms(1500), ms(6000)},
	}
	for _, tt := range tests {
		a := Attack{Power: 1, Shot: Soulshot}.Timed(tt.s)
		if got := castTime(p, a); got != tt.cast {
			t.Errorf("%s: castTime = %v, want %v", tt.name, got, tt.cast)
		}
		if got := castPeriod(p, a); got != tt.period {
			t.Errorf("%s: castPeriod = %v, want %v", tt.name, got, tt.period)
		}
		heal := Heal{HitTime: a.HitTime, CoolTime: a.CoolTime, Reuse: a.Reuse, StaticHitTime: a.StaticHitTime, StaticReuse: a.StaticReuse}
		if got := HealPeriod(p, heal); got != tt.period {
			t.Errorf("%s: HealPeriod = %v, want %v", tt.name, got, tt.period)
		}
	}
}
