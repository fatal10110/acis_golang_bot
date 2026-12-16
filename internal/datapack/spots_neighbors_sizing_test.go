package datapack

import (
	"os"
	"runtime"
	"sort"
	"testing"
	"time"
)

// TestShippedNeighborsSizing logs the neighbors of the shipped spots: the
// load time and heap of the pass and the distribution of what a spot has
// about it (#1110).
func TestShippedNeighborsSizing(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	// The pass alone: Spots without it is the loop over the makers.
	start := time.Now()
	for _, m := range dp.Spawnlist.Makers {
		dp.spot(m)
	}
	without := time.Since(start)
	start = time.Now()
	spots := dp.Spots()
	took := time.Since(start) - without
	var m0, m1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m1)
	var counts []float64
	kinds, withN, aggN, noOwnAgg := 0, 0, 0, 0
	for i := range spots {
		s := &spots[i]
		kinds += len(s.Neighbors)
		if len(s.Neighbors) > 0 {
			withN++
		}
		if s.Aggressive > 0 {
			aggN++
			counts = append(counts, s.NeighborCount())
		} else if len(s.Neighbors) > 0 {
			noOwnAgg++
		}
	}
	for i := range spots {
		spots[i].Neighbors = nil
	}
	runtime.GC()
	runtime.ReadMemStats(&m0)
	sort.Float64s(counts)
	q := func(p float64) float64 { return counts[int(p*float64(len(counts)-1))] }
	t.Logf("spots=%d aggressive=%d with neighbors=%d (of them passive-only %d) kinds=%d the pass took about %s and keeps %d KB (load %s)",
		len(spots), aggN, withN, noOwnAgg, kinds, took, (int64(m1.HeapAlloc)-int64(m0.HeapAlloc))/1024, shippedLoadTime)
	t.Logf("neighbor count over aggressive spots: p10=%.2f p50=%.2f p75=%.2f p90=%.2f p99=%.2f max=%.2f", q(.1), q(.5), q(.75), q(.9), q(.99), q(1))
}
