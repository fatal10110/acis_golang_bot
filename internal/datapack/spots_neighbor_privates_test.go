package datapack

import (
	"math"
	"os"
	"sort"
	"testing"
)

// TestSpotNeighborPrivates checks the minions of a spot's neighbors (#1108,
// #1501): a Troop Leader of another maker is a neighbor, and its three
// privates are the spot's NeighborPrivates, each with its master's count; the
// neighbors themselves and the pack size they make stay as they were.
func TestSpotNeighborPrivates(t *testing.T) {
	orc := Combat{HP: 163, PAtk: 18.48, PDef: 61, AtkSpd: 247.42}
	npcs := map[int32]NPC{
		1: {ID: 1, Type: "Monster", Level: 10, AggroRange: 3000, Combat: orc},
		// The leader: the template has no privates, the spawn carries them.
		20767: {ID: 20767, Type: "Monster", Level: 40, AggroRange: 3000, Combat: orc},
		20768: {ID: 20768, Type: "Monster", Level: 38, Combat: orc}, // passive, as a private may be
		20769: {ID: 20769, Type: "Monster", Level: 39, AggroRange: 500, Combat: orc},
		20770: {ID: 20770, Type: "Monster", Level: 40, AggroRange: 500, Combat: orc},
		// A master whose template carries one private.
		30: {ID: 30, Type: "Monster", Level: 20, AggroRange: 3000, Combat: orc, Privates: []Private{{NPCID: 20768}}},
		// A passive master: it is no neighbor, and brings nothing.
		31: {ID: 31, Type: "Monster", Level: 20, Combat: orc, Privates: []Private{{NPCID: 20768}}},
		40: {ID: 40, Type: "Folk", Level: 20, Combat: orc},
	}
	rect := func(x0, y0, x1, y1 int32) *Territory {
		return &Territory{Name: "n", MinZ: -100, MaxZ: 100, Nodes: []Point{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}}
	}
	near := []*Territory{rect(1100, 400, 1110, 410)}
	priv := func(ids ...int32) []Private {
		var out []Private
		for _, id := range ids {
			out = append(out, Private{NPCID: id, Weight: 1})
		}
		return out
	}
	tests := []struct {
		name  string
		maker *Maker
		// want are the neighbors' privates by template, wantNeighbors the
		// neighbors.
		want, wantNeighbors map[int32]float64
	}{
		{
			name:          "a troop leader and its three privates",
			maker:         &Maker{Name: "n", Territories: near, Spawns: []Spawn{{NPCID: 20767, Total: 3, Privates: priv(20768, 20769, 20770)}}},
			wantNeighbors: map[int32]float64{20767: 3},
			want:          map[int32]float64{20768: 3, 20769: 3, 20770: 3},
		},
		{
			name:          "the spawn's privates replace the template's",
			maker:         &Maker{Name: "n", Territories: near, Spawns: []Spawn{{NPCID: 30, Total: 2, Privates: priv(20770)}}},
			wantNeighbors: map[int32]float64{30: 2},
			want:          map[int32]float64{20770: 2},
		},
		{
			name:          "the template's privates when the spawn has none",
			maker:         &Maker{Name: "n", Territories: near, Spawns: []Spawn{{NPCID: 30, Total: 2}}},
			wantNeighbors: map[int32]float64{30: 2},
			want:          map[int32]float64{20768: 2},
		},
		{
			name:          "a private is one a row for each master, the same kind twice",
			maker:         &Maker{Name: "n", Territories: near, Spawns: []Spawn{{NPCID: 20767, Total: 2, Privates: priv(20768, 20768)}}},
			wantNeighbors: map[int32]float64{20767: 2},
			want:          map[int32]float64{20768: 4},
		},
		{
			name:          "masters of two spawns add up",
			maker:         &Maker{Name: "n", Territories: near, Spawns: []Spawn{{NPCID: 20767, Total: 2, Privates: priv(20768)}, {NPCID: 30, Total: 3}}},
			wantNeighbors: map[int32]float64{20767: 2, 30: 3},
			want:          map[int32]float64{20768: 5},
		},
		{
			name:          "a private that is no monster or no template is left out",
			maker:         &Maker{Name: "n", Territories: near, Spawns: []Spawn{{NPCID: 20767, Total: 2, Privates: priv(40, 99999, 20770)}}},
			wantNeighbors: map[int32]float64{20767: 2},
			want:          map[int32]float64{20770: 2},
		},
		{
			// On top of the spot, where even a passive monster is within reach.
			name:  "a passive master brings none",
			maker: &Maker{Name: "n", Territories: []*Territory{rect(0, 0, 1000, 1000)}, Spawns: []Spawn{{NPCID: 31, Total: 2}, {NPCID: 20767, Total: 0, Privates: priv(20768)}}},
		},
		{
			name:          "the maker's cap scales its masters and so their privates",
			maker:         &Maker{Name: "n", MaximumNPCs: 3, Territories: near, Spawns: []Spawn{{NPCID: 20767, Total: 6, Privates: priv(20768, 20769)}}},
			wantNeighbors: map[int32]float64{20767: 3},
			want:          map[int32]float64{20768: 3, 20769: 3},
		},
		{
			name:  "a master out of reach brings none",
			maker: &Maker{Name: "n", Territories: []*Territory{rect(20000, 0, 21000, 1000)}, Spawns: []Spawn{{NPCID: 20767, Total: 3, Privates: priv(20768)}}},
		},
		{
			name:          "a fixed position weighs its chance, the privates with it",
			maker:         &Maker{Name: "n", Spawns: []Spawn{{NPCID: 20767, Total: 10, Privates: priv(20768), Positions: []Position{{X: 1100, Y: 500, Z: 0, Chance: 30}, {X: 90000, Y: 500, Z: 0, Chance: 70}}}}},
			wantNeighbors: map[int32]float64{20767: 3},
			want:          map[int32]float64{20768: 3},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			own := &Maker{Name: "spot", Territories: []*Territory{rect(0, 0, 1000, 1000)}, Spawns: []Spawn{{NPCID: 1, Total: 2}}}
			d := &Datapack{NPCs: npcs, Spawnlist: &Spawnlist{Makers: []*Maker{own, tt.maker}}}
			got := d.Spots()
			if len(got) < 1 || got[0].Maker != "spot" {
				t.Fatalf("Spots = %+v, want the spot first", got)
			}
			s := got[0]
			check := func(what string, have []Neighbor, want map[int32]float64) {
				m := map[int32]float64{}
				for _, n := range have {
					m[n.NPCID] = n.Count
					if n.Combat == nil || n.Combat.HP == 0 {
						t.Errorf("%s %d has no combat stats", what, n.NPCID)
					}
				}
				if len(m) != len(have) || len(m) != len(want) {
					t.Fatalf("%s = %+v, want kinds %v", what, have, want)
				}
				for id, w := range want {
					if c := m[id]; math.Abs(c-w) > 1e-6*math.Max(1, w) {
						t.Errorf("%s %d count = %v, want %v", what, id, c, w)
					}
				}
			}
			check("Neighbors", s.Neighbors, tt.wantNeighbors)
			check("NeighborPrivates", s.NeighborPrivates, tt.want)
			// The privates are in no count of the neighbors.
			var count, priv float64
			for _, c := range tt.wantNeighbors {
				count += c
			}
			for _, c := range tt.want {
				priv += c
			}
			if got := s.NeighborCount(); math.Abs(got-count) > 1e-6 {
				t.Errorf("NeighborCount = %v, want %v", got, count)
			}
			if got := s.NeighborPrivateCount(); math.Abs(got-priv) > 1e-6 {
				t.Errorf("NeighborPrivateCount = %v, want %v", got, priv)
			}
			// The privates change nothing else of the spot.
			if s.Aggressive != 2 || len(s.Mobs) != 1 || len(s.Minions) != 0 || len(s.Monsters) != 1 {
				t.Errorf("spot = aggressive %d, %d mobs, %d minions, %d monsters, want its own 2, 1, 0, 1", s.Aggressive, len(s.Mobs), len(s.Minions), len(s.Monsters))
			}
		})
	}
}

