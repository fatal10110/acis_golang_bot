package botclient

import (
	"math"
	"sync"
	"testing"
	"time"
)

var tableStart = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// TestSpotTableRate: a cell's rate is its deaths over its hours shrunk
// toward the pooled rate of its band and role, the pool is the prior (not a
// model), a cell of another band or role does not share the pool, and a
// table with nothing fed rates every spot 0.
func TestSpotTableRate(t *testing.T) {
	const level = 22
	tb := NewSpotTable(1)
	if r := tb.Rate(0, level, RoleDamage, tableStart); r != 0 {
		t.Fatalf("empty table: rate %v, want 0", r)
	}
	// Spot 0: 10 h, 5 deaths. Spot 1: 10 h, 0 deaths. Pool: 20 h, 5 deaths.
	tb.Feed(0, level, RoleDamage, 10, 5, tableStart)
	tb.Feed(1, level, RoleDamage, 10, 0, tableStart)
	tb.Feed(0, 40, RoleDamage, 100, 100, tableStart)     // another band
	tb.Feed(0, level, RoleSupport, 100, 100, tableStart) // another role
	pool := 5.0 / 20
	for _, tt := range []struct {
		name string
		spot int
		want float64
	}{
		{"deaths", 0, (5 + tablePrior*pool) / (10 + tablePrior)},
		{"none", 1, (0 + tablePrior*pool) / (10 + tablePrior)},
		{"unseen spot is the pool", 2, pool},
	} {
		if got := tb.Rate(tt.spot, level, RoleDamage, tableStart); !near(got, tt.want) {
			t.Errorf("%s: rate %v, want %v", tt.name, got, tt.want)
		}
	}
	if got, want := tb.Rate(0, 40, RoleDamage, tableStart), 1.0; !near(got, want) {
		t.Errorf("other band: rate %v, want %v", got, want)
	}
	// The shrink pulls a thin cell toward the pool.
	tb = NewSpotTable(1)
	tb.Feed(0, level, RoleDamage, 20, 2, tableStart) // pool 0.1/h
	tb.Feed(1, level, RoleDamage, 0.1, 1, tableStart)
	if r := tb.Rate(1, level, RoleDamage, tableStart); r > 1 || r < 0.1 {
		t.Errorf("a cell of 0.1 h and 1 death: rate %v, want shrunk well under its raw 10", r)
	}
}

// TestSpotTableDecay: what a cell holds halves in tableHalfLife, a clock
// before the cell's own leaves it, and the rate of one cell and its pool
// stays the same as they decay alike.
func TestSpotTableDecay(t *testing.T) {
	tb := NewSpotTable(1)
	tb.Feed(0, 20, RoleDamage, 8, 4, tableStart)
	for _, tt := range []struct {
		name string
		at   time.Time
		want float64
	}{
		{"fresh", tableStart, 8},
		{"one half-life", tableStart.Add(tableHalfLife), 4},
		{"two", tableStart.Add(2 * tableHalfLife), 2},
		{"earlier clock", tableStart.Add(-time.Hour), 2},
	} {
		if h, _ := tb.Cell(0, 20, RoleDamage, tt.at); !near(h, tt.want) {
			t.Errorf("%s: %v hours, want %v", tt.name, h, tt.want)
		}
	}
	// A later feed adds to the decayed total.
	tb.Feed(0, 20, RoleDamage, 1, 0, tableStart.Add(2*tableHalfLife))
	if h, d := tb.Cell(0, 20, RoleDamage, tableStart.Add(2*tableHalfLife)); !near(h, 3) || !near(d, 1) {
		t.Errorf("after the feed: %v hours, %v deaths, want 3 and 1", h, d)
	}
}

// TestSpotTableFactors: 1 / (1 + rate * price), 1 with the price 0, with
// nothing known and from a nil table; the factors of spots with the same
// cell are the same.
func TestSpotTableFactors(t *testing.T) {
	spots := []int{0, 1, 2}
	ones := []float64{1, 1, 1}
	same := func(got, want []float64) bool {
		for i := range want {
			if !near(got[i], want[i]) {
				return false
			}
		}
		return len(got) == len(want)
	}
	var nilTable *SpotTable
	if got := nilTable.factors(spots, 20, RoleDamage, tableStart); !same(got, ones) {
		t.Errorf("nil table: %v", got)
	}
	free := NewSpotTable(0)
	free.Feed(0, 20, RoleDamage, 1, 1, tableStart)
	if got := free.factors(spots, 20, RoleDamage, tableStart); !same(got, ones) {
		t.Errorf("price 0: %v", got)
	}
	tb := NewSpotTable(0.5)
	if got := tb.factors(spots, 20, RoleDamage, tableStart); !same(got, ones) {
		t.Errorf("nothing known: %v", got)
	}
	tb.Feed(0, 20, RoleDamage, 10, 10, tableStart) // pool 1/h
	got := tb.factors(spots, 20, RoleDamage, tableStart)
	r0 := (10 + tablePrior*1) / (10 + tablePrior)
	r1 := tablePrior * 1 / tablePrior
	if want := []float64{1 / (1 + r0*0.5), 1 / (1 + r1*0.5), 1 / (1 + r1*0.5)}; !same(got, want) {
		t.Errorf("factors %v, want %v", got, want)
	}
}

// TestSpotTableFeedRejects: a negative, NaN or infinite amount, a negative
// spot and a nil table feed nothing.
func TestSpotTableFeedRejects(t *testing.T) {
	var nilTable *SpotTable
	nilTable.Feed(0, 20, RoleDamage, 1, 1, tableStart)
	tb := NewSpotTable(1)
	for _, f := range [][2]float64{{-1, 0}, {0, -1}, {math.NaN(), 0}, {0, math.NaN()}, {math.Inf(1), 0}, {0, 0}} {
		tb.Feed(0, 20, RoleDamage, f[0], f[1], tableStart)
	}
	tb.Feed(-1, 20, RoleDamage, 1, 1, tableStart)
	if len(tb.cells) != 0 || len(tb.pools) != 0 {
		t.Errorf("%d cells, %d pools, want none", len(tb.cells), len(tb.pools))
	}
}

// TestSpotTableBounded: the cells are at most spots times bands times roles
// however often they are fed, and concurrent feeds and reads lose nothing.
func TestSpotTableBounded(t *testing.T) {
	tb := NewSpotTable(1)
	var wg sync.WaitGroup
	const workers, rounds = 8, 200
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range rounds {
				tb.Feed(i%3, int32(20+w%2*10), RoleDamage, 0.01, 0.001, tableStart)
				tb.Rate(i%3, 20, RoleDamage, tableStart)
				tb.factors([]int{0, 1, 2}, 30, RoleDamage, tableStart)
			}
		}()
	}
	wg.Wait()
	if len(tb.cells) != 3*2 || len(tb.pools) != 2 {
		t.Errorf("%d cells, %d pools, want 6 and 2", len(tb.cells), len(tb.pools))
	}
	var hours float64
	for _, p := range tb.pools {
		hours += p.hours
	}
	if !near(hours, workers*rounds*0.01) {
		t.Errorf("pooled %v hours, want %v", hours, workers*rounds*0.01)
	}
}
