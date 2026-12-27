package market

import (
	"math/rand/v2"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// takeAll is boardListings as it was before #1613, the oracle of the intake: every listed owner's
// listing ended and taken again, the market prices rebuilt each time.
func takeAll(m *Market, now time.Time) {
	p, k := m.policy(), &m.book
	listed := make(map[int32]bool)
	for _, l := range m.board.Listings() {
		if l.Kind() != botclient.StoreKindSell || l.Owner() == m.d.World.Self.ObjectID {
			continue
		}
		listed[l.Owner()] = true
		m.endListing(l.Owner(), now)
		var rows []listingRow
		for _, r := range l.Sell() {
			if r.Count() < 1 || r.Price() <= 0 {
				continue
			}
			if limit, ok := m.marketCap(r.Item(), 0); ok && int64(r.Price()) <= limit && p.ListingTTL > 0 {
				rows = append(rows, listingRow{item: r.Item(), enchant: int32(r.Enchant()), count: r.Count(), price: int64(r.Price())})
			}
		}
		if len(rows) > 0 {
			if k.byOwner == nil {
				k.byOwner = make(map[int32]storeListing)
			}
			k.byOwner[l.Owner()] = storeListing{rows: rows, read: now, board: true}
		}
	}
	for owner, l := range k.byOwner {
		if l.board && !listed[owner] {
			m.endListing(owner, now)
		}
	}
	m.priceListings()
}

// TestBoardIntakeSameAsTakingAll drives the intake and takeAll over one board through the same random
// run of listings made, changed and gone, moves of the board that touch no listing, lists read in store
// windows and time past ListingTTL: after every step both caches hold the same lists, held prices and
// market prices (#1613).
func TestBoardIntakeSameAsTakingAll(t *testing.T) {
	items := []int32{greater, lesser, shirt, skinTpl, legs}
	refs := map[int32]int32{greater: 300, lesser: 100, shirt: 2430, skinTpl: 10, legs: 5000}
	for seed := range uint64(40) {
		rng := rand.New(rand.NewPCG(seed, 1613))
		got, old := newRig(t, nil), newRig(t, nil)
		reg := botclient.NewStoreRegistry([]Point{{}}, nil, 50, 1)
		got.cfg.Market, old.cfg.Market = reg, reg
		ttl := got.p.Market.ListingTTL
		claims := map[int32]int{}
		now := t0
		price := func(item int32) int32 { return refs[item] * int32(8+rng.IntN(10)) / 10 }
		// A few lists an owner comes back to, so a list is often the cached one again.
		lists := make([][]botclient.MarketSellRow, 4)
		for i := range lists {
			for range rng.IntN(3) + 1 {
				item := items[rng.IntN(len(items))]
				lists[i] = append(lists[i], sellRow(item, int32(rng.IntN(3)), price(item)))
			}
		}
		for step := range 400 {
			owner := int32(0x30000 + rng.IntN(4))
			switch rng.IntN(8) {
			case 0, 1:
				claim, ok := claims[owner]
				if !ok {
					if claim, ok = reg.Claim(Point{X: owner - 0x30000}, false); !ok {
						t.Fatal("no room for a store")
					}
					claims[owner] = claim
				}
				reg.Publish(claim, sellListing(owner, lists[rng.IntN(len(lists))]...), now)
			case 2:
				if claim, ok := claims[owner]; ok {
					reg.Release(claim)
					delete(claims, owner)
				}
			case 3:
				reg.SetWants(0x20000, []botclient.WantPiece{benchWant(greater + int32(step))})
			case 4:
				item := items[rng.IntN(len(items))]
				e := botclient.PrivateStoreListSell{OwnerID: owner, Items: []botclient.StoreItem{{ObjectID: 1, TemplateID: item, Count: 1, Price: price(item), ReferencePrice: refs[item]}}}
				got.m.Listing(e, now)
				old.m.Listing(e, now)
			case 5:
				got.m.ListingsTick(now)
				old.m.ListingsTick(now)
			case 6:
				now = now.Add(time.Duration(rng.Int64N(int64(ttl / 2))))
			case 7:
				now = now.Add(ttl + time.Second)
			}
			got.m.Board(now)
			if v, ok := reg.Snapshot(old.m.board.Version(), now); ok {
				old.m.board = v
				takeAll(old.m, now)
			}
			a, b := &got.m.book, &old.m.book
			if !sameLists(a.byOwner, b.byOwner) || !reflect.DeepEqual(a.faded, b.faded) || !reflect.DeepEqual(a.prices, b.prices) || !reflect.DeepEqual(a.items, b.items) {
				t.Fatalf("seed %d step %d: the intake holds %+v, taking all %+v", seed, step, *a, *b)
			}
		}
	}
}

// sameLists reports whether a and b cache the same lists.
func sameLists(a, b map[int32]storeListing) bool {
	if len(a) != len(b) {
		return false
	}
	for owner, l := range a {
		if o, ok := b[owner]; !ok || !reflect.DeepEqual(l, o) {
			return false
		}
	}
	return true
}

// TestBoardIntakeKeepsWhatDidNotChange is that a move of the board that changes no sell list keeps the
// cached rows and the market prices as they are, the values a reader holds, and a changed list takes
// new ones (#1613).
func TestBoardIntakeKeepsWhatDidNotChange(t *testing.T) {
	r := newRig(t, nil)
	reg := botclient.NewStoreRegistry([]Point{{}}, nil, 5, 1)
	r.cfg.Market = reg
	claim, ok := reg.Claim(Point{}, false)
	if !ok || !reg.Publish(claim, sellListing(seller, sellRow(greater, 1, 400)), t0) {
		t.Fatal("the board refused a listing")
	}
	r.m.Board(t0)
	rows, prices := &r.m.book.byOwner[seller].rows[0], reflect.ValueOf(r.m.Prices()).UnsafePointer()
	reg.SetWants(0x20000, []botclient.WantPiece{benchWant(greater)})
	r.m.Board(at(time.Second))
	if &r.m.book.byOwner[seller].rows[0] != rows || reflect.ValueOf(r.m.Prices()).UnsafePointer() != prices {
		t.Error("a move of the board that changed no list took the lists or the prices anew")
	}
	if l := r.m.book.byOwner[seller]; !l.board || !l.read.Equal(at(time.Second)) {
		t.Errorf("list %+v, want read at the move", l)
	}
	reg.Publish(claim, sellListing(seller, sellRow(greater, 1, 350)), at(2*time.Second))
	r.m.Board(at(2 * time.Second))
	if got := r.m.Price(greater); got != 350 {
		t.Errorf("price %d after the list changed, want 350", got)
	}
}
