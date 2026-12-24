package botclient

import (
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"
)

// viewBoard is a board with something in every slice of the view, and in
// the slices inside them.
func viewBoard(t *testing.T) *StoreRegistry {
	t.Helper()
	r := NewStoreRegistry([]Point{{}, {X: 100000}}, nil, 5, 150)
	a, _ := r.Claim(Point{X: 10}, false)
	w, _ := r.Claim(Point{X: 100010}, true)
	r.Publish(a, MarketListing{kind: storeSell, owner: 1, name: "A", sell: []MarketSellRow{{item: animalSkin, count: 10, price: 7}}}, t0)
	r.Publish(w, MarketListing{kind: storeManufacture, owner: 2, name: "W", craft: []MarketCraftRow{{recipe: 5, product: 6, fee: 100}}, createItem: 3, maxMP: 400}, t0)
	r.SetDemand(3, []DemandPiece{shots(3).DemandPiece, {item: dSword, most: 90, pays: 80, units: 1}})
	r.SetRoster(2, &RosterEntry{owner: 2, createItem: 3, book: []int32{5, 6}, skip: []int32{9}})
	r.SetWants(2, []WantPiece{{item: animalSkin, units: 20, price: 9}, {item: dSword, units: 1, price: 50}})
	r.SetWants(4, []WantPiece{{item: animalSkin, units: 5, price: 8}})
	r.ClaimWant(7, animalSkin, false, time.Hour, t0)
	r.ClaimWant(6, animalSkin, true, time.Hour, t0)
	r.PostHandover(3, 5, 0, []int32{2, 4}, 100, t0)
	r.PostCraftHandover(3, 2, 0, []buyRow{{Item: animalSkin, Count: 2}}, t0)
	return r
}

// viewCopy is v with every slice, and every slice inside one, of its own.
func viewCopy(v MarketView) MarketView {
	c := v
	c.listings = slices.Clone(v.listings)
	for i := range c.listings {
		c.listings[i] = c.listings[i].clone()
	}
	c.demand, c.wants, c.claims = slices.Clone(v.demand), slices.Clone(v.wants), slices.Clone(v.claims)
	c.handovers = slices.Clone(v.handovers)
	for i := range c.handovers {
		c.handovers[i].crafters, c.handovers[i].rows = slices.Clone(c.handovers[i].crafters), slices.Clone(c.handovers[i].rows)
	}
	c.roster = slices.Clone(v.roster)
	for i := range c.roster {
		c.roster[i].book, c.roster[i].skip = slices.Clone(c.roster[i].book), slices.Clone(c.roster[i].skip)
	}
	return c
}

// sameStorage reports whether a and b are the same backing array.
func sameStorage[T any](a, b []T) bool {
	return len(a) > 0 && len(a) == len(b) && &a[0] == &b[0]
}

// TestMarketBoardViewShared (#1475): the readers of one version share one
// view, built once; a move of the version builds the next, and the view a
// reader holds stays as it was.
func TestMarketBoardViewShared(t *testing.T) {
	r := viewBoard(t)
	v1, ok1 := r.Snapshot(0, t0)
	v2, ok2 := r.Snapshot(0, t0)
	if !ok1 || !ok2 {
		t.Fatal("the board moved and gave no view")
	}
	if !sameStorage(v1.listings, v2.listings) || !sameStorage(v1.demand, v2.demand) || !sameStorage(v1.handovers, v2.handovers) ||
		!sameStorage(v1.roster, v2.roster) || !sameStorage(v1.wants, v2.wants) || !sameStorage(v1.claims, v2.claims) {
		t.Fatalf("two reads of version %d built two views", v1.version)
	}
	if in := r.ledgerInput(t0); !sameStorage(in.wants, v1.wants) || !sameStorage(in.claims, v1.claims) {
		t.Error("the ledger's input is a view of its own")
	}
	if _, ok := r.Snapshot(v1.version, t0); ok {
		t.Error("a read at the board's version copied")
	}
	held := viewCopy(v1)
	r.SetWants(4, []WantPiece{{item: animalSkin, units: 6, price: 8}})
	v3, ok := r.Snapshot(v1.version, t0)
	if !ok || v3.version == v1.version || sameStorage(v1.wants, v3.wants) {
		t.Fatalf("a move of the version gave version %d (%v) over the same wants", v3.version, ok)
	}
	if v3b, _ := r.Snapshot(0, t0); !sameStorage(v3.wants, v3b.wants) {
		t.Error("the next version's readers built a view each")
	}
	if !reflect.DeepEqual(held, v1) {
		t.Errorf("the view of version %d changed with the board: %+v, was %+v", v1.version, v1, held)
	}
	// A hand-over expiring moves the version as well.
	end := t0.Add(HandoverPostTTL)
	v4, ok := r.Snapshot(v3.version, end)
	if !ok || len(v4.handovers) != 0 || len(v3.handovers) == 0 {
		t.Errorf("the hand-overs expired at %v: view has %d, was %d (%v)", end, len(v4.handovers), len(v3.handovers), ok)
	}
}