// TestSpotNeighborPrivatesShared checks a kind's combat stats are shared by
// every spot and by neighbor and private alike, and that a kind that is both a
// neighbor and a private is counted once in each.
func TestSpotNeighborPrivatesShared(t *testing.T) {
	orc := Combat{HP: 163, PAtk: 18.48, PDef: 61, AtkSpd: 247.42}
	npcs := map[int32]NPC{
		1: {ID: 1, Type: "Monster", Level: 10, AggroRange: 3000, Combat: orc},
		2: {ID: 2, Type: "Monster", Level: 12, AggroRange: 3000, Combat: orc, Privates: []Private{{NPCID: 3}}},
		3: {ID: 3, Type: "Monster", Level: 12, AggroRange: 3000, Combat: orc},
	}
	n := &Maker{
		Name: "n", Territories: []*Territory{{Name: "n", MinZ: -100, MaxZ: 100, Nodes: []Point{{1100, 400}, {1110, 400}, {1110, 410}, {1100, 410}}}},
		Spawns: []Spawn{{NPCID: 2, Total: 2}, {NPCID: 3, Total: 5}},
	}
	own := &Maker{Name: "spot", Territories: []*Territory{{Name: "s", MinZ: -100, MaxZ: 100, Nodes: []Point{{0, 0}, {1000, 0}, {1000, 1000}, {0, 1000}}}}, Spawns: []Spawn{{NPCID: 1, Total: 2}}}
	d := &Datapack{NPCs: npcs, Spawnlist: &Spawnlist{Makers: []*Maker{own, n}}}
	s := d.Spots()[0]
	if len(s.Neighbors) != 2 || s.Neighbors[0].NPCID != 2 || s.Neighbors[0].Count != 2 || s.Neighbors[1].NPCID != 3 || s.Neighbors[1].Count != 5 {
		t.Fatalf("Neighbors = %+v, want 2 of 2 and 5 of 3", s.Neighbors)
	}
	if len(s.NeighborPrivates) != 1 || s.NeighborPrivates[0].NPCID != 3 || s.NeighborPrivates[0].Count != 2 {
		t.Fatalf("NeighborPrivates = %+v, want 2 of 3", s.NeighborPrivates)
	}
	if s.NeighborPrivates[0].Combat != s.Neighbors[1].Combat {
		t.Error("a kind's combat stats are not shared by its neighbor and private entries")
	}
}

