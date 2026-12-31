package market

import (
	"math/rand/v2"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestBoardIntakeKeptSameAsTakingAll is TestBoardIntakeSameAsTakingAll over everything that may end the
// intake's reading of the board's cached listings only (boardIntake, #1613): a store swapped for a
// workshop on its place, a bot leaving, the bot's own store, a changed cap, an owner in sight who stopped
// selling and lists read in store windows with no row within the cap, between moves of the board that
// change no sell list. After every step both caches hold the same, and many steps must have read no
// listing.
func TestBoardIntakeKeptSameAsTakingAll(t *testing.T) {
	items := []int32{greater, lesser, shirt, skinTpl, legs}
	refs := map[int32]int32{greater: 300, lesser: 100, shirt: 2430, skinTpl: 10, legs: 5000}
	var kept, taken int
	for seed := range uint64(60) {
		rng := rand.New(rand.NewPCG(seed, 1613))
		got, old := newRig(t, nil), newRig(t, nil)
		reg := botclient.NewStoreRegistry([]Point{{}}, nil, 50, 1)
		got.cfg.Market, old.cfg.Market = reg, reg
		self := got.w.Self.ObjectID
		ttl := got.p.Market.ListingTTL
		claims := map[int32]int{}
		now := t0
		owner := func() int32 {
			if rng.IntN(8) == 0 {
				return self
			}
			return int32(0x30000 + rng.IntN(4))
		}
		// From half the reference price to past the cap.
		price := func(item int32) int32 { return refs[item] * int32(5+rng.IntN(25)) / 10 }
		lists := make([][]botclient.MarketSellRow, 4)
		for i := range lists {
			for range rng.IntN(3) + 1 {
				item := items[rng.IntN(len(items))]
				lists[i] = append(lists[i], sellRow(item, int32(rng.IntN(3)), price(item)))
			}
		}
		claim := func(o int32) int {
			c, ok := claims[o]
			if !ok {
				at := Point{X: (o - 0x30000) * 10}
				if o == self {
					at.X = 500
				}
				if c, ok = reg.Claim(at, false); !ok {
					t.Fatal("no room for a store")
				}
				claims[o] = c
			}
			return c
		}
		for step := range 600 {
			o := owner()
			switch rng.IntN(16) {
			case 0, 1:
				reg.Publish(claim(o), sellListing(o, lists[rng.IntN(len(lists))]...), now)
			case 2:
				var l botclient.MarketListing
				l.SetKind(botclient.StoreKindManufacture)
				l.SetOwner(o)
				l.SetName("crafter")
				l.SetCreateItem(int32(rng.IntN(3)))
				reg.Publish(claim(o), l, now)
			case 3:
				if c, ok := claims[o]; ok {
					reg.Release(c)
					delete(claims, o)
				}
			case 4:
				reg.Leave(o)
			case 5, 6, 7:
				reg.SetWants(0x20000, []botclient.WantPiece{benchWant(greater + int32(step))})
			case 8:
				item := items[rng.IntN(len(items))]
				e := botclient.PrivateStoreListSell{OwnerID: o, Items: []botclient.StoreItem{{ObjectID: 1, TemplateID: item, Count: 1, Price: price(item), ReferencePrice: refs[item]}}}
				got.m.Listing(e, now)
				old.m.Listing(e, now)
			case 9:
				store := []uint8{botclient.StoreTypeSell, 0}[rng.IntN(2)]
				for _, r := range []*rig{got, old} {
					r.w.Apply(botclient.CharInfo{ObjectID: int32(0x30000 + step%4), StoreType: store}, now)
				}
			case 10:
				got.m.ListingsTick(now)
				old.m.ListingsTick(now)
			case 11:
				now = now.Add(time.Duration(rng.Int64N(int64(ttl / 2))))
			case 12:
				now = now.Add(ttl + time.Second)
			case 13:
				if rng.IntN(4) == 0 {
					over := []int{120, 150, 200}[rng.IntN(3)]
					got.p.Market.MaxOverReference, old.p.Market.MaxOverReference = over, over
				}
			case 14:
				if rng.IntN(4) == 0 {
					id := []int32{self, 0x30000}[rng.IntN(2)]
					got.w.Self.ObjectID, old.w.Self.ObjectID = id, id
				}
			}
			before := got.m.board.Version()
			was := got.m.book.intake
			got.m.Board(now)
			if got.m.board.Version() != before {
				if was.maxOver > 0 && was == got.m.book.intake {
					kept++
				} else {
					taken++
				}
			}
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
	if kept < 2000 || taken < 2000 {
		t.Errorf("intakes that read no listing %d, that read them %d: too few to tell", kept, taken)
	}
}
