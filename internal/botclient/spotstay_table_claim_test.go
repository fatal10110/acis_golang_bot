package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The claim and earning orders under the spot table (FE3b, #1111). They are
// white-box over the spot value and earning fixtures (valueSpots, earnSpot):
// the spec suite's builders cannot reach the travel map's kill values.

// deadlyAt feeds table with hours and deaths at spot for brain b's band and
// role, at its pick's time.
func deadlyAt(b *Brain, table *SpotTable, spot int, hours, deaths float64) {
	table.Feed(spot, b.world.Self.Level, b.persona.Role, hours, deaths, at(0))
}

// TestSpotTableClaimValue: the spot value a hunter ranks by is scaled by the
// deaths an hour the table holds of each spot, for its band and role; the
// walk and the other keys stay as they were, and a bot with no table, a free
// table, an empty one and one of another band or role claims as before.
func TestSpotTableClaimValue(t *testing.T) {
	gem := earnSpot("gem", 3000)
	gem.Mobs = []datapack.Mob{{NPCID: valueGemMob, Level: 5, Count: 5, Combat: giantToad}}
	gem.Monsters = gem.Mobs
	ore := earnSpot("ore", 1000)
	ore.Mobs = []datapack.Mob{{NPCID: valueOreMob, Level: 5, Count: 5, Combat: giantToad}}
	ore.Monsters = ore.Mobs
	spots := []datapack.Spot{ore, gem}
	tests := []struct {
		name  string
		price float64
		feed  func(b *Brain, t *SpotTable)
		want  int
	}{
		{name: "no table: the gems, the better paid", want: 1},
		{name: "an empty table", price: 1, feed: func(*Brain, *SpotTable) {}, want: 1},
		{name: "the gems kill, the price 1", price: 1, feed: func(b *Brain, t *SpotTable) {
			deadlyAt(b, t, 0, 100, 0)
			deadlyAt(b, t, 1, 100, 5000)
		}, want: 0},
		{name: "the gems kill, a free table", price: 0, feed: func(b *Brain, t *SpotTable) {
			deadlyAt(b, t, 0, 100, 0)
			deadlyAt(b, t, 1, 100, 5000)
		}, want: 1},
		{name: "the gems kill another band", price: 1, feed: func(b *Brain, t *SpotTable) {
			t.Feed(1, b.world.Self.Level+tableBandWidth, b.persona.Role, 10, 200, at(0))
		}, want: 1},
		{name: "the gems kill another role", price: 1, feed: func(b *Brain, t *SpotTable) {
			t.Feed(1, b.world.Self.Level, RoleSupport+1, 10, 200, at(0))
		}, want: 1},
		{name: "both kill alike: the better paid still", price: 1, feed: func(b *Brain, t *SpotTable) {
			deadlyAt(b, t, 0, 10, 10)
			deadlyAt(b, t, 1, 10, 10)
		}, want: 1},
		{name: "the deaths are old", price: 1, feed: func(b *Brain, t *SpotTable) {
			t.Feed(1, b.world.Self.Level, b.persona.Role, 10, 200, at(0).Add(-30*tableHalfLife))
			deadlyAt(b, t, 0, 10, 0)
		}, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newValueBrain(t, valueNPCs(), spots...)
			if tt.feed != nil {
				b.cfg.SpotTable = NewSpotTable(tt.price)
				tt.feed(b, b.cfg.SpotTable)
			}
			b.pickSpot(at(time.Second))
			if v := &b.spot; !v.held || v.idx != tt.want {
				t.Fatalf("spot %d held %v, want %d", v.idx, v.held, tt.want)
			}
		})
	}
}

// TestSpotTableClaimOrderKeys: the table scales a value and leaves its key
// order: a spot with no value (the walk alone ranks it) is not touched
// however deadly the table says it is, and the map keeps its keys.
func TestSpotTableClaimOrderKeys(t *testing.T) {
	b := newValueBrain(t, valueNPCs(), valueSpots()...)
	table := NewSpotTable(1)
	b.cfg.SpotTable = table
	deadlyAt(b, table, 0, 10, 10)
	deadlyAt(b, table, 1, 10, 0)
	values := map[int]float64{0: 100, 1: 100}
	b.tableScale(values, at(0))
	if len(values) != 2 || !(values[0] < values[1]) || values[1] > 100 || values[1] <= 0 {
		t.Fatalf("scaled values %v: want the deadly spot below the other, both kept and positive", values)
	}
	var none map[int]float64
	b.tableScale(none, at(0))
	if none != nil {
		t.Fatalf("a nil map became %v", none)
	}
	// Spots no value ranks stay as the walk orders them: no hunt value, no
	// scaled key.
	b = newSpotBrain(t, 6, earnSpot("near", 1000), earnSpot("far", 3000))
	b.cfg.SpotTable = NewSpotTable(1)
	deadlyAt(b, b.cfg.SpotTable, 0, 10, 100)
	b.pickSpot(at(time.Second))
	if v := &b.spot; !v.held || v.idx != 0 {
		t.Fatalf("spot %d held %v, want the near one: the walk alone ranks it", v.idx, v.held)
	}
}

// TestSpotTableEarn: the earning mode's rate is scaled by the table: the
// better paid spot that kills loses to the other, and the order of a table
// that holds no death stays.
func TestSpotTableEarn(t *testing.T) {
	far := earnSpot("far", 3000)
	far.Monsters = []datapack.Mob{{NPCID: toadNPC + 2, Level: 5, Count: 5, Combat: giantToad}}
	spots := []datapack.Spot{earnSpot("near", 1000), far}
	worth := map[int32]float64{toadNPC: 5, toadNPC + 2: 20}
	for _, tt := range []struct {
		name string
		feed func(b *Brain, t *SpotTable)
		want int
	}{
		{name: "an empty table", feed: func(*Brain, *SpotTable) {}, want: 1},
		{name: "the far spot kills", feed: func(b *Brain, t *SpotTable) {
			deadlyAt(b, t, 0, 10, 0)
			deadlyAt(b, t, 1, 10, 500)
		}, want: 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newEarnBrain(t, penal6, 15, worth, spots...)
			b.cfg.SpotTable = NewSpotTable(1)
			tt.feed(b, b.cfg.SpotTable)
			b.decide(at(time.Second))
			if v := &b.spot; !v.held || !v.earning || v.idx != tt.want {
				t.Fatalf("spot %d held %v earning %v, want %d earning", v.idx, v.held, v.earning, tt.want)
			}
		})
	}
}