// TestShippedNeighborPrivates checks the neighbors' privates of the shipped
// spots (#1108, #1501): wherever a Timak Orc Troop Leader (20767) is a
// neighbor, its three privates (20768, 20769, 20770) are neighbors' privates
// with at least its count, and logs how many the privates add to a spot's
// pack. It skips without BOT_DATAPACK_XML.
func TestShippedNeighborPrivates(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	spots := dp.Spots()
	var counts []float64
	leaders, with := 0, 0
	for i := range spots {
		s := &spots[i]
		have := map[int32]float64{}
		for _, n := range s.NeighborPrivates {
			have[n.NPCID] = n.Count
		}
		for _, n := range s.Neighbors {
			if n.NPCID != 20767 {
				continue
			}
			leaders++
			for _, id := range []int32{20768, 20769, 20770} {
				if have[id] < n.Count-1e-9 {
					t.Errorf("spot %s: leaders %v but privates %d %v", s.Maker, n.Count, id, have[id])
				}
			}
		}
		if len(s.NeighborPrivates) > 0 {
			with++
			counts = append(counts, s.NeighborPrivateCount())
		}
	}
	if leaders == 0 {
		t.Error("no spot has a Troop Leader as a neighbor")
	}
	sort.Float64s(counts)
	q := func(p float64) float64 { return counts[int(p*float64(len(counts)-1))] }
	t.Logf("%d spots, %d with neighbors' privates, %d with a Troop Leader about; privates a bot has about it: p50=%.2f p90=%.2f max=%.2f", len(spots), with, leaders, q(.5), q(.9), q(1))
}
