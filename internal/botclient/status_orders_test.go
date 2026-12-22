package botclient

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestLedgerOrdersOpen checks that the shared answer is Orders': the same
// orders for every level and spoil, with a spot open or closed, one
// computation for each distinct ask. The brain's side, the bots of a registry
// sharing it, is TestSpecStatusOrders.
func TestLedgerOrdersOpen(t *testing.T) {
	m := ledgerTravel()
	m.drops[ldDropNPC] = []ItemDrop{{item: ldMatB, each: 2}}
	ix := newLedgerIndex(m)
	spots := []datapack.Spot{
		ordersSpot("drops", ldDropNPC, 20, 3),
		ordersSpot("orcs", ldOrcNPC, 20, 1),
		ordersSpot("bugs", ldBugNPC, 20, 1),
		ordersSpot("low bugs", ldBugNPC, 24, 1),
	}
	in := ledgerInput{
		MarketView: MarketView{wants: []marketWant{{owner: 70, WantPiece: WantPiece{item: ldMatB, units: 5, price: 90}}}},
		grade:      []marketGrade{{customer: 3, GradePiece: GradePiece{item: ldSetLegs, most: 20000, pays: 8000}}},
	}
	l := buildLedger(&in, ix, t0)
	for _, open := range [][]bool{{true, true, true, true}, {true, true, false, true}, {false, false, false, false}} {
		for _, level := range []int{20, 37} {
			for _, spoils := range []bool{false, true} {
				want := l.Orders(spots, level, spoils, func(s *datapack.Spot) bool {
					for i := range spots {
						if &spots[i] == s {
							return open[i]
						}
					}
					return false
				})
				for range 2 {
					if got := l.OrdersOpen(spots, level, spoils, open); !reflect.DeepEqual(got, want) {
						t.Errorf("open %v level %d spoils %v: %+v, want %+v", open, level, spoils, got, want)
					}
				}
			}
		}
	}
	if n, want := l.memo.computes.Load(), int64(3*2*2); n != want {
		t.Errorf("%d computations for 12 asks twice, want %d", n, want)
	}
	var none *Ledger
	if none.OrdersOpen(spots, 20, true, []bool{true, true, true, true}) != nil {
		t.Error("a nil ledger has orders")
	}
}
