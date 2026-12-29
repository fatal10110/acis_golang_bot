package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// gearDemand has customer demand the fixture's piece at 9000.
func gearDemand(reg *botclient.StoreRegistry, customer int32) {
	var gear botclient.DemandPiece
	gear.SetItem(visitGear)
	gear.SetMost(9000)
	gear.SetPays(9000)
	gear.SetUnits(1)
	reg.SetDemand(customer, []botclient.DemandPiece{gear})
}

// TestSaleUnclaimedWait: after unclaimedPosts posts of an item that only customers were named
// in expired unclaimed, the next waits unclaimedWait; a customer not named in them,
// unclaimedForget, a sale of the item and Stop restore itemCustomerWait, and a post naming a
// workshop neither counts nor is cut (#1671).
func TestSaleUnclaimedWait(t *testing.T) {
	const (
		newCustomer = int32(0x10000f01)
		visits      = 20 * time.Minute
	)
	tests := []struct {
		name string
		// posts expire unclaimed before the post under test.
		posts int
		// shop has the workshop want the piece while they are posted.
		shop bool
		edit func(h *tradeRig, reg *botclient.StoreRegistry)
		// after is added to the time of the post under test.
		after time.Duration
		ttl   time.Duration
	}{
		{name: "fewer than the count", posts: unclaimedPosts - 1, ttl: itemCustomerWait},
		{name: "the count", posts: unclaimedPosts, ttl: unclaimedWait},
		{name: "past the count", posts: unclaimedPosts + 2, ttl: unclaimedWait},
		{
			name: "a customer not named in them", posts: unclaimedPosts, ttl: itemCustomerWait,
			edit: func(_ *tradeRig, reg *botclient.StoreRegistry) { gearDemand(reg, newCustomer) },
		},
		{name: "forgotten", posts: unclaimedPosts, after: unclaimedForget, ttl: itemCustomerWait},
		{name: "forgotten though posted on since", posts: unclaimedPosts + 2, after: unclaimedForget - 2*visits, ttl: itemCustomerWait},
		{
			name: "the piece sold", posts: unclaimedPosts, ttl: itemCustomerWait,
			edit: func(h *tradeRig, _ *botclient.StoreRegistry) { h.m.ItemSaleOver(visitGear, true) },
		},
		{
			name: "the market stopped", posts: unclaimedPosts, ttl: itemCustomerWait,
			edit: func(h *tradeRig, reg *botclient.StoreRegistry) {
				h.m.Stop()
				gearDemand(reg, selfID)
			},
		},
		{name: "a workshop's posts", posts: unclaimedPosts, shop: true, ttl: itemCustomerWait},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, reg := saleVisit(t)
			shopWants(reg)
			if tt.shop {
				// The workshop and the customer offer one price: a post names both.
				shopWants(reg, visitGear, 9000)
			}
			now := at(time.Second)
			for i := range tt.posts {
				h.arrive()
				if got := h.sale(now); got != visitGear {
					t.Fatalf("post %d: %d, want the piece", i, got)
				}
				if tt.shop {
					h.waits(reg, now, itemVisitWait)
				}
				h.m.ItemSaleUnclaimed(now.Add(visits))
				now = now.Add(visits)
			}
			if tt.shop {
				shopWants(reg)
			}
			if tt.edit != nil {
				tt.edit(h, reg)
			}
			h.m.items = itemVisit{}
			h.arrive()
			now = now.Add(tt.after)
			if got := h.sale(now); got != visitGear {
				t.Fatalf("post under test: %d, want the piece", got)
			}
			h.waits(reg, now, tt.ttl)
		})
	}
}

// TestCustomerBuyTownPostLeft: a post with less than itemCallLead to wait calls its customer to
// no town, an older one that ends sooner is passed over for a younger one, and the customer in
// the post's town claims it all the same (#1671).
func TestCustomerBuyTownPostLeft(t *testing.T) {
	type post struct {
		town   int
		holder int32
		ttl    time.Duration
	}
	tests := []struct {
		name  string
		posts []post
		call  bool
		goal  botclient.Point
	}{
		{name: "enough left", posts: []post{{1, holder, itemCallLead}}, call: true, goal: farTown},
		{name: "too little left", posts: []post{{1, holder, itemCallLead - time.Second}}},
		{name: "the older one too short", posts: []post{{1, holder, time.Minute}, {0, holder + 1, itemCustomerWait}}, call: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := twoTowns()
			c := newTradeRig(t, reg, selfID, adena(20000))
			c.demands(reg, salePays)
			for _, p := range tt.posts {
				reg.PostItemSale(p.holder, skinTpl, p.town, []int32{selfID}, salePays, p.ttl, t0)
			}
			goal, ok := c.m.buyTown(t0)
			want := botclient.Point{}
			if tt.goal != want {
				want = reg.TownPoint(1)
			}
			if ok != tt.call || goal != want {
				t.Fatalf("called %v to %v, want %v to %v", ok, goal, tt.call, want)
			}
		})
	}
	t.Run("claimed in town", func(t *testing.T) {
		reg := twoTowns()
		c := newTradeRig(t, reg, selfID, adena(20000))
		c.demands(reg, salePays)
		reg.PostItemSale(holder, skinTpl, 0, []int32{selfID}, salePays, unclaimedWait, t0)
		if _, ok := c.m.ItemBuy(t0); !ok || !c.tr.Hand().Buys {
			t.Fatalf("not claimed: %+v", c.tr.Hand())
		}
	})
}
