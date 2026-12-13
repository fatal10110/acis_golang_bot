package charmodel

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestMonsterBowReuse checks a monster's bow reuse reaches its profile
// (#1035) and, through swingInterval, the time it takes to kill: the
// server waits the reuse out after each of its shots, scaled by its attack
// speed (attack/controller.go scaledBowReuse).
func TestMonsterBowReuse(t *testing.T) {
	target := Profile{MaxHP: 2000, PDef: 300, Evasion: 30}
	for _, tt := range []struct {
		name  string
		reuse time.Duration
		swing time.Duration
	}{
		{"no bow", 0, 1830 * time.Millisecond},
		{"fast bow", 820 * time.Millisecond, (1831 + 1036) * time.Millisecond},
		{"bow", 1500 * time.Millisecond, (1831 + 1895) * time.Millisecond},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n := npc(24, 120, datapack.Combat{HP: 800, PAtk: 100, PDef: 120, MDef: 90, AtkSpd: 249, Crit: 4, BowReuse: tt.reuse})
			p := Monster(n)
			if p.BowReuse != tt.reuse {
				t.Fatalf("BowReuse = %v, want %v", p.BowReuse, tt.reuse)
			}
			plain := n
			plain.Combat.BowReuse = 0
			// The monster attacks at 273: 1831 ms, a swing 2 x 915; a bow
			// shot then waits its reuse x 345 / 273 in whole ms.
			want := tt.swing
			if got := swingInterval(p); got != want {
				t.Errorf("swingInterval = %v, want %v", got, want)
			}
			with, without := TimeToDie(target, p), TimeToDie(target, Monster(plain))
			if tt.reuse > 0 && with <= without {
				t.Errorf("TimeToDie with the bow %v, without %v; want longer", with, without)
			}
			if tt.reuse == 0 && with != without {
				t.Errorf("TimeToDie %v, want %v", with, without)
			}
		})
	}
}
