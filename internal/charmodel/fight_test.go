package charmodel

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// fightBot hits for almost nothing in melee, so a skill decides its kills.
var fightBot = Profile{MaxHP: 1000, PAtk: 1, PDef: 100, PAtkSpd: 500, MAtk: 100, MAtkSpd: 333, Accuracy: 40}

// fightCombat is a monster's base stats; MDef 1e9 makes a skill useless on
// it, so the melee is the faster way.
func fightCombat(pAtk, mDef float64) datapack.Combat {
	return datapack.Combat{HP: 300, PAtk: pAtk, PDef: 70, MDef: mDef, AtkSpd: 250, STR: 40, CON: 43, DEX: 30, INT: 21, WIT: 20, MEN: 25}
}

// nuke is a magic skill of 6 s a cast by fightBot (its reuse, over a 4 s
// cast) that kills mob in casts casts.
func nuke(mob datapack.Mob, casts float64) Attack {
	m := Monster(datapack.NPC{Level: mob.Level, Combat: mob.Combat})
	return Attack{Magic: true, Power: m.MaxHP / casts * m.MDef / (91 * math.Sqrt(fightBot.MAtk)), HitTime: 4 * time.Second, Reuse: 6 * time.Second, MPCost: 35}
}

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-6*max(1, math.Abs(b)) }

// TestPackFightMP checks the MP a kill costs: the casts of the kill step
// that fit in the shared kill time of each target it is the faster way on,
// weighed by spawn count.
func TestPackFightMP(t *testing.T) {
	soft := datapack.Mob{Level: 10, Count: 1, Combat: fightCombat(30, 50)}
	warded := datapack.Mob{Level: 10, Count: 3, Combat: fightCombat(30, 1e9)}
	three := nuke(soft, 3)
	tests := []struct {
		name      string
		step      Attack
		targets   []datapack.Mob
		attackers []CrewAttacker
		kill, mp  float64 // kill 0: not checked
	}{
		{name: "no kill step", targets: []datapack.Mob{soft}},
		{name: "the plain hit is faster", step: nuke(soft, 1e6), targets: []datapack.Mob{soft}},
		{name: "three casts fit in the kill time", step: three, targets: []datapack.Mob{soft}, kill: 18, mp: 105},
		{
			name: "a crew member halves the casts that fit", step: three, targets: []datapack.Mob{soft},
			attackers: []CrewAttacker{{Profile: fightBot, Step: three}}, kill: 9, mp: 52.5,
		},
		{name: "a target the plain hit is faster on costs none", step: three, targets: []datapack.Mob{soft, warded}, mp: 105.0 / 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, ok := PackFight(FightInput{Self: fightBot, Step: tt.step, Targets: tt.targets, Threats: tt.targets, Margin: 1, Attackers: tt.attackers})
			if !ok || !near(f.MP, tt.mp) || (tt.kill != 0 && !near(f.Kill, tt.kill)) {
				t.Errorf("PackFight = %+v, %v; want kill %v, MP %v", f, ok, tt.kill, tt.mp)
			}
		})
	}
}

