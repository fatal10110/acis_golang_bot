package charmodel

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestPackFightMinions checks the minions of the threats (#1234): their
// damage rate adds to the threats' mean per threat, whatever their own
// strength, and changes neither the kill time nor the MP; one without HP or
// P.Def says nothing and adds none.
func TestPackFightMinions(t *testing.T) {
	leader := datapack.Mob{Level: 10, Count: 2, Combat: fightCombat(30, 50)}
	weak := datapack.Mob{Level: 5, Count: 2, Combat: fightCombat(5, 50)}
	strong := datapack.Mob{Level: 20, Count: 4, Combat: fightCombat(90, 50)}
	rate := func(m datapack.Mob) float64 {
		return fightBot.MaxHP / TimeToDie(fightBot, Monster(datapack.NPC{Level: m.Level, Combat: m.Combat})).Seconds()
	}
	base := FightInput{Self: fightBot, Step: nuke(leader, 3), Targets: []datapack.Mob{leader}, Threats: []datapack.Mob{leader}, Margin: 2, Fights: 4}
	tests := []struct {
		name    string
		minions []datapack.Mob
		dps     float64 // the damage rate per leader
	}{
		{name: "none", dps: rate(leader)},
		{name: "a weak minion makes the pack no safer", minions: []datapack.Mob{weak}, dps: rate(leader) + rate(weak)},
		{name: "a strong minion, one a leader", minions: []datapack.Mob{{Level: 20, Count: 2, Combat: strong.Combat}}, dps: rate(leader) + rate(strong)},
		{name: "by the masters each escorts", minions: []datapack.Mob{{Level: 20, Count: 1, Combat: strong.Combat}, weak}, dps: rate(leader) + (rate(strong)+2*rate(weak))/2},
		{name: "a minion with no stats", minions: []datapack.Mob{{Level: 20, Count: 2}}, dps: rate(leader)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := base
			in.Minions = tt.minions
			f, ok := PackFight(in)
			if !ok || !near(f.Kill, 18) || !near(f.MP, 105) {
				t.Fatalf("PackFight = %+v, %v; want kill 18, MP 105, whatever the minions", f, ok)
			}
			if !near(f.Die, fightBot.MaxHP/tt.dps) {
				t.Errorf("Die = %v, want %v", f.Die, fightBot.MaxHP/tt.dps)
			}
		})
	}
}
