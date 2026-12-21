package botclient

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// ordersBrain is a squire of level at the origin picking from spots, on
// registry r.
func ordersBrain(t *testing.T, level int32, spots *SpotRegistry, r *StoreRegistry) *Brain {
	t.Helper()
	self := squire6
	self.level = level
	b := newEarnBrain(t, self, 0, nil, earnSpot("near", 1000))
	b.cfg.Spots, b.cfg.Market = spots, r
	linkBrain(b, standing{})
	return b
}

// ordersRegistry is a registry whose ledger wants units of ldMatB, a toad's
// drop, at price.
func ordersRegistry(units int32, price int64) *StoreRegistry {
	m := ledgerTravel()
	m.drops[toadNPC] = []itemDrop{{item: ldMatB, each: 2}}
	r := NewStoreRegistry(nil, m, 0, 0)
	r.ledger.Store(ordersLedger(r, units, price))
	return r
}

func ordersLedger(r *StoreRegistry, units int32, price int64) *Ledger {
	in := ledgerInput{MarketView: MarketView{wants: []marketWant{{owner: 70, WantPiece: WantPiece{item: ldMatB, units: units, price: price}}}}}
	return buildLedger(&in, r.index, t0)
}

// TestStatusOrders checks the demand orders a bot publishes: the bots of a
// registry share one computation of the ledger's orders for a level, a
// spoil and a set of open spots, so a second bot, or a second publish after
// the demandGap, on the same ledger computes none, and the Status they
// publish is the one the uncached orders give. A level, a spoil, a spot
// closed or a rebuilt ledger asks again.
func TestStatusOrders(t *testing.T) {
	r := ordersRegistry(5, 90)
	led := r.Ledger()
	spots := NewSpotRegistry([]datapack.Spot{earnSpot("near", 1000), earnSpot("far", 3000)}, 1)
	computes := func() int64 { return led.memo.computes.Load() }

	// want is orderKills as it stood before the shared answer: Orders
	// called with the brain's spotOpen, whatever the memo holds.
	want := func(b *Brain, now time.Time) []OrderKill {
		t.Helper()
		_, spoils := b.spoilsKills()
		spots := b.cfg.Spots.spots
		orders := b.cfg.Market.Ledger().Orders(spots, int(b.world.Self.Level), spoils, func(s *datapack.Spot) bool { return b.spotOpen(s, now) })
		here, onNav := b.locate(b.standing(now))
		var out []OrderKill
		for _, o := range orders[:min(len(orders), orderKillsTop)] {
			s := &spots[o.Spots[0].Spot]
			one := datapack.Spot{Monsters: slices.DeleteFunc(slices.Clone(s.Monsters), func(m datapack.Mob) bool { return m.NPCID != o.NPC })}
			if k, ok := b.killTime(&one); ok {
				ok := OrderKill{NPC: o.NPC, Seconds: k}
				if onNav {
					ok.Spots = b.walkSpots(here, o.Spots)
				}
				out = append(out, ok)
			}
		}
		return out
	}

	a := ordersBrain(t, 6, spots, r)
	a.publishStatus(t0, true)
	got := a.Status().OrderKills
	if len(got) == 0 {
		t.Fatal("the bot publishes no order kills")
	}
	if !reflect.DeepEqual(got, want(a, t0)) {
		t.Fatalf("order kills %+v, want the uncached %+v", got, want(a, t0))
	}
	if n := computes(); n != 1 {
		t.Fatalf("%d computations for one bot, want 1", n)
	}

	b := ordersBrain(t, 6, spots, r)
	b.publishStatus(t0, true)
	if n := computes(); n != 1 || !reflect.DeepEqual(b.Status().OrderKills, got) {
		t.Fatalf("a second bot of the level: %d computations, orders %+v, want 1 and %+v", n, b.Status().OrderKills, got)
	}

	a.publishStatus(at(demandGap), true)
	if n := computes(); n != 1 {
		t.Fatalf("a publish after the demandGap on the same ledger: %d computations, want 1", n)
	}

	c := ordersBrain(t, 7, spots, r)
	c.publishStatus(t0, true)
	if n := computes(); n != 2 {
		t.Fatalf("a bot of another level: %d computations, want 2", n)
	}

	d := ordersBrain(t, 6, NewSpotRegistry(slices.Clone(spots.spots), 1), r)
	d.publishStatus(t0, true)
	if n := computes(); n != 3 {
		t.Fatalf("a bot of another spot registry: %d computations, want 3", n)
	}

	// A rebuilt ledger answers for itself, whatever its content.
	r.ledger.Store(ordersLedger(r, 5, 90))
	next := r.Ledger()
	a.publishStatus(at(2*demandGap), true)
	if n := next.memo.computes.Load(); n != 1 || computes() != 3 {
		t.Fatalf("a rebuilt ledger: %d computations (the old one %d), want 1 and 3", n, computes())
	}
	if !reflect.DeepEqual(a.Status().OrderKills, got) {
		t.Fatalf("order kills of the same content %+v, want %+v", a.Status().OrderKills, got)
	}

	// A ledger whose units are filled holds no order.
	r.ledger.Store(ordersLedger(r, 0, 90))
	a.publishStatus(at(3*demandGap), true)
	if got := a.Status().OrderKills; len(got) != 0 {
		t.Fatalf("order kills %+v with nothing wanted, want none", got)
	}
}

// TestLedgerOrdersOpen checks that the shared answer is Orders': the same
// orders for every level and spoil, with a spot open or closed.
func TestLedgerOrdersOpen(t *testing.T) {
	m := ledgerTravel()
	m.drops[ldDropNPC] = []itemDrop{{item: ldMatB, each: 2}}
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
