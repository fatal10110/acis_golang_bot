package charmodel

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestPackFightReadings checks the opt-in readings of the pack that sum the
// attackers (#1108, #1501): an equal neighbor adds damage where the mean
// leaves it out, the neighbors' privates count only there, a spot with
// neither reads as the mean does, the monsters of the spot's own count by
// their share in ReadSum only, and a spot with no threat of its own is judged.
func TestPackFightReadings(t *testing.T) {
	leader := datapack.Mob{Level: 10, Count: 4, Combat: fightCombat(30, 50)}
	escort := datapack.Mob{Level: 10, Count: 4, Combat: fightCombat(20, 50)}
	strong := fightCombat(90, 50)
	rate := func(level int, c datapack.Combat) float64 {
		return fightBot.MaxHP / TimeToDie(fightBot, Monster(datapack.NPC{Level: level, Combat: c})).Seconds()
	}
	own, esc := rate(10, leader.Combat), rate(10, escort.Combat)
	same := datapack.Neighbor{Level: 10, Combat: &leader.Combat, Count: 3}
	other := datapack.Neighbor{Level: 20, Combat: &strong, Count: 2}
	priv := datapack.Neighbor{Level: 20, Combat: &strong, Count: 1.5}
	base := FightInput{Self: fightBot, Step: nuke(leader, 3), Targets: []datapack.Mob{leader}, Threats: []datapack.Mob{leader}, Margin: 2, Fights: 4}
	tests := []struct {
		name string
		in   func(FightInput) FightInput
		// dps is the damage rate the bot is hit by, for each reading.
		mean, added, sum float64
	}{
		{name: "alone", in: func(in FightInput) FightInput { return in }, mean: own, added: own, sum: 4 * own},
		{
			name: "an equal neighbor adds damage, not to the mean",
			in:   func(in FightInput) FightInput { in.Neighbors = []datapack.Neighbor{same}; return in },
			mean: own, added: own + 3*own, sum: 4*own + 3*own,
		},
		{
			name: "a neighbor of another kind",
			in:   func(in FightInput) FightInput { in.Neighbors = []datapack.Neighbor{other}; return in },
			mean: (4*own + 2*rate(20, strong)) / 6, added: own + 2*rate(20, strong), sum: 4*own + 2*rate(20, strong),
		},
		{
			name: "the neighbors' privates are in the sums only",
			in: func(in FightInput) FightInput {
				in.Neighbors, in.NeighborPrivates = []datapack.Neighbor{same}, []datapack.Neighbor{priv}
				return in
			},
			mean: own, added: own + 3*own + 1.5*rate(20, strong), sum: 4*own + 3*own + 1.5*rate(20, strong),
		},
		{
			name: "the own minions ride with their master in the mean of it",
			in:   func(in FightInput) FightInput { in.Minions = []datapack.Mob{escort}; return in },
			mean: own + esc, added: own + esc, sum: 4 * (own + esc),
		},
		{
			name: "the own monsters about the bot: a half of them",
			in: func(in FightInput) FightInput {
				in.OwnShare, in.Minions, in.Neighbors = 0.5, []datapack.Mob{escort}, []datapack.Neighbor{other}
				return in
			},
			// 2 of the 4 leaders about the bot, each with an escort.
			mean: (2*own + 2*esc + 2*rate(20, strong)) / 4, added: own + esc + 2*rate(20, strong), sum: 2*(own+esc) + 2*rate(20, strong),
		},
		{
			name: "fewer than one of its own is one at least",
			in: func(in FightInput) FightInput {
				in.OwnShare, in.Neighbors = 0.1, []datapack.Neighbor{other}
				return in
			},
			mean: (0.4*own + 2*rate(20, strong)) / 2.4, added: own + 2*rate(20, strong), sum: own + 2*rate(20, strong),
		},
	}
	for _, tt := range tests {
		for _, r := range []struct {
			name string
			read Reading
			dps  float64
		}{{"mean", ReadMean, tt.mean}, {"added", ReadAdded, tt.added}, {"sum", ReadSum, tt.sum}} {
			t.Run(tt.name+"/"+r.name, func(t *testing.T) {
				in := tt.in(base)
				in.Reading = r.read
				f, ok := PackFight(in)
				if !ok || !near(f.Kill, 18) || !near(f.Die, fightBot.MaxHP/r.dps) || !near(f.HPLost, f.Kill*r.dps) {
					t.Errorf("PackFight = %+v, %v; want kill 18, die %v, hp lost %v", f, ok, fightBot.MaxHP/r.dps, f.Kill*r.dps)
				}
			})
		}
	}
}

