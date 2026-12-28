package datapack

import (
	"fmt"
	"maps"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"
)

// TestSpotBeasts checks the FeedableBeasts of a spot's reading (#1627): an
// aggressive one is a threat that is no target, among the Neighbors (the
// maker's own too, under its MaximumNPCs) or, as a <private> of a master,
// among the Minions or NeighborPrivates; it makes no spot and raises nothing
// that is read of the monsters; a peaceful one is left out.
func TestSpotBeasts(t *testing.T) {
	ground := &Territory{Name: "g", MinZ: -3500, MaxZ: -3000, Nodes: []Point{{0, 0}, {1000, 0}, {1000, 1000}, {0, 1000}}}
	at := []*Territory{ground}
	orc := Combat{HP: 163, PAtk: 18.48, PDef: 61, AtkSpd: 247.42}
	beast := Combat{HP: 900, PAtk: 70, PDef: 90, AtkSpd: 300}
	npcs := map[int32]NPC{
		1: {ID: 1, Type: "Monster", Level: 10, AggroRange: 1000, ClanRange: 300, RunSpeed: 100, Combat: orc},
		2: {ID: 2, Type: "FeedableBeast", Level: 20, AggroRange: 1500, ClanRange: 900, RunSpeed: 300, Combat: beast, Exp: 500, Privates: []Private{{NPCID: 6}}},
		3: {ID: 3, Type: "FeedableBeast", Level: 30, Combat: beast},
		4: {ID: 4, Type: "Monster", Level: 12, AggroRange: 1000, Combat: orc},
		5: {ID: 5, Type: "FeedableBeast", Level: 14, AggroRange: 1000, Combat: beast, Exp: 70},
		6: {ID: 6, Type: "Monster", Level: 8, Combat: orc},
	}
	d := &Datapack{NPCs: npcs, Spawnlist: &Spawnlist{Makers: []*Maker{
		// Its master's rows name a beast and a peaceful one as privates; its
		// declared spawns are twice its cap.
		{Name: "own", Territories: at, MaximumNPCs: 4, Spawns: []Spawn{
			{NPCID: 1, Total: 2, Privates: []Private{{NPCID: 5}, {NPCID: 3}}},
			{NPCID: 2, Total: 4},
			{NPCID: 3, Total: 2},
		}},
		{Name: "next", Territories: at, MaximumNPCs: 10, Spawns: []Spawn{{NPCID: 4, Total: 3, Privates: []Private{{NPCID: 5}, {NPCID: 3}}}}},
		{Name: "beasts", Territories: at, MaximumNPCs: 10, Spawns: []Spawn{{NPCID: 5, Total: 1}}},
		{Name: "peaceful", Territories: at, MaximumNPCs: 10, Spawns: []Spawn{{NPCID: 3, Total: 5}}},
	}}}

	spots := d.Spots()
	makers := make([]string, len(spots))
	for i := range spots {
		makers[i] = spots[i].Maker
	}
	if want := []string{"own", "next"}; !slices.Equal(makers, want) {
		t.Fatalf("spots %v, want %v: beasts make no spot", makers, want)
	}
	counts := func(l []Neighbor) map[int32]float64 {
		m := map[int32]float64{}
		for _, n := range l {
			m[n.NPCID] = n.Count
		}
		return m
	}
	mob := func(id int32, count int) Mob {
		return Mob{NPCID: id, Level: npcs[id].Level, Count: count, Combat: npcs[id].Combat, Exp: npcs[id].Exp}
	}
	tests := []struct {
		name                 string
		spot                 Spot
		mobs, minions        []Mob
		neighbors, privates  map[int32]float64
		level, aggro, maxAgg int
	}{
		{
			name:    "own beasts, at the maker's cap, and a beast escorting an own monster",
			spot:    spots[0],
			mobs:    []Mob{mob(1, 2)},
			minions: []Mob{mob(5, 2)},
			// 4 beasts of 6 aggressive rows capped at 4; 1 of maker beasts.
			neighbors: map[int32]float64{2: 4.0 * 4 / 6, 4: 3, 5: 1},
			// The own beasts' private, and the next maker's beast escort.
			privates: map[int32]float64{5: 3, 6: 4.0 * 4 / 6},
			level:    10, aggro: 1000,
			maxAgg: 2 + 2,
		},
		{
			name:      "another maker's beasts",
			spot:      spots[1],
			mobs:      []Mob{mob(4, 3)},
			minions:   []Mob{mob(5, 3)},
			neighbors: map[int32]float64{1: 2.0 * 4 / 6, 2: 4.0 * 4 / 6, 5: 1},
			privates:  map[int32]float64{5: 2.0 * 4 / 6, 6: 4.0 * 4 / 6},
			level:     12, aggro: 1000,
			maxAgg: 3 + 3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.spot
			if !reflect.DeepEqual(s.Mobs, tt.mobs) || !reflect.DeepEqual(s.Monsters, tt.mobs) {
				t.Errorf("mobs %+v monsters %+v, want %+v: a beast is no target", s.Mobs, s.Monsters, tt.mobs)
			}
			if !reflect.DeepEqual(s.Minions, tt.minions) {
				t.Errorf("minions %+v, want %+v", s.Minions, tt.minions)
			}
			if got := counts(s.Neighbors); !nearCounts(got, tt.neighbors) {
				t.Errorf("neighbors %v, want %v", got, tt.neighbors)
			}
			if got := counts(s.NeighborPrivates); !nearCounts(got, tt.privates) {
				t.Errorf("neighbor privates %v, want %v", got, tt.privates)
			}
			if s.MinLevel != tt.level || s.MaxLevel != tt.level || s.AggroLevel != tt.level || s.AggroRange != tt.aggro || s.Aggressive != tt.maxAgg {
				t.Errorf("levels %d-%d aggro level %d range %d aggressive %d, want %d %d %d",
					s.MinLevel, s.MaxLevel, s.AggroLevel, s.AggroRange, s.Aggressive, tt.level, tt.aggro, tt.maxAgg)
			}
		})
	}
	if s := spots[0]; s.ClanRange != 300 || s.RunSpeed != 100 {
		t.Errorf("clan range %d run speed %v, want the monsters' 300 and 100", s.ClanRange, s.RunSpeed)
	}
}

