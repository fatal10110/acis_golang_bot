package datapack

import (
	"math"
	"testing"
)

// TestSpotNeighbors checks the neighbors of a spot (#1110): the aggressive
// monsters of other makers within their aggro range of its territory, in 3D,
// weighed by the share of the spot they reach.
func TestSpotNeighbors(t *testing.T) {
	orc := Combat{HP: 163, PAtk: 18.48, PDef: 61, AtkSpd: 247.42}
	npcs := map[int32]NPC{
		1: {ID: 1, Type: "Monster", Level: 10, AggroRange: 3000, Combat: orc},
		2: {ID: 2, Type: "Monster", Level: 12, AggroRange: 500, Combat: orc},
		3: {ID: 3, Type: "Monster", Level: 12, Combat: orc}, // passive
		4: {ID: 4, Type: "RaidBoss", Level: 40, AggroRange: 500, Combat: orc},
		5: {ID: 5, Type: "Monster", Level: 12, AggroRange: 3000, Combat: orc},
		6: {ID: 6, Type: "Folk", Level: 12, AggroRange: 500},
		7: {ID: 7, Type: "Monster", Level: 12, AggroRange: 3000, Combat: orc},
		8: {ID: 8, Type: "Monster", Level: 12, AggroRange: 100, Combat: orc},
		// A quest block template.
		27500: {ID: 27500, Type: "Monster", Level: 12, AggroRange: 500, Combat: orc},
	}
	rect := func(name string, x0, y0, x1, y1, z0, z1 int32) *Territory {
		return &Territory{Name: name, MinZ: z0, MaxZ: z1, Nodes: []Point{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}}
	}
	spotT := rect("spot", 0, 0, 1000, 1000, -100, 100)
	own := &Maker{Name: "spot", Territories: []*Territory{spotT}, Spawns: []Spawn{{NPCID: 1, Total: 2}}}
	tests := []struct {
		name  string
		maker *Maker
		// night marks the spot's own maker as a night one (IsNight).
		night bool
		// want is the count of each neighbor kind.
		want map[int32]float64
	}{
		{
			name:  "out of range on the plane",
			maker: &Maker{Name: "n", Territories: []*Territory{rect("n", 1600, 0, 2600, 1000, -100, 100)}, Spawns: []Spawn{{NPCID: 2, Total: 4}}},
		},
		{
			name:  "in range in the plane, out of range in Z",
			maker: &Maker{Name: "n", Territories: []*Territory{rect("n", 1200, 0, 1500, 1000, 600, 800)}, Spawns: []Spawn{{NPCID: 2, Total: 4}}},
		},
		{
			name:  "everything in reach: its whole count, a kind of the spot's own too",
			maker: &Maker{Name: "n", Territories: []*Territory{rect("n", 1100, 400, 1110, 410, -100, 100)}, Spawns: []Spawn{{NPCID: 5, Total: 4}, {NPCID: 1, Total: 3}}},
			want:  map[int32]float64{5: 4, 1: 3},
		},
		{
			name: "half a spot in reach, spread over a big territory",
			// 500 to 2000 on x covers the samples at x >= 437 (63 from the edge,
			// under the range 100): five of eight columns; its density is
			// pi * 100^2 over its 1.5e6 area.
			maker: &Maker{Name: "n", Territories: []*Territory{rect("n", 500, 0, 2000, 1000, -100, 100)}, Spawns: []Spawn{{NPCID: 8, Total: 100}}},
			want:  map[int32]float64{8: 100 * math.Pi * 100 * 100 / 1.5e6 * 0.625},
		},
		{
			name: "a second territory of the maker reaches when the first does not",
			maker: &Maker{Name: "n", Territories: []*Territory{
				rect("far", 5000, 0, 5100, 100, -100, 100), rect("near", 1100, 400, 1110, 410, -100, 100),
			}, Spawns: []Spawn{{NPCID: 5, Total: 4}}},
			want: map[int32]float64{5: 4},
		},
		{
			name:  "passive, folk and quest-mob spawns are not neighbors",
			maker: &Maker{Name: "n", Territories: []*Territory{rect("n", 1100, 400, 1110, 410, -100, 100)}, Spawns: []Spawn{{NPCID: 3, Total: 4}, {NPCID: 6, Total: 4}, {NPCID: 27500, Total: 4}, {NPCID: 2, Total: 4, Respawn: NoRespawn}}},
		},
		{
			name:  "a maker the spot list leaves out still counts: banned areas",
			maker: &Maker{Name: "n", Territories: []*Territory{rect("n", 1100, 400, 1110, 410, -100, 100)}, Banned: []*Territory{rect("b", 1100, 400, 1101, 401, -100, 100)}, Spawns: []Spawn{{NPCID: 5, Total: 4}}},
			want:  map[int32]float64{5: 4},
		},
		{
			name:  "a maker the spot list leaves out still counts: a boss",
			maker: &Maker{Name: "n", Territories: []*Territory{rect("n", 1100, 400, 1110, 410, -100, 100)}, Spawns: []Spawn{{NPCID: 4, Total: 1}}, MaximumNPCs: 1},
			// 19 of the 64 samples are within 500 of it.
			want: map[int32]float64{4: 19.0 / 64},
		},
		{
			name:  "a maker the spot list leaves out still counts: a quest maker",
			maker: &Maker{Name: "gludio32_qm1725_00m1", Territories: []*Territory{rect("n", 1100, 400, 1110, 410, -100, 100)}, Spawns: []Spawn{{NPCID: 5, Total: 4}}},
			want:  map[int32]float64{5: 4},
		},
		{
			name:  "an event the spot is not on is left out",
			maker: &Maker{Name: "n", Event: "lunar", Territories: []*Territory{rect("n", 1100, 400, 1110, 410, -100, 100)}, Spawns: []Spawn{{NPCID: 5, Total: 4}}},
		},
		{
			name:  "the other half of a day and night pair is left out",
			night: true,
			maker: &Maker{Name: "n", Params: map[string]string{"IsNight": "1"}, Territories: []*Territory{rect("n", 1100, 400, 1110, 410, -100, 100)}, Spawns: []Spawn{{NPCID: 5, Total: 4}}},
		},
		{
			name:  "the maker's cap bounds its count",
			maker: &Maker{Name: "n", MaximumNPCs: 5, Territories: []*Territory{rect("n", 1100, 400, 1110, 410, -100, 100)}, Spawns: []Spawn{{NPCID: 5, Total: 8}, {NPCID: 7, Total: 2}}},
			want:  map[int32]float64{5: 4, 7: 1},
		},
		{
			name:  "a fixed position is a point, weighed by its chance",
			maker: &Maker{Name: "n", Spawns: []Spawn{{NPCID: 5, Total: 10, Positions: []Position{{X: 1100, Y: 500, Z: 0, Chance: 30}, {X: 90000, Y: 500, Z: 0, Chance: 70}}}}},
			want:  map[int32]float64{5: 3},
		},
		{
			name:  "a maker with no territory strays 200 from its position",
			maker: &Maker{Name: "n", Spawns: []Spawn{{NPCID: 2, Total: 2, Positions: []Position{{X: 1650, Y: 500, Z: 0}}}}},
			// 650 from the spot's edge: out of the range 500, in with the
			// drift 200: the samples at x >= 937... 1650-937 = 713 > 700, none.
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			owner := *own
			if tt.night {
				owner.Params = map[string]string{"IsNight": "0"}
			}
			d := &Datapack{NPCs: npcs, Spawnlist: &Spawnlist{Makers: []*Maker{&owner, tt.maker}}}
			got := d.Spots()
			if len(got) < 1 || got[0].Maker != "spot" {
				t.Fatalf("Spots = %+v, want the spot first", got)
			}
			s := got[0]
			have := map[int32]float64{}
			for _, n := range s.Neighbors {
				have[n.NPCID] = n.Count
			}
			if len(have) != len(tt.want) {
				t.Fatalf("Neighbors = %+v, want kinds %v", s.Neighbors, tt.want)
			}
			for id, want := range tt.want {
				if c, ok := have[id]; !ok || math.Abs(c-want) > 1e-6*math.Max(1, want) {
					t.Errorf("neighbor %d count = %v (%v), want %v", id, c, ok, want)
				}
			}
			// The neighbors change nothing else of the spot.
			if s.Aggressive != 2 || len(s.Mobs) != 1 || len(s.Monsters) != 1 || s.AggroRange != 3000 {
				t.Errorf("spot = aggressive %d, %d mobs, %d monsters, range %d, want its own 2, 1, 1, 3000", s.Aggressive, len(s.Mobs), len(s.Monsters), s.AggroRange)
			}
		})
	}
}

