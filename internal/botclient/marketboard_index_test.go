package botclient

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"
)

// TestMarketViewIndexes drives the board through random publishes, releases, leaves and wants and holds
// each view to two answers made from it (#1613): SellVersion moves exactly when the sell listings of
// the view changed, and WantOwners is the scan of Wants for each item.
func TestMarketViewIndexes(t *testing.T) {
	now := time.Unix(1000, 0)
	const firstItem, itemsN = int32(1000), 6
	sells := func(v *MarketView) (out []MarketListing) {
		for _, l := range v.listings {
			if l.kind == StoreKindSell {
				out = append(out, l)
			}
		}
		return out
	}
	var moved, still int
	for seed := range uint64(60) {
		rng := rand.New(rand.NewPCG(seed, 1613))
		r := NewStoreRegistry([]Point{{}}, nil, 50, 1)
		claims := map[int32]int{}
		var last MarketView
		for step := range 300 {
			owner := int32(1 + rng.IntN(4))
			claim := func() int {
				c, ok := claims[owner]
				if !ok {
					if c, ok = r.Claim(Point{X: owner * 10}, false); !ok {
						t.Fatal("no room for a store")
					}
					claims[owner] = c
				}
				return c
			}
			switch rng.IntN(8) {
			case 0, 1:
				var row MarketSellRow
				row.SetItem(firstItem)
				row.SetCount(int32(1 + rng.IntN(2)))
				row.SetPrice(10)
				r.Publish(claim(), MarketListing{kind: StoreKindSell, owner: owner, sell: []MarketSellRow{row}}, now)
			case 2:
				r.Publish(claim(), MarketListing{kind: StoreKindManufacture, owner: owner, createItem: int32(rng.IntN(2))}, now)
			case 3:
				if c, ok := claims[owner]; ok {
					r.Release(c)
					delete(claims, owner)
				}
			case 4:
				r.Leave(owner)
			default:
				wants := make([]WantPiece, rng.IntN(5))
				for i := range wants {
					wants[i] = WantPiece{item: firstItem + int32(rng.IntN(itemsN)), units: 1, price: int64(1 + rng.IntN(3))}
				}
				r.SetWants(owner, wants)
			}
			v, ok := r.Snapshot(last.version, now)
			if !ok {
				continue
			}
			changed := !reflect.DeepEqual(sells(&last), sells(&v))
			if got := v.SellVersion() != last.SellVersion(); got != changed {
				t.Fatalf("seed %d step %d: the sell version moved %v, the sell listings changed %v", seed, step, got, changed)
			}
			if changed {
				moved++
			} else {
				still++
			}
			for item := range int32(itemsN + 1) {
				var want []int32
				for _, w := range v.Wants() {
					if w.item == firstItem+item {
						want = append(want, w.owner)
					}
				}
				got := v.WantOwners(firstItem + item)
				if !slices.Equal(got, want) || len(got) != cap(got) {
					t.Fatalf("seed %d step %d item %d: owners %v (room %d), want %v", seed, step, firstItem+item, got, cap(got), want)
				}
			}
			last = v
		}
	}
	if moved < 1000 || still < 1000 {
		t.Errorf("views with other sell listings %d, with the same %d: too few to tell", moved, still)
	}
}
