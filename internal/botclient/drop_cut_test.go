package botclient

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/item"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The cut fixture items: a recipe scroll among them, so indexScrollSources
// names the category too.
const (
	cutA int32 = 7001
	cutB int32 = 7002
	cutC int32 = 7003
	cutD int32 = 7004
)

// cutCase is a category of one unit a drop, and the share of the category's
// roll each item takes at the server (item.DropCategory.rollOrdered: one pick
// a roll over the running sum of the drops' chances, a drop past a sum of 100
// never drops and the one that crosses it gets the rest).
type cutCase struct {
	name string
	kind datapack.DropKind
	cat  float64
	// chances are the drops' chances in order; want their share in percent.
	chances, want []float64
}

var cutCases = []cutCase{
	{"under 100 is whole", datapack.DropKindDrop, 100, []float64{40, 30, 20}, []float64{40, 30, 20}},
	{"exactly 100 is whole", datapack.DropKindDrop, 100, []float64{50, 50}, []float64{50, 50}},
	{"float noise past 100 is no cut", datapack.DropKindDrop, 100, []float64{15.7, 23.74, 15.98, 21.79, 8.68, 14.11}, []float64{15.7, 23.74, 15.98, 21.79, 8.68, 14.11}},
	{"the crossing drop gets the rest", datapack.DropKindDrop, 100, []float64{85, 85}, []float64{85, 15}},
	{"the first takes it all", datapack.DropKindDrop, 100, []float64{100, 2.4, 0.49, 1}, []float64{100, 0, 0, 0}},
	{"a category chance scales the cut share", datapack.DropKindDrop, 50, []float64{85, 85}, []float64{85, 15}},
	{"currency is cut too", datapack.DropKindCurrency, 100, []float64{60, 60, 60}, []float64{60, 40, 0}},
	{"spoil is not cut", datapack.DropKindSpoil, 100, []float64{85, 85}, []float64{85, 85}},
}

func (c cutCase) category() datapack.DropCategory {
	cat := datapack.DropCategory{Kind: c.kind, Chance: c.cat}
	for i, ch := range c.chances {
		cat.Drops = append(cat.Drops, datapack.Drop{ItemID: cutA + int32(i), Min: 1, Max: 1, Chance: ch})
	}
	return cat
}

// TestDropCutSharedRoll: the units of each item a kill gives, as the bot counts
// them (indexDrops, rated by the item rolls), are the units the server's roll
// hands out (item.RollKillReward, many kills), for a category whose drops sum
// past 100 as for one that does not.
func TestDropCutSharedRoll(t *testing.T) {
	for _, tt := range cutCases {
		if tt.kind == datapack.DropKindCurrency {
			continue // indexDrops leaves adena out; the kill value test below holds it
		}
		for _, rate := range []float64{1, 3} {
			t.Run(tt.name, func(t *testing.T) {
				cat := tt.category()
				cats := []datapack.DropCategory{cat}
				rates := item.Rates{Item: rate, Spoil: rate, Currency: 1}
				const kills = 20000
				units := map[int32]float64{}
				for range kills {
					var pool item.SpoilPool
					pool.Mark(7)
					for _, d := range item.RollKillReward(cats, &pool, 1, false, rates, false) {
						units[d.ItemID] += float64(d.Count)
					}
					for _, s := range pool.Sweep() {
						units[s.ItemID] += float64(s.Count)
					}
				}
				ds := indexDrops(map[int32]datapack.NPC{1: {Drops: cats}})[1]
				r := DropRates{Item: rate, Spoil: rate, Currency: 1}
				for i, d := range cat.Drops {
					want := tt.want[i] / 100 * tt.cat / 100
					var each float64
					for _, x := range ds {
						if x.item == d.ItemID {
							each = x.RatedEach(r)
						}
					}
					if math.Abs(each-want*math.Ceil(rate)) > 1e-9 {
						t.Errorf("rate %v item %d: the bot counts %v units a kill, want %v", rate, d.ItemID, each, want*math.Ceil(rate))
					}
					if got := units[d.ItemID] / kills; math.Abs(got-each) > 0.02*math.Ceil(rate) {
						t.Errorf("rate %v item %d: the server's roll gives %.4f units a kill, the bot counts %v", rate, d.ItemID, got, each)
					}
				}
			})
		}
	}
}

