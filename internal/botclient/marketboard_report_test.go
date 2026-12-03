package botclient

import (
	"reflect"
	"testing"
	"time"
)

// TestMarketReport reports a fixed board from one snapshot: the demand by
// item with its customers, units and highest most; the wants by item with
// their workshops and claims; the listings by item with their units and
// best prices; the hand-overs not done. An empty board reports nothing, and
// a later read drops what expired.
func TestMarketReport(t *testing.T) {
	r := NewStoreRegistry([]Point{{}}, nil, 5, 150)
	now := at(time.Minute)
	if got := r.MarketReport(now); !reflect.DeepEqual(got, MarketReport{}) {
		t.Fatalf("empty board report %+v, want none", got)
	}

	claim := func(x int32, workshop bool) int {
		t.Helper()
		c, ok := r.claim(Point{X: x}, workshop)
		if !ok {
			t.Fatalf("no store place at %d", x)
		}
		return c
	}
	r.publish(claim(10, false), marketListing{kind: storeSell, owner: 1, name: "A", sell: []marketSellRow{{item: 100, count: 10, price: 7}, {item: 200, count: 1, price: 900}}}, now)
	r.publish(claim(200, false), marketListing{kind: storeSell, owner: 2, name: "B", sell: []marketSellRow{{item: 100, count: 3, price: 5}}}, now)
	r.publish(claim(400, false), marketListing{kind: storeBuy, owner: 3, name: "C", buy: []marketBuyRow{{item: 100, count: 20, price: 4, wanted: 15}}}, now)
	r.publish(claim(600, true), marketListing{kind: storeManufacture, owner: 4, name: "W", craft: []marketCraftRow{{recipe: 5, product: 200, fee: 100}}}, now)
	r.setDemand(10, []demandPiece{{item: 200, most: 1000, recipe: 5, units: 1}, {item: 300, most: 50, units: 2}})
	r.setDemand(11, []demandPiece{{item: 200, most: 1500, recipe: 5, units: 1}})
	r.setWants(4, []wantPiece{{item: 500, units: 2, price: 3000}})
	r.setWants(5, []wantPiece{{item: 500, units: 1, price: 3500}, {item: 501, units: 1, price: 10}})
	for _, c := range []struct {
		bot, item int32
		found     bool
	}{{20, 500, false}, {21, 500, true}, {22, 501, false}} {
		if !r.claimWant(c.bot, c.item, c.found, time.Minute, now) {
			t.Fatalf("bot %d cannot claim %d", c.bot, c.item)
		}
	}
	posted := r.postHandover(10, 5, 0, []int32{4}, 0, now)
	claimed := r.postHandover(11, 6, 0, []int32{4}, 250, now)
	done := r.postHandover(12, 7, 0, []int32{4}, 0, now)
	if !r.claimHandover(claimed, 4, 0, now) || !r.claimHandover(done, 4, 0, now) ||
		!r.readyHandover(done, 4, Point{}, now) || !r.doneHandover(done, 12, now) {
		t.Fatal("the hand-overs do not move")
	}

	got := r.MarketReport(now)
	want := MarketReport{
		Version:   r.boardVersion(now),
		Demand:    []DemandReport{{Item: 200, Customers: 2, Units: 2, Most: 1500}, {Item: 300, Customers: 1, Units: 2, Most: 50}},
		Customers: 2,
		Wants: []WantReport{
			{Item: 500, Units: 3, Price: 3500, Workshops: []int32{4, 5}, Hunting: []int32{20}, Found: []int32{21}},
			{Item: 501, Units: 1, Price: 10, Workshops: []int32{5}, Hunting: []int32{22}},
		},
		WantPieces: 3, Claims: 3,
		Listings: []ListingReport{
			{Item: 100, SellUnits: 13, SellPrice: 5, BuyUnits: 15, BuyPrice: 4},
			{Item: 200, SellUnits: 1, SellPrice: 900, Crafts: 1, CraftFee: 100},
		},
		Stores: 4,
		Handovers: []HandoverReport{
			{ID: posted, Customer: 10, Recipe: 5, State: "posted"},
			{ID: claimed, Customer: 11, Crafter: 4, Recipe: 6, Price: 250, State: "claimed"},
		},
	}
	if want.Version == 0 || !reflect.DeepEqual(got, want) {
		t.Fatalf("report\n%+v\nwant\n%+v", got, want)
	}

	// Two hours on the claims and the hand-overs expired; the rest stays.
	later := r.MarketReport(now.Add(2 * time.Hour))
	if later.Claims != 0 || later.Handovers != nil || later.Wants[0].Hunting != nil || later.Wants[0].Found != nil ||
		!reflect.DeepEqual(later.Demand, want.Demand) || !reflect.DeepEqual(later.Listings, want.Listings) {
		t.Errorf("report two hours on %+v, want no claim nor hand-over and the same demand and listings", later)
	}
}
