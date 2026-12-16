package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The earning order and the value scaling under the spot table (FE3b, #1111).
// The claim order is a spec (spec_spot_table_test.go). These are white-box
// like TestEarnClaim, over its fixtures: the earning mode starts from a death
// penalty and a bot too weak for every spot, a state no spec builder makes.

// deadlyAt feeds table with hours and deaths at spot for brain b's band and
// role, at its pick's time.
func deadlyAt(b *Brain, table *SpotTable, spot int, hours, deaths float64) {
	table.Feed(spot, b.world.Self.Level, b.persona.Role, hours, deaths, at(0))
}

// TestSpotTableScale: the table scales a value an hour and keeps the map's
// keys, so the order the claim compares its keys in is the one it had.
func TestSpotTableScale(t *testing.T) {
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

// TestSpotTableStayKinds: the table alone opens the stay (no outcome queue,
// and no record put on a nil one), a stay on an earning spot feeds nothing,
// and the queue and the table both get a stay they are both on.
func TestSpotTableStayKinds(t *testing.T) {
	for _, tt := range []struct {
		name    string
		queue   bool
		earning bool
		want    bool
	}{
		{name: "the table alone", want: true},
		{name: "the table and the queue", queue: true, want: true},
		{name: "an earning spot", earning: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b, q, r := newStayBrain(t)
			table := NewSpotTable(1)
			b.cfg.SpotTable = table
			if !tt.queue {
				b.cfg.Outcomes = nil
			}
			b.spot.earning = tt.earning
			r.arrive(0)
			now := r.clockTo(2 * time.Minute)
			b.leaveSpot()
			if b.stay.open {
				t.Fatal("the stay is open after the spot was given up")
			}
			if tt.queue && len(drainOutcomes(q)) != 1 {
				t.Fatal("the queue got no record")
			}
			hours, _ := table.Cell(0, b.world.Self.Level, b.persona.Role, now)
			if got := hours > 1.9/60 && hours < 2.1/60; got != tt.want || !tt.want && hours != 0 {
				t.Fatalf("%.4f hours in the table, want two minutes: %v", hours, tt.want)
			}
		})
	}
}
