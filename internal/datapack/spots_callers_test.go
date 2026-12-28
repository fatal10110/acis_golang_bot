package datapack

import "testing"

// square is a territory of side 100 whose low corner is (x, y), over
// minZ..maxZ.
func square(x, y, minZ, maxZ int32) *Territory {
	return &Territory{MinZ: minZ, MaxZ: maxZ, Nodes: []Point{{X: x, Y: y}, {X: x + 100, Y: y}, {X: x + 100, Y: y + 100}, {X: x, Y: y + 100}}}
}

// TestMarkCallers holds that a spot within a helper caller's aggro range of
// its territory is marked, and no other (#1628).
func TestMarkCallers(t *testing.T) {
	const gravekeeper = 27181
	home := square(0, 0, 0, 200)
	for _, tc := range []struct {
		name  string
		npc   int32
		aggro int
		spot  *Territory
		want  int32
	}{
		{"over the caller's ground", gravekeeper, 1000, square(50, 50, 0, 200), gravekeeper},
		{"the gap inside the range", gravekeeper, 1000, square(1000, 0, 0, 200), gravekeeper},
		{"the gap past the range", gravekeeper, 1000, square(1101, 0, 0, 200), 0},
		{"a corner inside the range", gravekeeper, 1000, square(750, 750, 0, 200), gravekeeper},
		{"a corner past the range", gravekeeper, 1000, square(850, 850, 0, 200), 0},
		{"a long edge inside the range, its corners past it", gravekeeper, 1000, &Territory{MinZ: 0, MaxZ: 200, Nodes: []Point{{X: 900, Y: -5000}, {X: 900, Y: 5000}, {X: 1200, Y: 0}}}, gravekeeper},
		{"the caller's ground deep inside the spot's", gravekeeper, 1000, &Territory{MinZ: 0, MaxZ: 200, Nodes: []Point{{X: -3000, Y: -3000}, {X: 3000, Y: -3000}, {X: 3000, Y: 3000}, {X: -3000, Y: 3000}}}, gravekeeper},
		{"near on the plane, a floor above", gravekeeper, 1000, square(50, 50, 1300, 1400), 0},
		{"the plane and the floor gap together", gravekeeper, 1000, square(900, 0, 800, 900), 0},
		{"a caller that does not attack on sight", gravekeeper, 0, square(50, 50, 0, 200), 0},
		{"a monster that calls no helpers", 20666, 1000, square(50, 50, 0, 200), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &Datapack{
				NPCs:      map[int32]NPC{tc.npc: {ID: tc.npc, AggroRange: tc.aggro}},
				Spawnlist: &Spawnlist{Makers: []*Maker{{Name: "home_qm", Territories: []*Territory{home}, Spawns: []Spawn{{NPCID: tc.npc, Total: 1}}}}},
			}
			spots := []Spot{{Territory: tc.spot}}
			d.markCallers(spots)
			if got := spots[0].Caller; got != tc.want {
				t.Fatalf("Caller = %d, want %d", got, tc.want)
			}
			if spots[0].Unfarmable() != (tc.want != 0) {
				t.Errorf("Unfarmable = %v", spots[0].Unfarmable())
			}
		})
	}
}

// TestSpotsMarkCallers holds that Spots marks what a caller reaches.
func TestSpotsMarkCallers(t *testing.T) {
	const gravekeeper, wolf = 27181, 20666
	d := &Datapack{
		NPCs: map[int32]NPC{gravekeeper: {ID: gravekeeper, Type: "Monster", AggroRange: 1000}, wolf: {ID: wolf, Type: "Monster", Level: 52}},
		Spawnlist: &Spawnlist{Makers: []*Maker{
			{Name: "home_qm", Territories: []*Territory{square(0, 0, 0, 200)}, Spawns: []Spawn{{NPCID: gravekeeper, Total: 1}}},
			{Name: "near", Territories: []*Territory{square(500, 0, 0, 200)}, Spawns: []Spawn{{NPCID: wolf, Total: 1}}},
			{Name: "far", Territories: []*Territory{square(9000, 0, 0, 200)}, Spawns: []Spawn{{NPCID: wolf, Total: 1}}},
		}},
	}
	got := map[string]int32{}
	for _, sp := range d.Spots() {
		got[sp.Maker] = sp.Caller
	}
	if len(got) != 2 || got["near"] != gravekeeper || got["far"] != 0 {
		t.Fatalf("callers by spot = %v, want the near spot's alone", got)
	}
}
