package charmodel

import (
	"math"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestMonsterVulnerabilities checks what a monster's passives make it take:
// a physical hit is weighed by its vulnerability to the attacker's weapon,
// every blow by its dagger one (formula.go WeaponVulnerability,
// ResolveBlowInput), magic by neither, and its landing vulnerabilities are
// the fighter's Mul.
func TestMonsterVulnerabilities(t *testing.T) {
	mul := func(stat string, v float64) datapack.StatFunc {
		return datapack.StatFunc{Op: "mul", Stat: stat, Value: v}
	}
	npc := datapack.NPC{Level: 40, Combat: datapack.Combat{
		HP: 1000, PAtk: 100, PDef: 100, MAtk: 50, MDef: 80, STR: 40, CON: 43, DEX: 30, INT: 21, WIT: 20, MEN: 20,
	}}
	plain := MonsterFighter(npc)
	if plain.Mul != nil || plain.Profile.WeaponVuln != (WeaponVulns{}) {
		t.Fatalf("a monster of no passive: Mul %v, vulnerabilities %v", plain.Mul, plain.Profile.WeaponVuln)
	}
	npc.Combat.Passives = passives([]datapack.StatFunc{
		mul("bowWpnVuln", 0.5), mul("bluntWpnVuln", 0), mul("daggerWpnVuln", 1.5), mul("rootVuln", 0.6), mul("stunVuln", 1.3),
	})
	f := MonsterFighter(npc)
	if f.Level != 40 || f.CON != 43 || f.MEN != 20 {
		t.Errorf("fighter = level %d CON %d MEN %d", f.Level, f.CON, f.MEN)
	}
	if got := f.mul("rootVuln"); math.Abs(got-0.6) > 1e-9 {
		t.Errorf("rootVuln = %v, want 0.6", got)
	}
	if got := f.mul("stunVuln"); math.Abs(got-1.3) > 1e-9 {
		t.Errorf("stunVuln = %v, want 1.3", got)
	}
	for kind, want := range map[string]float64{"BOW": 0.5, "BLUNT": 0, "DAGGER": 1.5, "SWORD": 1, "FIST": 1, "": 1} {
		if got := f.Profile.WeaponVuln.Of(kind); math.Abs(got-want) > 1e-9 {
			t.Errorf("Of(%q) = %v, want %v", kind, got, want)
		}
	}

	bot := Profile{PAtk: 500, MAtk: 200, PAtkSpd: 333, MAtkSpd: 333, Accuracy: 80, DEX: 30}
	tests := []struct {
		name, weapon string
		a            Attack
		mul          float64
	}{
		{"bow hit", "BOW", Attack{}, 0.5},
		{"bow skill", "BOW", Attack{Power: 500}, 0.5},
		{"sword hit", "SWORD", Attack{}, 1},
		{"a blow takes the dagger one", "DAGGER", Attack{Blow: true, Power: 500, LandRate: 200}, 1.5},
		{"a blow with a bow too", "BOW", Attack{Blow: true, Power: 500, LandRate: 200}, 1.5},
		{"magic", "BOW", Attack{Magic: true, Power: 50}, 1},
	}
	for _, tt := range tests {
		bot.Weapon = tt.weapon
		got := hitDamage(bot, tt.a, f.Profile) / hitDamage(bot, tt.a, plain.Profile)
		if math.Abs(got-tt.mul) > 0.01 {
			t.Errorf("%s: damage scaled by %v, want %v", tt.name, got, tt.mul)
		}
	}
	// A monster's own weapon meets the bot's vulnerability.
	npc.Combat.Weapon = "BOW"
	guarded := Profile{PDef: 100, MaxHP: 1000}
	bare := guarded
	guarded.WeaponVuln = f.Profile.WeaponVuln
	archer := Monster(npc)
	if got := hitDamage(archer, Attack{}, guarded) / hitDamage(archer, Attack{}, bare); math.Abs(got-0.5) > 0.01 {
		t.Errorf("monster bow hit scaled by %v, want 0.5", got)
	}
	// A player's hit on a player reads the same.
	bot.Weapon = "BOW"
	me, resisting, open := Fighter{Profile: bot}, Fighter{Profile: f.Profile}, Fighter{Profile: plain.Profile}
	sk := datapack.Skill{Type: "PDAM", Power: 500}
	if got := SkillDamage(me, sk, resisting) / SkillDamage(me, sk, open); math.Abs(got-0.5) > 0.01 {
		t.Errorf("SkillDamage scaled by %v, want 0.5", got)
	}
}

// TestBuildWeapon checks a build's profile carries its weapon's kind and
// the vulnerabilities its functions give it.
func TestBuildWeapon(t *testing.T) {
	p := Model(Build{
		Class: datapack.Class{STR: 40, CON: 30, DEX: 30, INT: 20, WIT: 20, MEN: 20}, Level: 20,
		Worn:  []datapack.Item{{Type: "Weapon", BodyPart: "lrhand", Kind: "BIGSWORD"}},
		Funcs: []datapack.StatFunc{{Op: "mul", Stat: "daggerWpnVuln", Value: 0.9}},
	})
	if p.Weapon != "BIGSWORD" || math.Abs(p.WeaponVuln.Of("DAGGER")-0.9) > 1e-9 {
		t.Errorf("Weapon %q, dagger vulnerability %v; want BIGSWORD, 0.9", p.Weapon, p.WeaponVuln.Of("DAGGER"))
	}
}