// TestMarketBoardViewBuild (#1475): the shared view is the board as a build
// from scratch gives it, whatever moved it, and no slice of it has room to
// grow in place.
func TestMarketBoardViewBuild(t *testing.T) {
	r := viewBoard(t)
	steps := []struct {
		name string
		do   func()
	}{
		{"start", func() {}},
		{"claim ends", func() { r.ReleaseWant(7, animalSkin) }},
		{"leave", func() { r.Leave(4) }},
		{"wants", func() { r.SetWants(2, nil) }},
		{"claim hand-over", func() { r.ClaimHandover(1, 2, 0, t0) }},
		{"claims expire", func() { r.boardVersion(t0.Add(2 * time.Hour)) }},
	}
	now := t0
	for _, st := range steps {
		st.do()
		if st.name == "claims expire" {
			now = t0.Add(2 * time.Hour)
		}
		got, _ := r.Snapshot(0, now)
		r.mu.Lock()
		snap := r.board.copyLocked()
		r.mu.Unlock()
		want := snap.build()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: shared view %+v, a build gives %+v", st.name, got, want)
		}
		for _, c := range []struct {
			n    string
			l, c int
		}{
			{"listings", len(got.listings), cap(got.listings)},
			{"demand", len(got.demand), cap(got.demand)},
			{"handovers", len(got.handovers), cap(got.handovers)},
			{"roster", len(got.roster), cap(got.roster)},
			{"wants", len(got.wants), cap(got.wants)},
			{"claims", len(got.claims), cap(got.claims)},
		} {
			if c.l != c.c {
				t.Errorf("%s: view %s has length %d and capacity %d", st.name, c.n, c.l, c.c)
			}
		}
	}
}

// TestMarketBoardViewReadersLeaveIt (#1475): the readers of the view in
// the brain, the hand-over order, the ledger and the report leave the
// shared view as it was.
func TestMarketBoardViewReadersLeaveIt(t *testing.T) {
	r := viewBoard(t)
	b := newShotBrain(t, classHumanFight, false)
	b.cfg.Market = r
	b.persona.Market.MaxOverReference, b.persona.Market.ListingTTL = 150, 30*time.Minute
	// A posted sale of a shot recipe behind an older post: handoverOrder
	// moves it first, so it must sort a copy and not the view.
	b.cfg.Travel.recipes = shotSaleRecipes()
	r.PostHandoverFor(8, 20, 0, []int32{2}, 100, HandoverPostTTL, t0)
	v, _ := r.Snapshot(0, t0)
	held := viewCopy(v)

	for range 2 {
		view := b.readBoard(t0)
		view.BuyRows()
		view.HuntTotals()
		view.Listing(1, storeSell)
		view.Listing(2, storeManufacture)
		if ord := b.handoverOrder(view.handovers); len(ord) != len(view.handovers) || ord[0].recipe != 20 || view.handovers[0].recipe == 20 {
			t.Errorf("handoverOrder gave %+v of %+v, want the shot sale first and the view in post order", ord, view.handovers)
		}
		b.boardListings(t0)
		r.MarketReport(t0)
		r.rebuildLedger(t0)
		r.ledgerInput(t0)
	}
	// The readers that sort or append do so on a copy: the slices of the
	// view have no room, so an append moves out of the shared array.
	if grown := append(v.wants, marketWant{}); &grown[0] == &v.wants[0] {
		t.Error("an append to a view slice wrote into the shared array")
	}
	after, _ := r.Snapshot(0, t0)
	if !reflect.DeepEqual(held, after) || !reflect.DeepEqual(held, v) {
		t.Errorf("the readers changed the view:\n got %+v\nwant %+v", after, held)
	}
}

// TestMarketBoardViewConcurrent (#1475): many readers share the views of a
// board that moves; PR CI runs it with -race.
func TestMarketBoardViewConcurrent(t *testing.T) {
	r := viewBoard(t)
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var since uint64
			for range 200 {
				v, ok := r.Snapshot(since, t0)
				if !ok {
					continue
				}
				since = v.version
				n := 0
				for _, l := range v.listings {
					n += len(l.sell) + len(l.craft)
				}
				for _, w := range v.wants {
					n += int(w.units)
				}
				for _, h := range v.handovers {
					n += len(h.crafters) + len(h.rows)
				}
				for _, e := range v.roster {
					n += len(e.book) + len(e.skip)
				}
				if n == 0 || len(v.claims) == 0 {
					t.Error("an empty view of a board with content")
					return
				}
				v.BuyRows()
				v.HuntTotals()
			}
		}()
	}
	for i := range 200 {
		r.SetWants(4, []WantPiece{{item: animalSkin, units: int32(5 + i%2), price: 8}})
	}
	wg.Wait()
}
