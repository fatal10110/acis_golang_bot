package botclient

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"
)

// totalsBoard is a registry with a random board over a few items: workshops' wants of one unit
// and of many, customers' demand with a pays and without, and claims of both kinds.
func totalsBoard(rng *rand.Rand) *StoreRegistry {
	r := NewStoreRegistry([]Point{{}}, nil, 5, 150)
	item := func() int32 { return 100 + rng.Int32N(8) }
	for w := range int32(rng.IntN(5)) {
		wants := make([]WantPiece, 1+rng.IntN(6))
		for i := range wants {
			wants[i].SetItem(item())
			wants[i].SetUnits(1 + rng.Int32N(4))
			wants[i].SetPrice(rng.Int64N(500))
		}
		r.SetWants(1+w, wants)
	}
	for c := range int32(rng.IntN(5)) {
		var d DemandPiece
		d.SetItem(item())
		d.SetUnits(1 + rng.Int32N(3))
		d.SetPays(rng.Int64N(3) * 200)
		r.SetDemand(50+c, []DemandPiece{d})
	}
	for range rng.IntN(20) {
		r.ClaimWant(200+rng.Int32N(12), item(), rng.IntN(3) == 0, time.Hour, t0)
	}
	return r
}

// scanHuntTotals is the reference of HuntTotals: the sums read off the view's wants, demand and
// claims.
func scanHuntTotals(v *MarketView) map[int32]wantTotal {
	var out map[int32]wantTotal
	add := func(item, units, over int32, price int64) {
		if out == nil {
			out = make(map[int32]wantTotal)
		}
		t := out[item]
		t.units, t.over, t.price = t.units+units, t.over+over, max(t.price, price)
		out[item] = t
	}
	for _, w := range v.wants {
		add(w.item, w.units, w.units-1, w.price)
	}
	for _, d := range v.demand {
		if d.pays > 0 {
			add(d.item, d.units, 0, d.pays)
		}
	}
	for _, c := range v.claims {
		if t, ok := out[c.item]; ok {
			if c.found {
				t.found = append(t.found, c.bot)
			} else {
				t.hunting = append(t.hunting, c.bot)
			}
			out[c.item] = t
		}
	}
	return out
}

// sameTotals holds got to want item by item, claimers in order, an empty claimer list equal to a
// nil one.
func sameTotals(t *testing.T, got, want map[int32]wantTotal) {
	t.Helper()
	if len(got) != len(want) || (got == nil) != (want == nil) {
		t.Fatalf("totals of %d items (nil %v), want %d (nil %v)", len(got), got == nil, len(want), want == nil)
	}
	for item, w := range want {
		g, ok := got[item]
		if !ok || g.units != w.units || g.over != w.over || g.price != w.price || !slices.Equal(g.hunting, w.hunting) || !slices.Equal(g.found, w.found) {
			t.Fatalf("item %d: %+v, want %+v", item, g, w)
		}
		if cap(g.hunting) != len(g.hunting) || cap(g.found) != len(g.found) {
			t.Fatalf("item %d: claimers with room an append writes in: %+v", item, g)
		}
	}
}

func sameMap(a, b map[int32]wantTotal) bool {
	return reflect.ValueOf(a).UnsafePointer() == reflect.ValueOf(b).UnsafePointer()
}

// TestHuntTotalsKept (#1733): over random boards a view's HuntTotals are the sums read off the
// view, one map for every copy of the view; a moved board has its own and leaves the old one.
func TestHuntTotalsKept(t *testing.T) {
	rng := rand.New(rand.NewPCG(17, 33))
	var items, empty int
	for range 200 {
		r := totalsBoard(rng)
		v, ok := r.Snapshot(1<<63, t0)
		if !ok {
			t.Fatal("no view")
		}
		other, _ := r.Snapshot(1<<63, t0)
		want := scanHuntTotals(&v)
		got := v.HuntTotals()
		sameTotals(t, got, want)
		items += len(got)
		if got == nil {
			empty++
			continue
		}
		if !sameMap(got, v.HuntTotals()) || !sameMap(got, other.HuntTotals()) {
			t.Fatal("the view's totals were built again for another reader")
		}
		// The board moves: a new view, and the old one keeps its sums.
		r.SetWants(99, []WantPiece{{}})
		next, ok := r.Snapshot(v.Version(), t0)
		if !ok {
			t.Fatal("the board did not move")
		}
		if sameMap(got, next.HuntTotals()) {
			t.Fatal("a moved board reads the old view's totals")
		}
		sameTotals(t, next.HuntTotals(), scanHuntTotals(&next))
		sameTotals(t, v.HuntTotals(), want)
	}
	if items < 500 || empty == 0 {
		t.Fatalf("%d items and %d empty boards: too little to compare", items, empty)
	}
	var zero MarketView
	if got := zero.HuntTotals(); got != nil {
		t.Errorf("a view never built: %v", got)
	}
}

// TestHuntTotalsReadTogether: many readers of one view's copies read one map; PR CI runs it with
// -race.
func TestHuntTotalsReadTogether(t *testing.T) {
	r := totalsBoard(rand.New(rand.NewPCG(1, 2)))
	r.SetWants(99, []WantPiece{{}})
	got := make([]map[int32]wantTotal, 8)
	var wg sync.WaitGroup
	for i := range got {
		v, _ := r.Snapshot(1<<63, t0)
		wg.Go(func() { got[i] = v.HuntTotals() })
	}
	wg.Wait()
	for _, m := range got {
		if !sameMap(m, got[0]) {
			t.Fatal("one view's totals were built twice")
		}
	}
}
