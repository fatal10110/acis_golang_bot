package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// drFar is the second town of drPair's board, out of the first's radius.
var drFar = Point{X: 100000}

// TestCustomerBuyTrip checks the call of a customer sale to its customer
// (DH6, buyTown and the supply trip's causeBuy): a post naming the
// customer in the far town calls it there, one in the town nearest it
// calls it to the zero point (the trip's own town); a customer with karma,
// with no post, or with a post it does not buy (its demand dropped) is
// called nowhere. A called customer at its spot starts a supply trip of
// cause causeBuy with the goal buyTown names, recalling to town first.
func TestCustomerBuyTrip(t *testing.T) {
	tests := []struct {
		name   string
		at     Point // where the holder posts
		edit   func(holder, cust *Brain)
		called bool
		goal   Point
	}{
		{name: "a post in the far town", at: drFar, called: true, goal: drFar},
		{name: "a post in its own town", called: true},
		{name: "karma", at: drFar, edit: func(_, c *Brain) { c.world.Self.Karma = 100 }},
		{name: "no post", at: drFar, edit: func(h, _ *Brain) { h.hand.post = false }},
		{name: "a post it does not buy", at: drFar, edit: func(_, c *Brain) { c.demand.sent = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			holder, cust, _ := drPair(t)
			holder.world.Self.move = stopAt(tt.at)
			if tt.edit != nil {
				tt.edit(holder, cust)
			}
			now := at(time.Second)
			holder.ruleHandover(now)
			now = at(2 * time.Second)
			setNow(cust, now)
			goal, ok := cust.buyTown(now)
			if ok != tt.called || goal != tt.goal {
				t.Fatalf("buyTown = %v %v, want %v %v", goal, ok, tt.goal, tt.called)
			}
			if got := cust.buyCalled(); got != tt.called {
				t.Fatalf("buyCalled = %v, want %v", got, tt.called)
			}
			want := causeNone
			if tt.called {
				want = causeBuy
			}
			if c := cust.supplyCause(); c != want {
				t.Fatalf("supplyCause = %d, want %d", c, want)
			}
			if !tt.called {
				return
			}
			cust.cfg.Spots = NewSpotRegistry([]datapack.Spot{testSpot("s", 0, 0, 3, 6, 9)}, 1)
			cust.spot.held, cust.spot.arrived = true, true
			cust.world.Inventory.Items[0x2a03] = lootStack(0x2a03, scrollOfEscape, 1)
			if a, ok := cust.ruleSupply(now); !ok || a.kind != actUseItem {
				t.Fatalf("ruleSupply = %+v %v, want the Scroll of Escape's use", a, ok)
			}
			if v := &cust.supplyTrip; v.cause != causeBuy || v.goal != tt.goal {
				t.Fatalf("supply trip cause %d goal %v, want cause %d goal %v", v.cause, v.goal, causeBuy, tt.goal)
			}
		})
	}
}

// TestSaleTownItems checks the town a supply trip takes a found item to
// (saleTown, DH6): the sale town tests' Oren farmer, its scroll sale off,
// carries drPiece; a Giran workshop that wants it at more than the fare
// and than a merchant pays takes the trip to Giran; an Oren workshop that
// wants it too, or a customer who pays for it (a customer comes to any
// town), keeps the trip's own town, as does a want at the fare, one at
// what a merchant pays, or the piece kept for the bot's own use.
func TestSaleTownItems(t *testing.T) {
	const wantPrice int64 = 12000
	tests := []struct {
		name  string
		setup func(b *Brain, r *StoreRegistry)
		want  Point
	}{
		{name: "a Giran workshop wants it", want: giranTown},
		{name: "an Oren workshop wants it too", setup: func(_ *Brain, r *StoreRegistry) {
			claim, ok := r.claim(orenTown, true)
			l := saleListing
			l.kind, l.owner = storeManufacture, saleTownWs+1
			if !ok || !r.publish(claim, l, t0) {
				t.Fatal("Oren workshop listing not published")
			}
			r.setWants(saleTownWs+1, []wantPiece{{item: drPiece, units: 1, price: wantPrice}})
		}},
		{name: "a customer pays for it", setup: func(_ *Brain, r *StoreRegistry) {
			r.setDemand(drCustomer, []demandPiece{{item: drPiece, most: drMost, pays: drPays, units: 1}})
		}},
		{name: "a want at the fare", setup: func(_ *Brain, r *StoreRegistry) {
			r.setWants(saleTownWs, []wantPiece{{item: drPiece, units: 1, price: giranFare}})
		}},
		{name: "a want at what a merchant pays", setup: func(b *Brain, _ *StoreRegistry) {
			b.cfg.Travel.prices[drPiece] = int32(wantPrice) * 2
		}},
		{name: "kept for its own use", setup: func(b *Brain, _ *StoreRegistry) { b.persona.Shop.Keep = []int32{drPiece} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, r := newSaleTownBrain(t, 100_000, saleListing, giranTown)
			b.persona.Project.SellScrolls = false
			b.world.Inventory.Items[drPieceObj] = lootStack(drPieceObj, drPiece, 1)
			b.cfg.Travel.prices[drPiece] = drRef
			r.setWants(saleTownWs, []wantPiece{{item: drPiece, units: 1, price: wantPrice}})
			if tt.setup != nil {
				tt.setup(b, r)
			}
			if got := b.saleTown(at0()); got != tt.want {
				t.Fatalf("saleTown = %v, want %v", got, tt.want)
			}
		})
	}
}