// TestPackFightPrivatesUnset checks the reading that is unset takes the
// neighbors' privates for nothing: the same numbers, bit for bit, with them
// and without.
func TestPackFightPrivatesUnset(t *testing.T) {
	leader := datapack.Mob{Level: 10, Count: 2, Combat: fightCombat(30, 50)}
	strong := fightCombat(90, 50)
	in := FightInput{
		Self: fightBot, Step: nuke(leader, 3), Targets: []datapack.Mob{leader}, Threats: []datapack.Mob{leader}, Margin: 2, Fights: 4,
		Neighbors: []datapack.Neighbor{{Level: 20, Combat: &strong, Count: 2}}, OwnShare: 0.5, PotionHP: 700, PotionRate: 20,
	}
	want, ok := PackFight(in)
	in.NeighborPrivates = []datapack.Neighbor{{Level: 20, Combat: &strong, Count: 9}}
	got, ok2 := PackFight(in)
	if !ok || !ok2 || got != want {
		t.Errorf("PackFight with privates = %+v, %v; want %+v, %v", got, ok2, want, ok)
	}
}

// TestPackFightNoOwnThreat checks the spot with no aggressive monster of its
// own, where the mean answers not ok, which a fit reads as "fits": the
// readings that sum judge it, the monster the bot attacks (one of its targets,
// at their mean hit rate) hitting back with the neighbors and their privates
// on top, and still say not ok with no target.
func TestPackFightNoOwnThreat(t *testing.T) {
	passive := datapack.Mob{Level: 10, Count: 3, Combat: fightCombat(30, 50)}
	other := datapack.Mob{Level: 12, Count: 1, Combat: fightCombat(60, 50)}
	strong := fightCombat(90, 50)
	nb := datapack.Neighbor{Level: 20, Combat: &strong, Count: 2}
	pv := datapack.Neighbor{Level: 20, Combat: &strong, Count: 1}
	rate := func(level int, c datapack.Combat) float64 {
		return fightBot.MaxHP / TimeToDie(fightBot, Monster(datapack.NPC{Level: level, Combat: c})).Seconds()
	}
	mine, theirs := rate(10, passive.Combat), rate(20, strong)
	base := FightInput{Self: fightBot, Step: nuke(passive, 3), Targets: []datapack.Mob{passive}, Margin: 2, Fights: 4}
	tests := []struct {
		name string
		in   func(FightInput) FightInput
		read Reading
		dps  float64 // 0 for not ok
	}{
		{name: "the mean: not ok", in: func(in FightInput) FightInput { in.Neighbors = []datapack.Neighbor{nb}; return in }},
		{name: "added: the monster it attacks hits back, the neighbors too", read: ReadAdded, in: func(in FightInput) FightInput { in.Neighbors = []datapack.Neighbor{nb}; return in }, dps: mine + 2*theirs},
		{name: "sum: one of them, not the three", read: ReadSum, in: func(in FightInput) FightInput { in.Neighbors = []datapack.Neighbor{nb}; return in }, dps: mine + 2*theirs},
		{
			name: "sum: their privates too", read: ReadSum,
			in: func(in FightInput) FightInput {
				in.Neighbors, in.NeighborPrivates = []datapack.Neighbor{nb}, []datapack.Neighbor{pv}
				return in
			},
			dps: mine + 3*theirs,
		},
		{name: "added: nothing around, the monster it attacks hits", read: ReadAdded, in: func(in FightInput) FightInput { return in }, dps: mine},
		{name: "sum: nothing around, the monster it attacks hits", read: ReadSum, in: func(in FightInput) FightInput { return in }, dps: mine},
		{
			name: "added: two kinds of target, their mean by count", read: ReadAdded,
			in:  func(in FightInput) FightInput { in.Targets = []datapack.Mob{passive, other}; return in },
			dps: (3*mine + rate(12, other.Combat)) / 4,
		},
		{name: "added: a neighbor of no stats hits nothing more", read: ReadAdded, in: func(in FightInput) FightInput {
			in.Neighbors = []datapack.Neighbor{{Level: 20, Count: 2}}
			return in
		}, dps: mine},
		{name: "added: no target", read: ReadAdded, in: func(in FightInput) FightInput {
			in.Targets, in.Neighbors = nil, []datapack.Neighbor{nb}
			return in
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := tt.in(base)
			in.Reading = tt.read
			f, ok := PackFight(in)
			if tt.dps == 0 {
				if ok {
					t.Errorf("PackFight = %+v, want not ok", f)
				}
				return
			}
			if !ok || !near(f.Die, fightBot.MaxHP/tt.dps) || f.Kill <= 0 {
				t.Errorf("PackFight = %+v, %v; want die %v", f, ok, fightBot.MaxHP/tt.dps)
			}
		})
	}
}
