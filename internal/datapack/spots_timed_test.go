package datapack

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/spawn"
)

// TestSpotsTimed holds that a maker with a spawn time makes no spot and no
// neighbor (#1639): the server spawns none of the kinds it knows at start
// (shared model/spawn, Maker.OnStart).
func TestSpotsTimed(t *testing.T) {
	npcs := map[int32]NPC{
		1: {ID: 1, Type: "Monster", Level: 10, AggroRange: 300},
		2: {ID: 2, Type: "Monster", Level: 12, AggroRange: 3000},
	}
	rect := func(x0, x1 int32) *Territory {
		return &Territory{MinZ: -100, MaxZ: 100, Nodes: []Point{{x0, 0}, {x1, 0}, {x1, 1000}, {x0, 1000}}}
	}
	for _, tt := range []struct {
		name  string
		at    string
		timed bool
	}{
		{name: "no spawn time"},
		{name: "battle royal", at: "agit_battle_royal_start(35;champion;1)", timed: true},
		{name: "clan hall final", at: "agit_final_start(35;champion;1)", timed: true},
		{name: "hall defence", at: "agit_defend_warfare_start(64)", timed: true},
		{name: "hall attack", at: "agit_attack_warfare_start(64)", timed: true},
		{name: "castle siege", at: "siege_warfare_start(1)", timed: true},
		{name: "playing castle siege", at: "pc_siege_warfare_start(1)", timed: true},
		{name: "door", at: "door_open([kuruma_parent])", timed: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			other := &Maker{Name: "other", SpawnTime: spawn.ParseSpawnTime(tt.at), Territories: []*Territory{rect(1100, 1110)}, Spawns: []Spawn{{NPCID: 2, Total: 4}}}
			if other.Timed() != tt.timed {
				t.Fatalf("Timed() = %v for %q, want %v", other.Timed(), tt.at, tt.timed)
			}
			own := &Maker{Name: "own", Territories: []*Territory{rect(0, 1000)}, Spawns: []Spawn{{NPCID: 1, Total: 2}}}
			spots := (&Datapack{NPCs: npcs, Spawnlist: &Spawnlist{Makers: []*Maker{own, other}}}).Spots()
			var names []string
			for _, s := range spots {
				names = append(names, s.Maker)
			}
			want, neighbors := []string{"own", "other"}, 1
			if tt.timed {
				want, neighbors = []string{"own"}, 0
			}
			if !slices.Equal(names, want) || len(spots[0].Neighbors) != neighbors {
				t.Errorf("spots %v with %d neighbor kinds at own, want %v with %d", names, len(spots[0].Neighbors), want, neighbors)
			}
		})
	}
}
