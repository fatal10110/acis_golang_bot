package datapack

import (
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/spawn"
)

// TestSpotsMarkHelperGround: a spot within the aggro range of the ground of a
// helper caller (CallsHelpers, the Imperial Gravekeeper) carries the caller,
// and no other does (#1628).
func TestSpotsMarkHelperGround(t *testing.T) {
	const keeper, mob = int32(27181), int32(1)
	square := func(x, minZ int32) []*Territory {
		return []*Territory{{
			Name: "t", MinZ: minZ, MaxZ: minZ + 100,
			Nodes: []Point{{X: x, Y: 0}, {X: x + 1000, Y: 0}, {X: x + 1000, Y: 1000}, {X: x, Y: 1000}},
		}}
	}
	// The spot's territory is x 0 to 1000; the caller's starts at x.
	cases := []struct {
		name    string
		x, minZ int32
		aggro   int
		npc     int32
		change  func(*Maker)
		want    int32
	}{
		{name: "the same ground", aggro: 1000, npc: keeper, want: keeper},
		{name: "within reach", x: 1500, aggro: 1000, npc: keeper, want: keeper},
		{name: "beyond reach", x: 2500, aggro: 1000, npc: keeper},
		{name: "a shorter aggro range", x: 1500, aggro: 300, npc: keeper},
		{name: "beyond reach in height", minZ: 1500, aggro: 1000, npc: keeper},
		{name: "another monster", aggro: 1000, npc: mob},
		{name: "a caller with a spawn time", aggro: 1000, npc: keeper, change: func(m *Maker) { m.SpawnTime = spawn.ParseSpawnTime("siege_warfare_start(1)") }},
		{name: "a caller never up", aggro: 1000, npc: keeper, change: func(m *Maker) { m.NeverUp = true }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			npcs := map[int32]NPC{
				keeper: {ID: keeper, Type: "Monster", Level: 60, AggroRange: tt.aggro},
				mob:    {ID: mob, Type: "Monster", Level: 60, AggroRange: tt.aggro},
				2:      {ID: 2, Type: "Monster", Level: 51},
			}
			spot := &Maker{Name: "spot", Territories: square(0, 0), MaximumNPCs: 1, Spawns: []Spawn{{NPCID: 2, Total: 1}}}
			caller := &Maker{Name: "keeper_qm", Territories: square(tt.x, tt.minZ), MaximumNPCs: 1, Spawns: []Spawn{{NPCID: tt.npc, Total: 1}}}
			if tt.change != nil {
				tt.change(caller)
			}
			spots := (&Datapack{NPCs: npcs, Spawnlist: &Spawnlist{Makers: []*Maker{spot, caller}}}).Spots()
			if len(spots) == 0 || spots[0].Maker != "spot" {
				t.Fatalf("spots = %+v, want the spot first", spots)
			}
			if got := spots[0].HelperCaller; got != tt.want {
				t.Errorf("HelperCaller = %d, want %d", got, tt.want)
			}
		})
	}
}