// TestDropCutReaders: every reader of a category's chances counts the cut
// share: the drops, the kill and spoil values, the scroll sources and the
// supply ceiling.
func TestDropCutReaders(t *testing.T) {
	for _, tt := range cutCases {
		t.Run(tt.name, func(t *testing.T) {
			npcs := map[int32]datapack.NPC{1: {ID: 1, Name: "mob", Level: 10, Drops: []datapack.DropCategory{tt.category()}}}
			prices := map[int32]int32{}
			for i := range int32(8) {
				prices[cutA+i] = 2000
			}
			var kill, scroll [8]float64
			for i := range tt.chances {
				kill[i] = tt.want[i] / 100 * tt.cat / 100 * 1000
				if tt.kind != datapack.DropKindCurrency { // a scroll comes from DROP and SPOIL only
					scroll[i] = tt.want[i] * tt.cat / 100
				}
			}
			wantValue := 0.0
			for _, v := range kill {
				wantValue += v
			}
			values := indexKillValues(npcs, prices)
			if tt.kind == datapack.DropKindSpoil {
				values = indexSpoilValues(npcs, prices)
			}
			if got := values[1]; math.Abs(got-wantValue) > 1e-9 {
				t.Errorf("value %v, want %v", got, wantValue)
			}
			recipes := map[int32]datapack.Recipe{}
			for i := range tt.chances {
				recipes[int32(i)] = datapack.Recipe{ScrollID: cutA + int32(i)}
			}
			sources := indexScrollSources(npcs, recipes)
			for i := range tt.chances {
				var got float64
				for _, s := range sources[cutA+int32(i)] {
					got += s.Chance
				}
				if math.Abs(got-scroll[i]) > 1e-9 {
					t.Errorf("item %d scroll chance %v, want %v", cutA+int32(i), got, scroll[i])
				}
			}
			if tt.kind == datapack.DropKindCurrency {
				return // the supply ceiling counts DROP and SPOIL only
			}
			dp := &datapack.Datapack{
				NPCs:      npcs,
				Prices:    prices,
				Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{scoreMaker("m", "default_maker", nil, scoreSpawn(1, 1, time.Minute))}},
			}
			weight := 1.0
			if tt.kind == datapack.DropKindSpoil {
				weight = DefaultSupplyConfig().SpoilWeight
			}
			m := NewTravelMap(dp, DefaultSupplyConfig())
			for i := range tt.chances {
				// One spawn at respawn 60 s and KillFloor 60 s is 30 kills an hour.
				want := 30 * weight * tt.want[i] / 100 * tt.cat / 100
				if got := m.supply[cutA+int32(i)].perHour; math.Abs(got-want) > 1e-9 {
					t.Errorf("item %d S %v, want %v", cutA+int32(i), got, want)
				}
			}
		})
	}
}

// TestDropCutShipped: on the shipped datapack the cut touches the two
// categories whose DROP drops sum past 100 and no other: Bearded Keltir
// (18003) and Gigantic Chaos Golem (25512); a SPOIL category sums past 100 on
// no template the cut would move (spoil is never cut).
func TestDropCutShipped(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	hit := map[int32]bool{}
	for id, n := range dp.NPCs {
		for _, cat := range n.Drops {
			cut := false
			for d, chance := range dropChances(cat) {
				if chance != d.Chance {
					cut = true
				}
			}
			if cut {
				if cat.Kind == datapack.DropKindSpoil {
					t.Errorf("npc %d: a SPOIL category is cut", id)
				}
				hit[id] = true
			}
		}
	}
	if len(hit) != 2 || !hit[18003] || !hit[25512] {
		t.Errorf("the cut moves templates %v, want 18003 and 25512 only", hit)
	}
}

// TestDropChancesUncutIsBitForBit: a category the cut leaves whole yields each
// drop's own chance, bit for bit, even where the running sum of its chances
// carries float noise past 100: the present brain's numbers move for the cut
// categories alone.
func TestDropChancesUncutIsBitForBit(t *testing.T) {
	for _, tt := range cutCases {
		whole := true
		for i, c := range tt.chances {
			whole = whole && tt.want[i] == c
		}
		if !whole {
			continue
		}
		i := 0
		for d, chance := range dropChances(tt.category()) {
			if chance != d.Chance || d.Chance != tt.chances[i] {
				t.Errorf("%s: drop %d chance %v, want %v bit for bit", tt.name, i, chance, d.Chance)
			}
			i++
		}
		if i != len(tt.chances) {
			t.Errorf("%s: %d drops yielded, want %d", tt.name, i, len(tt.chances))
		}
	}
}