// TestSpotNeighborsOwnMakerAndOrder checks a spot is never its own neighbor
// and that two spots are neighbors of each other, in spawnlist order, the
// kinds of a spot by template id.
func TestSpotNeighborsOwnMakerAndOrder(t *testing.T) {
	orc := Combat{HP: 163, PAtk: 18.48, PDef: 61, AtkSpd: 247.42}
	npcs := map[int32]NPC{
		1: {ID: 1, Type: "Monster", Level: 10, AggroRange: 3000, Combat: orc},
		2: {ID: 2, Type: "Monster", Level: 12, AggroRange: 3000, Combat: orc},
	}
	sq := func(name string, x int32) *Territory {
		return &Territory{Name: name, MinZ: -100, MaxZ: 100, Nodes: []Point{{x, 0}, {x + 100, 0}, {x + 100, 100}, {x, 100}}}
	}
	a := &Maker{Name: "a", Territories: []*Territory{sq("a", 0)}, Spawns: []Spawn{{NPCID: 2, Total: 1}}}
	b := &Maker{Name: "b", Territories: []*Territory{sq("b", 500)}, Spawns: []Spawn{{NPCID: 1, Total: 1}, {NPCID: 2, Total: 2}}}
	d := &Datapack{NPCs: npcs, Spawnlist: &Spawnlist{Makers: []*Maker{a, b}}}
	got := d.Spots()
	if len(got) != 2 || got[0].Maker != "a" || got[1].Maker != "b" {
		t.Fatalf("Spots = %v, want a then b", got)
	}
	if n := got[0].Neighbors; len(n) != 2 || n[0].NPCID != 1 || n[0].Count != 1 || n[1].NPCID != 2 || n[1].Count != 2 {
		t.Errorf("a's Neighbors = %+v, want b's 1 of 1 and 2 of 2", n)
	}
	if n := got[1].Neighbors; len(n) != 1 || n[0].NPCID != 2 || n[0].Count != 1 {
		t.Errorf("b's Neighbors = %+v, want a's 1 of 2", n)
	}
	if c := got[0].NeighborCount(); c != 3 {
		t.Errorf("NeighborCount = %v, want 3", c)
	}
}

// TestSpotOwnShare checks the share of a spot's own monsters a bot has about
// it (#1110): the disc of aggro plus clan range over the area, at most 1, 1
// with no area, and never zero.
func TestSpotOwnShare(t *testing.T) {
	tests := []struct {
		name string
		spot Spot
		want float64
	}{
		{name: "a disc inside the area", spot: Spot{Area: 4e6, AggroRange: 500, ClanRange: 500}, want: math.Pi * 1e6 / 4e6},
		{name: "the area inside the disc", spot: Spot{Area: 1e5, AggroRange: 500, ClanRange: 500}, want: 1},
		{name: "no area", spot: Spot{AggroRange: 500}, want: 1},
		{name: "no range", spot: Spot{Area: 1e6}, want: ownShareFloor},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.spot.OwnShare(); math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("OwnShare = %v, want %v", got, tt.want)
			}
		})
	}
}
