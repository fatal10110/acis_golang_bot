package charmodel

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSwingInterval checks a bow shot waits the bow's reuse scaled by
// attack speed after its attack time (attack/controller.go DoAttack, the
// WeaponBow case, and formulas.BowReuse: reuse*345/speed in whole speed
// points, whole milliseconds), and any other weapon swings in two whole
// halves of it (formulas.SwingTiming) (#1018).
func TestSwingInterval(t *testing.T) {
	tests := []struct {
		name string
		p    Profile
		want time.Duration
	}{
		// 500000/333 = 1501 ms, a swing 2 x 750.
		{"no bow", Profile{PAtkSpd: 333}, 1500 * time.Millisecond},
		// 500000/345 = 1449 ms, then 1500 ms at the base speed.
		{"bow at the base speed", Profile{PAtkSpd: 345, BowReuse: 1500 * time.Millisecond}, 1449*time.Millisecond + 1500*time.Millisecond},
		// Bow of Peril's 293: 1706 ms, then 1500 x 345 / 293 = 1766 ms.
		{"bow of peril", Profile{PAtkSpd: 293, BowReuse: 1500 * time.Millisecond}, (1706 + 1766) * time.Millisecond},
		// A calibrated speed counts in whole points, as the server's.
		{"fractional speed", Profile{PAtkSpd: 293.9, BowReuse: 1500 * time.Millisecond}, (1706 + 1766) * time.Millisecond},
		// A faster bow shortens the reuse in proportion: 690 halves it.
		{"fast bow", Profile{PAtkSpd: 690, BowReuse: 820 * time.Millisecond}, AttackInterval(690) + 410*time.Millisecond},
	}
	for _, tt := range tests {
		if got := swingInterval(tt.p); got != tt.want {
			t.Errorf("%s: swingInterval = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestModelBowReuse checks the profile carries the worn bow's reuse, no
// other weapon's, and keeps it through calibration.
func TestModelBowReuse(t *testing.T) {
	bow := datapack.Item{Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Reuse: 1500 * time.Millisecond, Stats: datapack.Stats{PAtk: 400, PAtkSpd: 293}}
	odd := datapack.Item{Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Reuse: 1500 * time.Millisecond}
	tests := []struct {
		name string
		worn []datapack.Item
		want time.Duration
	}{
		{"bow", []datapack.Item{bow}, 1500 * time.Millisecond},
		{"sword with a reuse", []datapack.Item{odd}, 0},
		{"unarmed", nil, 0},
	}
	for _, tt := range tests {
		p := Model(Build{Class: humanFighter, Level: 40, Worn: tt.worn})
		if p.BowReuse != tt.want {
			t.Errorf("%s: BowReuse = %v, want %v", tt.name, p.BowReuse, tt.want)
		}
		reported := p
		reported.PAtkSpd, reported.BowReuse = p.PAtkSpd*1.2, 0
		if got := Calibrate(p, reported).Apply(p).BowReuse; got != tt.want {
			t.Errorf("%s: calibrated BowReuse = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestTimeToKillBow checks an archer's plain shots and the shots in a
// physical skill's reuse gap are timed at the bow's swing interval: at
// speed 345 a 1 s bow reuse makes it 2449 ms, not the swing's 1448 (2 x 724
// of 1449).
func TestTimeToKillBow(t *testing.T) {
	sword := Profile{PAtk: 100, PAtkSpd: 345, Accuracy: 5}
	bow := sword
	bow.BowReuse = time.Second
	// 98 a hit: 10 hits.
	target := Profile{MaxHP: 980, PDef: 77}
	if got, want := TimeToKill(sword, Attack{}, target), 10*1448*time.Millisecond; got != want {
		t.Errorf("sword: TimeToKill = %v, want %v", got, want)
	}
	if got, want := TimeToKill(bow, Attack{}, target), 10*2449*time.Millisecond; got != want {
		t.Errorf("bow: TimeToKill = %v, want %v", got, want)
	}
	// A 1 s cast of 965 ms and a 10 s reuse of 9652 ms leave 8687 ms of
	// shots.
	shot := Attack{Power: 100, HitTime: time.Second, Reuse: 10 * time.Second}
	if got, want := meleeGap(bow, shot), 8687.0/2449; math.Abs(got-want) > 1e-9 {
		t.Errorf("bow: meleeGap = %v, want %v", got, want)
	}
	if got, want := meleeGap(sword, shot), 8687.0/1448; math.Abs(got-want) > 1e-9 {
		t.Errorf("sword: meleeGap = %v, want %v", got, want)
	}
}

// TestBowSwingPvP checks the PvP side times a bow's plain shots at its
// swing interval: the plain fill of play and the hits CastBreakOdds counts.
func TestBowSwingPvP(t *testing.T) {
	sword := Fighter{Profile: Profile{PAtk: 200, PAtkSpd: 345}}
	bow := sword
	bow.Profile.BowReuse = time.Second
	caster := Fighter{Profile: Profile{PDef: 100}, MEN: 39}
	hit := CastBreakChance(hitDamage(bow.Profile, Attack{}, caster.Profile), caster.MEN)
	if got := CastBreakOdds(bow, caster, 2448*time.Millisecond); got != 0 {
		t.Errorf("bow inside 2448 ms: CastBreakOdds = %v, want 0", got)
	}
	if got := CastBreakOdds(bow, caster, 2449*time.Millisecond); math.Abs(got-hit) > 1e-9 {
		t.Errorf("bow inside 2449 ms: CastBreakOdds = %v, want %v", got, hit)
	}
	if got := CastBreakOdds(sword, caster, 2448*time.Millisecond); math.Abs(got-hit) > 1e-9 {
		t.Errorf("sword inside 2448 ms: CastBreakOdds = %v, want %v", got, hit)
	}
	want := hitDamage(bow.Profile, Attack{}, caster.Profile) / 2.449
	if got := play(bow, caster, nil); math.Abs(got.dps-want) > 1e-9 {
		t.Errorf("bow: play dps = %v, want %v", got.dps, want)
	}
}