// TestPackFightHPLost checks the HP a kill costs: the kill time times the
// threats' mean damage rate, before potions and heals. Threats that differ
// from the targets change it and Die, not Kill or MP.
func TestPackFightHPLost(t *testing.T) {
	target := datapack.Mob{Level: 10, Count: 2, Combat: fightCombat(30, 50)}
	strong := datapack.Mob{Level: 20, Count: 3, Combat: fightCombat(90, 50)}
	// rate is the HP a second mob takes from fightBot.
	rate := func(m datapack.Mob) float64 {
		return fightBot.MaxHP / TimeToDie(fightBot, Monster(datapack.NPC{Level: m.Level, Combat: m.Combat})).Seconds()
	}
	base := FightInput{Self: fightBot, Step: nuke(target, 3), Targets: []datapack.Mob{target}, Threats: []datapack.Mob{target}, Margin: 2, Fights: 4}
	with := func(f func(*FightInput)) FightInput { in := base; f(&in); return in }
	healer := CrewHealer{Profile: fightBot, Heals: []Heal{{Power: 100, MPCost: 10, HitTime: 5 * time.Second}}, MP: 1000}
	tests := []struct {
		name     string
		in       FightInput
		dps, add float64 // the threats' mean damage rate, the HP potions and heals add
	}{
		{name: "the targets as threats", in: base, dps: rate(target)},
		{name: "stronger threats", in: with(func(in *FightInput) { in.Threats = []datapack.Mob{strong} }), dps: rate(strong)},
		{
			name: "threats by spawn count", in: with(func(in *FightInput) { in.Threats = []datapack.Mob{target, strong} }),
			dps: (2*rate(target) + 3*rate(strong)) / 5,
		},
		{name: "potions, at their rate", in: with(func(in *FightInput) { in.PotionHP, in.PotionRate = 4000, 2 }), dps: rate(target), add: 2 * 36},
		{name: "potions, shared over the fights", in: with(func(in *FightInput) { in.PotionHP, in.PotionRate = 400, 50 }), dps: rate(target), add: 100},
		{
			name: "a healer", in: with(func(in *FightInput) { in.Healers = []CrewHealer{healer} }), dps: rate(target),
			add: 36.0 / 5 * HealAmount(fightBot, healer.Heals[0]),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, ok := PackFight(tt.in)
			if !ok || !near(f.Kill, 18) || !near(f.MP, 105) {
				t.Fatalf("PackFight = %+v, %v; want kill 18, MP 105, whatever the threats", f, ok)
			}
			if !near(f.HPLost, 18*tt.dps) || !near(f.Die, (fightBot.MaxHP+tt.add)/tt.dps) {
				t.Errorf("PackFight HPLost %v, Die %v; want %v, %v", f.HPLost, f.Die, 18*tt.dps, (fightBot.MaxHP+tt.add)/tt.dps)
			}
		})
	}
}

// TestPackFightCannotJudge checks the fights PackFight does not judge: no
// profile to price, no attack to price, no monster with HP and P.Def.
func TestPackFightCannotJudge(t *testing.T) {
	mobs := []datapack.Mob{{Level: 10, Count: 1, Combat: fightCombat(30, 50)}}
	bare := mobs[0]
	bare.Combat.PDef = 0
	empty := mobs[0]
	empty.Combat.HP = 0
	gone := mobs[0]
	gone.Count = 0
	tests := []struct {
		name string
		set  func(in *FightInput)
		ok   bool
	}{
		{"all in", func(*FightInput) {}, true},
		{"P.Atk 0 is a stat", func(in *FightInput) { in.Self.PAtk = 0 }, true},
		{"no P.Def", func(in *FightInput) { in.Self.PDef = 0 }, false},
		{"no attack speed", func(in *FightInput) { in.Self.PAtkSpd = 0 }, false},
		{"no HP", func(in *FightInput) { in.Self.MaxHP = 0 }, false},
		{"unpriced", func(in *FightInput) { in.Unpriced = true }, false},
		{"no targets", func(in *FightInput) { in.Targets = nil }, false},
		{"no threats", func(in *FightInput) { in.Threats = nil }, false},
		{"targets with no HP, P.Def or spawn", func(in *FightInput) { in.Targets = []datapack.Mob{bare, empty, gone} }, false},
		{"threats with no HP, P.Def or spawn", func(in *FightInput) { in.Threats = []datapack.Mob{bare, empty, gone} }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := FightInput{Self: fightBot, Targets: mobs, Threats: mobs, Margin: 1}
			tt.set(&in)
			f, ok := PackFight(in)
			if ok != tt.ok || (!ok && f != Fight{}) {
				t.Errorf("PackFight = %+v, %v; want ok %v, a zero Fight when not", f, ok, tt.ok)
			}
		})
	}
}
