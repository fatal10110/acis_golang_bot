package botclient_test

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The spec of the minions a spot's aggressive monsters bring (#1234).

// The combat stats of the monsters of the spec, base values of the datapack.
var (
	orcLieutenant = datapack.Combat{HP: 185, PAtk: 19.32, PDef: 70, AtkSpd: 247.42, Crit: 4, STR: 40, CON: 43, DEX: 30}
	orcBrute      = datapack.Combat{HP: 400, PAtk: 60, PDef: 90, AtkSpd: 247.42, Crit: 4, STR: 40, CON: 43, DEX: 30}
)

// armedHunter is the hunter with the stats a fit model judges by (UserInfo's
// P.Atk, P.Def, attack speed and HP): 1,800 HP last the four lieutenants of
// packSpot, with or without a minion as strong as one, and not their
// brutes.
func armedHunter() botclient.UserInfo {
	h := hunter()
	h.PAtk, h.PDef, h.PAtkSpd, h.Evasion, h.Accuracy = 7, 99, 416, 46, 46
	h.HP, h.MaxHP = 1800, 1800
	return h
}

// packSpot is a spot of aggressive orc lieutenants around x, the hunter's
// level, with the minions.
func packSpot(name string, x int32, minions ...datapack.Mob) datapack.Spot {
	sp := spotAt(name, x, 18, 22)
	sp.AggroLevel, sp.Aggressive, sp.AggroRange, sp.ClanRange, sp.RunSpeed, sp.Area = 11, 4, 1000, 300, 100, 1.3e7
	sp.Mobs = []datapack.Mob{{NPCID: 1, Level: 11, Count: 4, Combat: orcLieutenant}}
	sp.Monsters = sp.Mobs
	sp.Minions = minions
	if len(minions) > 0 {
		sp.Aggressive += 4
	}
	return sp
}

// Features: spots, danger.
//
// A spot whose monsters fit the hunter is refused when their minions make
// the pack too much for it, and the next spot is claimed; with minions it
// can take on, or with none, the near spot is claimed as before.
func TestSpecHunterRefusesMinions(t *testing.T) {
	for _, tt := range []struct {
		name    string
		minions []datapack.Mob
		want    int32
	}{
		{name: "no minion", want: 700},
		{name: "a minion as strong as the lieutenant", minions: []datapack.Mob{{NPCID: 2, Level: 11, Count: 4, Combat: orcLieutenant}}, want: 700},
		{name: "a brute for each", minions: []datapack.Mob{{NPCID: 3, Level: 18, Count: 4, Combat: orcBrute}}, want: 1500},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := onSpots(t, packSpot("near", 700, tt.minions...), packSpot("far", 1500))
			s := newSpec(t, cfg)
			s.enter(armedHunter())
			s.walksToSpot(tt.want)
		})
	}
}
