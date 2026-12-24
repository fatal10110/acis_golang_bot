package botclient

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// BenchmarkMarketBoardReadersWriter is the start of a run with the board
// moving all the while (#1475): 1000 brains, each at its own old version,
// read the board three times each while one writer moves its version in a
// loop until the last reader is done. Per operation it reports how many
// moves the writer made and the longest a move waited for the registry's
// lock (the stall a build under the lock gives a writer).
func BenchmarkMarketBoardReadersWriter(bm *testing.B) {
	now := time.Unix(1_700_000_000, 0)
	r := benchBoard(bm, now)
	var moves, worst atomic.Int64
	bm.ReportAllocs()
	for bm.Loop() {
		since := r.boardVersion(now)
		r.SetWants(1, []WantPiece{{item: 1000, units: 5, price: 99}})
		stop := make(chan struct{})
		var writer sync.WaitGroup
		writer.Add(1)
		go func() {
			defer writer.Done()
			for flip := 0; ; flip++ {
				select {
				case <-stop:
					return
				default:
				}
				start := time.Now()
				r.SetWants(1, []WantPiece{{item: 1000, units: 5, price: int64(100 + flip%2)}})
				moves.Add(1)
				if d := int64(time.Since(start)); d > worst.Load() {
					worst.Store(d)
				}
			}
		}()
		var readers sync.WaitGroup
		for range benchBoardReaders {
			readers.Add(1)
			go func() {
				defer readers.Done()
				at := since
				for range 3 {
					if v, ok := r.Snapshot(at, now); ok {
						at = v.version
					}
				}
			}()
		}
		readers.Wait()
		close(stop)
		writer.Wait()
	}
	bm.ReportMetric(float64(moves.Load())/float64(bm.N), "moves/op")
	bm.ReportMetric(float64(worst.Load())/1e3, "worst-move-µs")
}
