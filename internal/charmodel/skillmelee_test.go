package charmodel

import (
	"testing"
	"time"
)

// TestTimeToKillSkillMelee checks that a reuse-bound physical skill is
// priced with the melee hits that fit in its reuse gap (#1000): the fighter
// swings its weapon at its attack interval, each hit weighed by its hit
// rate and critical rate and charged with the skill's shot, while the
// skill is on reuse. A skill whose cast time covers its reuse, a magic
// skill and a plain melee hit are priced as before.
//
// P.Atk speed 666: an attack interval of 750 ms, a 1 s cast of 500 ms and
// a 10 s reuse of 5 s, so a gap of 4.5 s holds 6 melee hits. P.Atk 100
// against P.Def 77 with accuracy 5 over evasion 0 (a hit rate held to
// 980 per mille): 98 a melee hit, 200 a cast of power 100.
func TestTimeToKillSkillMelee(t *testing.T) {
	p := Profile{PAtk: 100, PAtkSpd: 666, Accuracy: 5, DEX: 35, MAtk: 100, MAtkSpd: 666}
	strike := Attack{Power: 100, HitTime: time.Second, Reuse: 10 * time.Second}
	tests := []struct {
		name   string
		p      Profile
		a      Attack
		target Profile
		// want is the kill time, casts the casts it takes (actionsToKill,
		// the MP a kill spends).
		want  time.Duration
		casts float64
	}{
		// 200 + 6 x 98 = 788 a period: 10 periods of 5 s, not 39.4.
		{"skill with melee", p, strike, Profile{MaxHP: 7880, PDef: 77}, 50 * time.Second, 10},
		// A soulshot charges both: 304 + 6 x 196 = 1480.
		{"soulshot", p, Attack{Power: 100, HitTime: time.Second, Reuse: 10 * time.Second, Shot: Soulshot}, Profile{MaxHP: 14800, PDef: 77}, 50 * time.Second, 10},
		// Melee critical 100 per mille: 200 + 6 x 107.8 = 846.8.
		{"melee critical", Profile{PAtk: 100, PAtkSpd: 666, Accuracy: 5, Critical: 100}, strike, Profile{MaxHP: 8468, PDef: 77}, 50 * time.Second, 10},
		// Hit rate 300 per mille (evasion far above accuracy): 200 + 6 x 30 = 380.
		{"melee misses", p, strike, Profile{MaxHP: 3800, PDef: 77, Evasion: 100}, 50 * time.Second, 10},
		// A blow of 1100 landing 46 %: 506 + 588 = 1094.
		{"blow with melee", p, Attack{Blow: true, Power: 1000, LandRate: 200, HitTime: time.Second, Reuse: 10 * time.Second}, Profile{MaxHP: 10940, PDef: 77}, 50 * time.Second, 10},
		// A blow that never lands still leaves the melee: 588 a period.
		{"blow never lands", p, Attack{Blow: true, Power: 1000, HitTime: time.Second, Reuse: 10 * time.Second}, Profile{MaxHP: 5880, PDef: 77}, 50 * time.Second, 10},
		// Cast time 5 s over a reuse of 2.5 s: no gap, the skill alone.
		{"cast covers reuse", p, Attack{Power: 100, HitTime: 10 * time.Second, Reuse: 5 * time.Second}, Profile{MaxHP: 2000, PDef: 77}, 50 * time.Second, 10},
		// Magic: 91 x sqrt(100) / 91 x 10 = 100 every 5 s, no melee.
		{"magic", p, Attack{Magic: true, Power: 10, HitTime: time.Second, Reuse: 10 * time.Second}, Profile{MaxHP: 1000, MDef: 91, PDef: 77}, 50 * time.Second, 10},
		// Plain melee: 80 hits of 750 ms.
		{"melee", p, Attack{}, Profile{MaxHP: 7840, PDef: 77}, 60 * time.Second, 80},
	}
	for _, tt := range tests {
		got := TimeToKill(tt.p, tt.a, tt.target)
		if d := got - tt.want; d < -time.Microsecond || d > time.Microsecond {
			t.Errorf("%s: TimeToKill = %v, want %v", tt.name, got, tt.want)
		}
		if got := actionsToKill(tt.p, tt.a, tt.target); got < tt.casts-1e-9 || got > tt.casts+1e-9 {
			t.Errorf("%s: actionsToKill = %v, want %v", tt.name, got, tt.casts)
		}
	}
}

// TestTimeToKillSkillMeleeFaster checks the gap only ever helps: a
// reuse-bound physical skill kills faster with its melee than alone, by the
// melee hits of the gap.
func TestTimeToKillSkillMeleeFaster(t *testing.T) {
	p := Profile{PAtk: 100, PAtkSpd: 666, Accuracy: 5}
	target := Profile{MaxHP: 7880, PDef: 77}
	withGap := Attack{Power: 100, HitTime: time.Second, Reuse: 10 * time.Second}
	alone := hitDamage(p, withGap, target)
	if got, want := periodDamage(p, withGap, target), alone+6*hitDamage(p, Attack{}, target); got != want {
		t.Fatalf("periodDamage = %v, want %v", got, want)
	}
	if skill, melee := TimeToKill(p, withGap, target), scale(castPeriod(p, withGap), target.MaxHP/alone); skill >= melee {
		t.Fatalf("TimeToKill with melee %v, skill alone %v: want faster", skill, melee)
	}
}