// nearCounts reports whether a and b have the same kinds with counts equal to
// within rounding.
func nearCounts(a, b map[int32]float64) bool {
	return maps.EqualFunc(a, b, func(x, y float64) bool { return math.Abs(x-y) < 1e-9 })
}

// TestShippedSpotBeasts compares the shipped spots with their reading of the
// same spawnlist without the FeedableBeast templates (#1627): beasts change
// only Neighbors, by adding their own kinds, of the rune06 spots around them.
func TestShippedSpotBeasts(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set; skipping the shipped datapack")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	npcs := maps.Clone(dp.NPCs)
	maps.DeleteFunc(npcs, func(_ int32, n NPC) bool { return n.Type == "FeedableBeast" })
	was, now := (&Datapack{NPCs: npcs, Spawnlist: dp.Spawnlist}).Spots(), dp.Spots()
	if len(was) != len(now) {
		t.Fatalf("%d spots, %d without beasts: a beast must make or drop none", len(now), len(was))
	}
	isBeast := func(n Neighbor) bool { return dp.NPCs[n.NPCID].Type == "FeedableBeast" }

	var changed []string
	for i := range now {
		a, b := was[i], now[i]
		if reflect.DeepEqual(a, b) {
			continue
		}
		changed = append(changed, b.Maker)
		var beasts float64
		for _, n := range b.Neighbors {
			if isBeast(n) {
				beasts += n.Count
			}
		}
		t.Logf("%s: levels %d-%d, %d aggressive, own share %.3f, neighbors %.2f -> %.2f, beasts %.2f",
			b.Maker, b.MinLevel, b.MaxLevel, b.Aggressive, b.OwnShare(), a.NeighborCount(), b.NeighborCount(), beasts)
		others := slices.DeleteFunc(slices.Clone(b.Neighbors), isBeast)
		if beasts == 0 || !slices.EqualFunc(a.Neighbors, others, func(x, y Neighbor) bool { return reflect.DeepEqual(x, y) }) {
			t.Errorf("%s: neighbors %+v, without beasts %+v: want the same and beasts", b.Maker, b.Neighbors, a.Neighbors)
		}
		a.Neighbors, b.Neighbors = nil, nil
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s: more than the neighbors changed:\n%+v\n%+v", b.Maker, a, b)
		}
	}
	slices.Sort(changed)

	// The spots whose maker spawns beasts, and 09m1, which spawns none and
	// is overlapped by the territory of 08m1's. 03m1 and 04m1 spawn beasts
	// only and are no spots; there is no 21m1 among them.
	var want, own []string
	for i := 1; i <= 42; i++ {
		if i != 3 && i != 4 && i != 21 {
			want = append(want, fmt.Sprintf("rune06_2115_%02dm1", i))
		}
	}
	for _, m := range dp.Spawnlist.Makers {
		spawnsBeast := slices.ContainsFunc(m.Spawns, func(sp Spawn) bool { return dp.NPCs[sp.NPCID].Type == "FeedableBeast" })
		if spawnsBeast && slices.ContainsFunc(now, func(s Spot) bool { return s.Maker == m.Name }) {
			own = append(own, m.Name)
		}
	}
	slices.Sort(own)
	if !slices.Equal(changed, want) {
		t.Errorf("changed spots %v, want %v", changed, want)
	}
	if rest := slices.DeleteFunc(slices.Clone(want), func(n string) bool { return n == "rune06_2115_09m1" }); !slices.Equal(own, rest) {
		t.Errorf("spots that spawn beasts %v, want %v", own, rest)
	}
}
