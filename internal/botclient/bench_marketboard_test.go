package botclient

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	benchBoardWorkshops = 100 // 131 wanted pieces each: about 13,100 (#1475)
	benchBoardPieces    = 131
	benchBoardClaims    = 2400
	benchBoardReaders   = 1000
)

// benchBoard is a board of the size the home run showed (#1475): about
// 13,100 wanted pieces, 2,400 claims and some listings.
func benchBoard(tb testing.TB, now time.Time) *StoreRegistry {
	tb.Helper()
	r := NewStoreRegistry([]Point{{}}, nil, 50, 150)
	for w := range benchBoardWorkshops {
		pieces := make([]WantPiece, benchBoardPieces)
		for i := range pieces {
			pieces[i] = WantPiece{item: int32(1000 + i), units: 5, price: int64(100 + w)}
		}
		r.SetWants(int32(w+1), pieces)
	}
	for c := range benchBoardClaims {
		r.ClaimWant(int32(5000+c), int32(1000+c%benchBoardPieces), true, time.Hour, now)
	}
	for i := range 40 {
		claim, ok := r.Claim(Point{X: int32(i)}, false)
		if !ok {
			break
		}
		sell := []MarketSellRow{{item: int32(2000 + i), count: 10, price: 7}}
		r.Publish(claim, MarketListing{kind: storeSell, owner: int32(9000 + i), name: "S", sell: sell}, now)
	}
	r.mu.Lock()
	n := len(r.board.claims)
	r.mu.Unlock()
	if n != benchBoardClaims {
		tb.Fatalf("board holds %d claims, want %d", n, benchBoardClaims)
	}
	return r
}

// BenchmarkMarketBoardReaders is the start of a run: 1000 brains, each at
// its own old version, read the board after it moved. "moved" has one move
// before the readers; "churn" a move before every 50th reader, so the
// version keeps moving under them.
func BenchmarkMarketBoardReaders(bm *testing.B) {
	for _, bc := range []struct {
		name  string
		every int
	}{
		{"moved", 0},
		{"churn", 50},
	} {
		bm.Run(bc.name, func(bm *testing.B) {
			now := time.Unix(1_700_000_000, 0)
			r := benchBoard(bm, now)
			var flip atomic.Int64
			move := func() {
				// One workshop's want takes a price of its own each time,
				// so every move moves the version whatever order the
				// movers run in.
				r.SetWants(1, []WantPiece{{item: 1000, units: 5, price: 100 + flip.Add(1)}})
			}
			bm.ReportAllocs()
			for bm.Loop() {
				since := r.boardVersion(now)
				move()
				var wg sync.WaitGroup
				for i := range benchBoardReaders {
					wg.Add(1)
					go func() {
						defer wg.Done()
						if bc.every > 0 && i%bc.every == 0 && i > 0 {
							move()
						}
						if _, ok := r.Snapshot(since, now); !ok {
							bm.Error("no view after a move")
						}
					}()
				}
				wg.Wait()
			}
		})
	}
}
