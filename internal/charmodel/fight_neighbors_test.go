package charmodel

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestPackFightNeighbors checks the neighbors of the threats (#1110): they
// are threats weighed by their count, so their damage rate enters the mean
// with the spot's own monsters, and they are not targets, so neither the kill
// time nor the MP moves; one with no count, HP or P.Def says nothing.
func TestPackFightNeighbors(t *testing.T) {
	leader := datapack.Mob{Level: 10, Count: 2, Combat: fightCombat(30, 50)}
	weak := fightCombat(5, 50)
	strong := fightCombat(90, 50)
	rate := func(level int, c datapack.Combat) float64 {
		return fightBot.MaxHP / TimeToDie(fightBot, Monster(datapack.NPC{Level: level, Combat: c})).Seconds()
	}
	base := FightInput{Self: fightBot, Step: nuke(leader, 3), Targets: []datapack.Mob{leader}, Threats: []datapack.Mob{leader}, Margin: 2, Fights: 4}
	own := rate(10, leader.Combat)
	tests := []struct {
		name      string
		neighbors []datapack.Neighbor
		dps       float64 // the mean damage rate of the threats
	}{
		{name: "none", dps: own},
		{name: "a kind of the spot's own: the mean stays", neighbors: []datapack.Neighbor{{Level: 10, Combat: &leader.Combat, Count: 3}}, dps: own},
		{name: "a stronger kind raises the mean by its count", neighbors: []datapack.Neighbor{{Level: 20, Combat: &strong, Count: 2}}, dps: (2*own + 2*rate(20, strong)) / 4},
		{name: "a weaker kind lowers it", neighbors: []datapack.Neighbor{{Level: 5, Combat: &weak, Count: 0.5}}, dps: (2*own + 0.5*rate(5, weak)) / 2.5},
		{name: "a kind with no count or stats adds nothing", neighbors: []datapack.Neighbor{{Level: 20, Combat: &strong}, {Level: 20, Count: 4}, {Level: 20, Count: 4, Combat: &datapack.Combat{}}}, dps: own},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := base
			in.Neighbors = tt.neighbors
			f, ok := PackFight(in)
			if !ok || !near(f.Kill, 18) || !near(f.MP, 105) {
				t.Fatalf("PackFight = %+v, %v; want kill 18, MP 105, whatever the neighbors", f, ok)
			}
			if !near(f.Die, fightBot.MaxHP/tt.dps) {
				t.Errorf("Die = %v, want %v", f.Die, fightBot.MaxHP/tt.dps)
			}
		})
	}
	// The unit: the spot's own counts are territory totals and the neighbors'
	// are local, so OwnShare scales the own ones; the same neighbor weighs
	// ten times as much against an own share of 0.1, and an own share changes
	// nothing with no neighbor.
	nb := []datapack.Neighbor{{Level: 20, Combat: &strong, Count: 2}}
	for _, tt := range []struct {
		name      string
		own       float64
		neighbors []datapack.Neighbor
		dps       float64
	}{
		{name: "the whole own count", own: 1, neighbors: nb, dps: (2*own + 2*rate(20, strong)) / 4},
		{name: "a tenth of it", own: 0.1, neighbors: nb, dps: (0.2*own + 2*rate(20, strong)) / 2.2},
		{name: "no neighbor: the share cancels", own: 0.1, dps: own},
		{name: "the zero value is the whole count", neighbors: nb, dps: (2*own + 2*rate(20, strong)) / 4},
	} {
		in := base
		in.Neighbors, in.OwnShare = tt.neighbors, tt.own
		if f, ok := PackFight(in); !ok || !near(f.Die, fightBot.MaxHP/tt.dps) {
			t.Errorf("%s: PackFight = %+v, %v; want Die %v", tt.name, f, ok, fightBot.MaxHP/tt.dps)
		}
	}
	// Neighbors alone are no fight: the bot has no threat of the spot's own.
	if f, ok := PackFight(FightInput{Self: fightBot, Targets: []datapack.Mob{leader}, Neighbors: []datapack.Neighbor{{Level: 20, Combat: &strong, Count: 2}}, Margin: 2}); ok {
		t.Errorf("PackFight with no threat = %+v, want not ok", f)
	}
}
