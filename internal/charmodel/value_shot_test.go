package charmodel

import (
	"math"
	"testing"
	"time"
)

// TestValueShot checks the shot in Value (#1004): a soulshot doubles a
// melee fight's damage; a support's heals are cast with role.Attack.Shot,
// which cuts the cast to 70 % and, for a HEAL, doubles (spiritshot) or
// quadruples (blessed) the M. Atk under its square root
// (formulas/heal.go HealAmount, a mage's scaling).
func TestValueShot(t *testing.T) {
	monster := Profile{MaxHP: 900, PDef: 77, MDef: 91, PAtk: 77, PAtkSpd: 250}
	melee := Role{Kind: Damage, RestTime: 2 * time.Minute}
	heal := Role{Kind: Support, HealPower: 100, HealMP: 10, HealHitTime: 5 * time.Second, RestTime: 100 * time.Second, SurvivalFloor: 30 * time.Second, HealMAtk: true}
	static := heal
	static.HealMAtk = false
	fighter := Profile{MaxHP: 1386, PDef: 77, PAtk: 100, PAtkSpd: 500}
	// 20 casts of 10 MP from 200, M. Atk 400; a charged cast takes 3.5 s:
	// 70 s of casts and 100 s of rest.
	healer := Profile{MaxHP: 1386, MaxMP: 200, PDef: 77, MAtk: 400, MAtkSpd: 333}
	with := func(r Role, s Shot) Role {
		r.Attack.Shot = s
		return r
	}
	tests := []struct {
		name string
		p    Profile
		role Role
		want float64
	}{
		{"melee uncharged", fighter, melee, 1.5},
		// A kill in 5 s costs an eighth of 40 s: 15 s of rest.
		{"melee soulshot", fighter, with(melee, Soulshot), 3},
		{"heal uncharged", healer, heal, 720},
		{"heal spiritshot", healer, with(heal, Soulshot), 20 * (100 + math.Sqrt(800)) * 60 / 170},
		{"heal blessed spiritshot", healer, with(heal, BlessedSpiritshot), 20 * (100 + math.Sqrt(1600)) * 60 / 170},
		{"static heal blessed spiritshot casts faster only", healer, with(static, BlessedSpiritshot), 20 * 100 * 60.0 / 170},
	}
	for _, tt := range tests {
		if got := Value(tt.p, tt.role, monster); math.Abs(got-tt.want) > 1e-6 {
			t.Errorf("%s: Value = %v, want %v", tt.name, got, tt.want)
		}
	}
}
