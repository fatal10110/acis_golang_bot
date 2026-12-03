package charmodel

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDualSwingInterval checks a dual sword's or dual fists' swing is timed
// at its finish, three quarters of the attack time in whole milliseconds
// rounded down at each halving (attack/controller.go DoAttack, the
// WeaponDual and WeaponDualFist case: step = ms/2/2, finishAt = 3*step),
// which is when the server starts the next swing (ai/player.go
// PlayerAttack.FinishedAttack); a one-hit swing and a bow keep theirs
// (#1034).
func TestDualSwingInterval(t *testing.T) {
	tests := []struct {
		name string
		p    Profile
		want time.Duration
	}{
		// 500000/325 = 1538 ms: 1538/2/2 = 384, finishing at 1152 ms.
		{"dual at 325", Profile{PAtkSpd: 325, Dual: true}, 1152 * time.Millisecond},
		// 500000/333 = 1501 ms: 1501/2 = 750, /2 = 375, finishing at 1125.
		{"dual fists at 333", Profile{PAtkSpd: 333, Dual: true}, 1125 * time.Millisecond},
		// 500000/400 = 1250 ms: 625, then 312, finishing at 936, not 937.5.
		{"dual at 400", Profile{PAtkSpd: 400, Dual: true}, 936 * time.Millisecond},
		// A calibrated speed counts in whole points: 1538 ms as at 325.
		{"fractional speed", Profile{PAtkSpd: 325.7, Dual: true}, 1152 * time.Millisecond},
		// The 100 ms floor of the attack time, then 50 and 25: 75 ms.
		{"floor", Profile{PAtkSpd: 9000, Dual: true}, 75 * time.Millisecond},
		{"one-hit swing", Profile{PAtkSpd: 325}, 1538 * time.Millisecond},
		{"bow", Profile{PAtkSpd: 345, BowReuse: 1500 * time.Millisecond}, 1449*time.Millisecond + 1500*time.Millisecond},
	}
	for _, tt := range tests {
		if got := swingInterval(tt.p); got != tt.want {
			t.Errorf("%s: swingInterval = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestModelDualSwing checks the profile marks a worn dual sword or dual
// fists, no other weapon, and keeps the mark through calibration.
func TestModelDualSwing(t *testing.T) {
	weapon := func(kind, part string) datapack.Item {
		return datapack.Item{Type: "Weapon", BodyPart: part, Kind: kind, Stats: datapack.Stats{PAtk: 100, PAtkSpd: 325}}
	}
	tests := []struct {
		name string
		worn []datapack.Item
		want bool
	}{
		{"dual swords", []datapack.Item{weapon("DUAL", "lrhand")}, true},
		{"dual fists", []datapack.Item{weapon("DUALFIST", "lrhand")}, true},
		{"sword", []datapack.Item{weapon("SWORD", "rhand")}, false},
		{"bow", []datapack.Item{weapon("BOW", "lrhand")}, false},
		{"fists", []datapack.Item{weapon("FIST", "lrhand")}, false},
		{"unarmed", nil, false},
	}
	for _, tt := range tests {
		p := Model(Build{Class: humanFighter, Level: 40, Worn: tt.worn})
		if p.Dual != tt.want {
			t.Errorf("%s: Dual = %v, want %v", tt.name, p.Dual, tt.want)
		}
		reported := p
		reported.PAtkSpd, reported.Dual = p.PAtkSpd*1.2, false
		if got := Calibrate(p, reported).Apply(p).Dual; got != tt.want {
			t.Errorf("%s: calibrated Dual = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestTimeToKillDual checks a dual wielder's plain swings and the swings
// in a physical skill's reuse gap are timed at the dual swing's finish: at
// speed 345, 1449 ms halves to 724 and 362, so 1086 ms, with the same
// damage a swing (its two half hits). A monster's dual hand speeds its
// kills the same way.
func TestTimeToKillDual(t *testing.T) {
	one := Profile{PAtk: 100, PAtkSpd: 345, Accuracy: 5}
	dual := one
	dual.Dual = true
	// 98 a hit: 10 hits.
	target := Profile{MaxHP: 980, PDef: 77}
	if got, want := TimeToKill(one, Attack{}, target), 10*1449*time.Millisecond; got != want {
		t.Errorf("one-hit: TimeToKill = %v, want %v", got, want)
	}
	if got, want := TimeToKill(dual, Attack{}, target), 10*1086*time.Millisecond; got != want {
		t.Errorf("dual: TimeToKill = %v, want %v", got, want)
	}
	// A 1 s cast of 965 ms and a 10 s reuse of 9652 ms leave 8687 ms of
	// swings.
	shot := Attack{Power: 100, HitTime: time.Second, Reuse: 10 * time.Second}
	if got, want := meleeGap(dual, shot), 8687.0/1086; math.Abs(got-want) > 1e-9 {
		t.Errorf("dual: meleeGap = %v, want %v", got, want)
	}

	n := npc(24, 120, datapack.Combat{HP: 800, PAtk: 100, PDef: 120, MDef: 90, AtkSpd: 249, Crit: 4, Dual: true})
	plain := n
	plain.Combat.Dual = false
	if !Monster(n).Dual || Monster(plain).Dual {
		t.Fatalf("Monster Dual: with a dual hand %v, without %v", Monster(n).Dual, Monster(plain).Dual)
	}
	player := Profile{MaxHP: 2000, PDef: 300, Evasion: 30}
	if with, without := TimeToDie(player, Monster(n)), TimeToDie(player, Monster(plain)); with >= without {
		t.Errorf("TimeToDie by a dual monster %v, one-hit %v; want sooner", with, without)
	}
}
