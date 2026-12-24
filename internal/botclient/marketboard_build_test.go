package botclient

import (
	"reflect"
	"testing"
	"time"
)

// TestMarketBoardViewBuildOutside (#1475): a build runs on a copy of the
// board, outside the lock, so what writers do meanwhile is not in it; the
// copy is the board at its version and the view it builds is that board's.
func TestMarketBoardViewBuildOutside(t *testing.T) {
	steps := []struct {
		name string
		do   func(r *StoreRegistry)
	}{
		{"publish", func(r *StoreRegistry) {
			c, _ := r.Claim(Point{X: 20}, false)
			r.Publish(c, MarketListing{kind: storeSell, owner: 11, name: "B", sell: []MarketSellRow{{item: dSword, count: 1, price: 5}}}, t0)
		}},
		{"republish", func(r *StoreRegistry) {
			r.Publish(1, MarketListing{kind: storeSell, owner: 1, name: "A", sell: []MarketSellRow{{item: animalSkin, count: 3, price: 7}}}, t0)
		}},
		{"demand", func(r *StoreRegistry) { r.SetDemand(3, []DemandPiece{{item: dSword, most: 90, pays: 99, units: 2}}) }},
		{"roster", func(r *StoreRegistry) {
			r.SetRoster(2, &RosterEntry{owner: 2, createItem: 3, book: []int32{5}, skip: []int32{9, 10}})
		}},
		{"wants", func(r *StoreRegistry) { r.SetWants(2, []WantPiece{{item: animalSkin, units: 21, price: 9}}) }},
		{"claim", func(r *StoreRegistry) { r.ClaimWant(8, animalSkin, false, time.Hour, t0) }},
		{"release", func(r *StoreRegistry) { r.ReleaseWant(7, animalSkin) }},
		{"post", func(r *StoreRegistry) { r.PostHandover(9, 6, 0, []int32{2}, 100, t0) }},
		{"repost", func(r *StoreRegistry) { r.PostHandover(3, 5, 0, []int32{4}, 100, t0) }},
		{"craft post", func(r *StoreRegistry) { r.PostCraftHandover(3, 4, 0, []buyRow{{Item: dSword, Count: 1}}, t0) }},
		{"claim hand-over", func(r *StoreRegistry) { r.ClaimHandover(1, 2, 0, t0) }},
		{"leave", func(r *StoreRegistry) { r.Leave(2) }},
		{"expiry", func(r *StoreRegistry) { r.boardVersion(t0.Add(2 * time.Hour)) }},
	}
	for _, st := range steps {
		t.Run(st.name, func(t *testing.T) {
			r := viewBoard(t)
			v, _ := r.Snapshot(0, t0)
			held := viewCopy(v)
			r.mu.Lock()
			snap := r.board.copyLocked()
			r.mu.Unlock()
			st.do(r)
			if got := snap.build(); !reflect.DeepEqual(got, held) {
				t.Errorf("the build of the copy at version %d saw %s:\n got %+v\nwant %+v", held.version, st.name, got, held)
			}
		})
	}
}

// TestMarketBoardViewBuildStale (#1475): a build that ends after a newer
// view was kept does not replace it, and a build that is not the one in
// flight leaves the one in flight.
func TestMarketBoardViewBuildStale(t *testing.T) {
	r := viewBoard(t)
	r.mu.Lock()
	old := &viewBuild{version: r.board.version, done: make(chan struct{})}
	r.board.building = old
	snap := r.board.copyLocked()
	r.mu.Unlock()
	r.SetWants(4, []WantPiece{{item: animalSkin, units: 6, price: 8}})
	newer, _ := r.Snapshot(0, t0)

	old.view = new(snap.build())
	r.mu.Lock()
	r.finishBuildLocked(old)
	kept := r.board.view
	r.mu.Unlock()
	if kept == nil || kept.version != newer.version || !sameStorage(kept.wants, newer.wants) {
		t.Errorf("the view of version %d, built late, replaced the view of version %d", old.version, newer.version)
	}

	// The same build the other way round: nothing is kept yet, so the late
	// one is, and it ends the build in flight.
	r2 := viewBoard(t)
	r2.mu.Lock()
	snap2 := r2.board.copyLocked()
	f := &viewBuild{version: r2.board.version, done: make(chan struct{}), view: new(snap2.build())}
	r2.board.building = f
	r2.finishBuildLocked(f)
	kept2, building := r2.board.view, r2.board.building
	r2.mu.Unlock()
	if kept2 != f.view || building != nil {
		t.Errorf("a first build was kept %v, build in flight %v", kept2 == f.view, building)
	}
}

