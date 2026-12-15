package datapack

import (
	"reflect"
	"testing"
)

// TestSpotMinions checks the minions of a spot (#1234): a <private> row of an
// aggressive monster's spawn entry, or of its template when the entry has
// none, is one minion per master whatever its weight; they enter Minions and
// the pack size beyond the maker's cap, and leave the monsters, the levels
// and the ranges as they were.
func TestSpotMinions(t *testing.T) {
	rect := &Territory{Name: "r", MinZ: -3500, MaxZ: -3000, Nodes: []Point{{0, 0}, {4000, 0}, {4000, 3000}, {0, 3000}}}
	orc := Combat{HP: 163, PAtk: 18.48, PDef: 61, AtkSpd: 247.42}
	guard := Combat{HP: 400, PAtk: 30, PDef: 80, AtkSpd: 300}
	npcs := map[int32]NPC{
		1: {ID: 1, Type: "Monster", Level: 10, AggroRange: 1000, RunSpeed: 100, ClanRange: 300, Combat: orc, Privates: []Private{{NPCID: 3, Weight: 2}}},
		2: {ID: 2, Type: "Monster", Level: 12, RunSpeed: 100, Combat: orc, Privates: []Private{{NPCID: 3, Weight: 1}}},
		3: {ID: 3, Type: "Monster", Level: 15, AggroRange: 2000, RunSpeed: 300, ClanRange: 900, Combat: guard, Exp: 50},
		4: {ID: 4, Type: "Monster", Level: 8, Combat: orc},
		5: {ID: 5, Type: "Folk", Level: 8},
	}
	minion3 := func(count int) Mob { return Mob{NPCID: 3, Level: 15, Count: count, Combat: guard, Exp: 50} }
	tests := []struct {
		name       string
		max        int
		spawn      []Spawn
		minions    []Mob
		aggressive int
	}{
		{
			name:       "the template's row, once a master whatever its weight",
			max:        20,
			spawn:      []Spawn{{NPCID: 1, Total: 4}},
			minions:    []Mob{minion3(4)},
			aggressive: 8,
		},
		{
			name:       "the entry's rows replace the template's",
			max:        20,
			spawn:      []Spawn{{NPCID: 1, Total: 4, Privates: []Private{{NPCID: 4, Weight: 1}, {NPCID: 4, Weight: 1}}}},
			minions:    []Mob{{NPCID: 4, Level: 8, Count: 4, Combat: orc}, {NPCID: 4, Level: 8, Count: 4, Combat: orc}},
			aggressive: 12,
		},
		{
			name:       "beyond the cap of the declared spawns",
			max:        3,
			spawn:      []Spawn{{NPCID: 1, Total: 4}},
			minions:    []Mob{minion3(4)},
			aggressive: 7,
		},
		{
			name:       "a passive master's minions are left out",
			max:        20,
			spawn:      []Spawn{{NPCID: 2, Total: 4}, {NPCID: 1, Total: 1, Privates: []Private{{NPCID: 5}, {NPCID: 99}}}},
			aggressive: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &Maker{Name: "m", Territories: []*Territory{rect}, MaximumNPCs: tt.max, Spawns: tt.spawn}
			d := &Datapack{NPCs: npcs, Spawnlist: &Spawnlist{Makers: []*Maker{m}}}
			got := d.Spots()
			if len(got) != 1 {
				t.Fatalf("Spots = %+v, want one", got)
			}
			s := got[0]
			if !reflect.DeepEqual(s.Minions, tt.minions) {
				t.Errorf("Minions = %+v, want %+v", s.Minions, tt.minions)
			}
			if s.Aggressive != tt.aggressive {
				t.Errorf("Aggressive = %d, want %d", s.Aggressive, tt.aggressive)
			}
			// What the minions do not move: the ranges, speed and levels are
			// of the masters.
			if s.AggroRange != 1000 || s.ClanRange != 300 || s.RunSpeed != 100 || s.AggroLevel != 10 || s.MaxLevel > 12 {
				t.Errorf("ranges, speed, levels = %d %d %v %d %d, want the masters' 1000 300 100 10 and at most 12", s.AggroRange, s.ClanRange, s.RunSpeed, s.AggroLevel, s.MaxLevel)
			}
			for _, mob := range s.Mobs {
				if mob.NPCID == 3 || mob.NPCID == 4 {
					t.Errorf("Mobs has the minion %+v", mob)
				}
			}
		})
	}
}