// TestMarketBoardViewJoinsBuild (#1475): a reader at the version of a build
// in flight takes that build's view and builds none, and one at a newer
// version builds its own.
func TestMarketBoardViewJoinsBuild(t *testing.T) {
	r := viewBoard(t)
	r.mu.Lock()
	sentinel := &MarketView{version: r.board.version}
	f := &viewBuild{version: r.board.version, done: make(chan struct{}), view: sentinel}
	r.board.building = f
	r.mu.Unlock()
	got := make(chan MarketView)
	go func() {
		v, _ := r.Snapshot(0, t0)
		got <- v
	}()
	close(f.done)
	if v := <-got; len(v.listings) != 0 || v.version != sentinel.version {
		t.Errorf("a reader of version %d built its own view %+v beside the one in flight", f.version, v)
	}
	r.mu.Lock()
	built := r.board.view
	r.mu.Unlock()
	if built != nil {
		t.Error("a reader that joined a build kept a view of its own")
	}

	r.SetWants(4, []WantPiece{{item: animalSkin, units: 6, price: 8}})
	if v, _ := r.Snapshot(0, t0); len(v.listings) == 0 || v.version == f.version {
		t.Errorf("a reader of version %d took the view of version %d: %+v", v.version, f.version, v)
	}
}

// TestMarketBoardExpiryWatermark (#1475): the board scans for ended
// hand-overs and claims only once one may have ended, and each write of an
// end counts: whichever way an entry was put, it ends on its day, and the
// next day to look is the earliest of those left.
func TestMarketBoardExpiryWatermark(t *testing.T) {
	long := time.Hour
	cases := []struct {
		name string
		// put makes the entry that ends first; the board already holds
		// entries ending at t0+long.
		put func(r *StoreRegistry)
		end time.Duration
	}{
		{"claim", func(r *StoreRegistry) { r.ClaimWant(70, animalSkin, false, time.Minute, t0) }, time.Minute},
		{"claim renewed shorter", func(r *StoreRegistry) { r.ClaimWant(71, animalSkin, false, time.Minute, t0) }, time.Minute},
		{"post", func(r *StoreRegistry) { r.PostHandoverFor(30, 5, 0, []int32{2}, 1, 2*time.Minute, t0) }, 2 * time.Minute},
		{"craft post", func(r *StoreRegistry) { r.PostCraftHandover(31, 2, 0, []buyRow{{Item: animalSkin, Count: 1}}, t0) }, HandoverPostTTL},
		{"item sale", func(r *StoreRegistry) { r.PostItemSale(32, animalSkin, 0, []int32{2}, 1, 3*time.Minute, t0) }, 3 * time.Minute},
		{"claim hand-over", func(r *StoreRegistry) {
			id := r.PostHandoverFor(33, 5, 0, []int32{2}, 1, 3*long, t0)
			r.ClaimHandover(id, 2, 0, t0)
		}, handoverClaimTTL},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := NewStoreRegistry([]Point{{}}, nil, 5, 150)
			r.SetWants(2, []WantPiece{{item: animalSkin, units: 20, price: 9}})
			r.ClaimWant(6, animalSkin, true, long, t0)
			r.PostHandoverFor(1, 5, 0, []int32{2}, 1, long, t0)
			if c.name == "claim renewed shorter" {
				r.ClaimWant(71, animalSkin, false, long, t0)
			}
			c.put(r)
			first := r.boardVersion(t0)
			if v := r.boardVersion(t0.Add(c.end - time.Second)); v != first {
				t.Fatalf("a look at %v, before the first end, moved the board from version %d to %d", c.end-time.Second, first, v)
			}
			r.mu.Lock()
			n := len(r.board.handovers) + len(r.board.claims)
			r.mu.Unlock()
			after := r.boardVersion(t0.Add(c.end))
			r.mu.Lock()
			left := len(r.board.handovers) + len(r.board.claims)
			next := r.board.nextExpiry
			r.mu.Unlock()
			if after == first || left != n-1 {
				t.Errorf("the entry ending at %v does not end at it: version %d to %d, %d entries to %d", c.end, first, after, n, left)
			}
			if want := t0.Add(long); !next.Equal(want) {
				t.Errorf("next look at %v, want the earliest end left, %v", next, want)
			}
			// What stands ends on its day.
			end := t0.Add(4 * long)
			r.boardVersion(end)
			r.mu.Lock()
			left, next = len(r.board.handovers)+len(r.board.claims), r.board.nextExpiry
			r.mu.Unlock()
			if left != 0 || !next.IsZero() {
				t.Errorf("at %v %d entries stand, next look %v", end, left, next)
			}
		})
	}
}
