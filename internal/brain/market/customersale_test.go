package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// The customer sale's fixture (DH6): a holder carrying the piece skinTpl (reference price 10, a
// merchant pays 5) and a customer, the rig's bot, whose demand piece of it pays salePays, both
// at the origin of the board's first town.
const (
	holder   = int32(0x10000e01)
	salePays = int32(600)
	holdObj  = int32(0x30000e01)
)

// farTown is the board's second town.
var farTown = botclient.Point{X: 100000}

// tradeRig is one bot of the customer sale: its market over a real trade, the board shared.
type tradeRig struct {
	*rig
	tr *trade.Trade
}

// newTradeRig is a rig for the bot id carrying items on board reg, its market over a real trade.
func newTradeRig(t *testing.T, reg *botclient.StoreRegistry, id int32, items ...botclient.Item) *tradeRig {
	t.Helper()
	r := newRig(t, func(p *botclient.Persona) { p.Supply.Extra = nil }, items...)
	r.w.Self.ObjectID = id
	r.cfg.Market = reg
	tr := trade.New(trade.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Recorder: r.m.d.Recorder, Shop: r.shop})
	r.m.d.Trade = tr
	r.m.d.Now = func() time.Time { return t0 }
	return &tradeRig{rig: r, tr: tr}
}

// demands gives the customer's board the demand piece of skinTpl at pays, which it published.
func (s *tradeRig) demands(reg *botclient.StoreRegistry, pays int32) {
	var p botclient.DemandPiece
	p.SetItem(skinTpl)
	p.SetMost(9000)
	p.SetPays(int64(pays))
	p.SetUnits(1)
	s.m.pub.sent = []botclient.DemandPiece{p}
	reg.SetDemand(s.w.Self.ObjectID, s.m.pub.sent)
}

// moveTo puts the bot at p.
func (s *tradeRig) moveTo(p botclient.Point) {
	s.w.Apply(botclient.TeleportToLocation{ObjectID: s.w.Self.ObjectID, Pos: p, Fast: true}, t0)
}

// salePair is a holder with a town arrival behind it and the customer, on one board of two towns.
func salePair(t *testing.T) (h, c *tradeRig, reg *botclient.StoreRegistry) {
	t.Helper()
	reg = twoTowns()
	h = newTradeRig(t, reg, holder, adena(1000), botclient.Item{ObjectID: holdObj, TemplateID: skinTpl, Count: 1})
	h.tr.Arrived()
	c = newTradeRig(t, reg, selfID, adena(20000))
	c.demands(reg, salePays)
	return h, c, reg
}

// TestCustomerSaleFlow runs the customer's side of a sale end to end: the holder posts its
// piece at the customer's pays naming it, the customer claims it in that town and stands ready
// (ItemBuy), the turn held while the board's claim waits and while the holder's trade is open,
// and past HandoverWait it gives the claim up and forgets it (ErrandGaveUp itemsale claim).
func TestCustomerSaleFlow(t *testing.T) {
	h, c, reg := salePair(t)
	now := at(time.Second)
	if !h.m.PostItemSale(now) {
		t.Fatal("the holder posted no sale")
	}
	if hand := h.tr.Hand(); !hand.Sells || hand.Sale != skinTpl || hand.Price != salePays || hand.Post {
		t.Fatalf("holder hand-over %+v, want the piece's sale posted at the pays", hand)
	}
	v, _ := reg.Snapshot(0, now)
	if hs := v.Handovers(); len(hs) != 1 || hs[0].Item() != skinTpl || hs[0].Price() != salePays || hs[0].Customer() != holder || !slices.Equal(hs[0].Crafters(), []int32{selfID}) || hs[0].Recipe() != 0 {
		t.Fatalf("hand-overs %v, want one naming the customer", hs)
	}
	if h.m.PostItemSale(now) {
		t.Error("the visit posted a second sale")
	}

	now = at(2 * time.Second)
	if a, ok := c.m.ItemBuy(now); !ok || a.Kind() != 0 {
		t.Fatalf("customer ItemBuy = %v %v, want the turn held with no frame", a.Kind(), ok)
	}
	if hand := c.tr.Hand(); !hand.Buys || hand.Scroll != skinTpl || hand.Pays != salePays || hand.Customer != holder || !hand.ReadyAt.Equal(now) {
		t.Fatalf("customer hand-over %+v, want the sale claimed and ready", hand)
	}
	if v, _ := reg.Snapshot(0, now); v.Handovers()[0].State() != botclient.HandoverReady {
		t.Fatalf("board %v, want ready", v.Handovers()[0].State())
	}

	// A stranger's trade does not hold the turn; the holder's trade does, past the wait too.
	c.w.Apply(botclient.TradeStart{PartnerID: other}, now)
	if _, ok := c.m.ItemBuy(now.Add(time.Second)); ok {
		t.Error("the turn is held for another player's trade")
	}
	c.w.Apply(botclient.SendTradeDone{}, now)
	c.w.Apply(botclient.TradeStart{PartnerID: holder}, now)
	if _, ok := c.m.ItemBuy(now.Add(botclient.HandoverWait + time.Second)); !ok {
		t.Error("the turn is not held while the holder's trade is open")
	}
	c.w.Apply(botclient.SendTradeDone{}, now)

	if _, ok := c.m.ItemBuy(now.Add(botclient.HandoverWait - time.Second)); !ok {
		t.Fatal("the turn is not held within HandoverWait")
	}
	if _, ok := c.m.ItemBuy(now.Add(botclient.HandoverWait)); ok {
		t.Fatal("the turn is held past HandoverWait")
	}
	if hand := c.tr.Hand(); hand.Buys || hand.Claim != 0 {
		t.Errorf("customer hand-over %+v, want the claim forgotten", hand)
	}
	if got := c.gaveUp(); !slices.Equal(got, []string{"step=claim reason=timeout"}) {
		t.Errorf("give-ups %v, want one claim timeout", got)
	}
}

// TestCustomerSalePost holds the holder's post and the customer's claim: no post when the pays
// is no more than a merchant pays, with no buyer, when the only buyer is the holder itself, for
// a workshop holder or a piece the holder keeps for its own use; the customer claims only while
// the adena past its gear floor pays the price, its demand still holds the piece and it carries
// none yet, and only in the post's town.
func TestCustomerSalePost(t *testing.T) {
	tests := []struct {
		name        string
		edit        func(h, c *tradeRig, reg *botclient.StoreRegistry)
		post, claim bool
	}{
		{name: "posted and claimed", post: true, claim: true},
		{name: "pays at the merchant's", edit: func(h, _ *tradeRig, _ *botclient.StoreRegistry) { h.tm.Prices()[skinTpl] = salePays * 2 }},
		{name: "no buyer", edit: func(_, _ *tradeRig, reg *botclient.StoreRegistry) { reg.SetDemand(selfID, nil) }},
		{name: "the holder's own demand", edit: func(h, _ *tradeRig, reg *botclient.StoreRegistry) {
			reg.SetDemand(selfID, nil)
			h.demands(reg, salePays)
		}},
		{name: "a workshop holder", edit: func(h, _ *tradeRig, _ *botclient.StoreRegistry) {
			h.p.Workshop.TownMax = 1
		}},
		{name: "the piece kept for the holder's use", edit: func(h, _ *tradeRig, _ *botclient.StoreRegistry) { h.p.Shop.Keep = []int32{skinTpl} }},
		{name: "the customer carries the piece already", post: true, edit: func(_, c *tradeRig, _ *botclient.StoreRegistry) {
			c.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 0x30000e02, TemplateID: skinTpl, Count: 1}}}}, t0)
		}},
		{name: "the customer short of the price", post: true, edit: func(_, c *tradeRig, _ *botclient.StoreRegistry) {
			c.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: adena(1000 + salePays - 1)}}}, t0)
		}},
		{name: "the customer's demand dropped", post: true, edit: func(_, c *tradeRig, _ *botclient.StoreRegistry) { c.m.pub.sent = nil }},
		{name: "the customer in another town", post: true, edit: func(_, c *tradeRig, _ *botclient.StoreRegistry) { c.moveTo(farTown) }},
		{name: "the customer on a workshop's side", post: true, edit: func(_, c *tradeRig, _ *botclient.StoreRegistry) {
			c.p.Workshop.TownMax = 1
		}},
		{name: "no board for the customer", post: true, edit: func(_, c *tradeRig, _ *botclient.StoreRegistry) { c.cfg.Market = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, c, reg := salePair(t)
			if tt.edit != nil {
				tt.edit(h, c, reg)
			}
			h.m.PostItemSale(at(time.Second))
			if got := h.tr.Hand().Sells; got != tt.post {
				t.Fatalf("posted %v (%+v), want %v", got, h.tr.Hand(), tt.post)
			}
			c.m.ItemBuy(at(2 * time.Second))
			if got := c.tr.Hand().Buys; got != tt.claim {
				t.Fatalf("claimed %v (%+v), want %v", got, c.tr.Hand(), tt.claim)
			}
		})
	}
}

// TestCustomerBuyTown holds the call of a customer sale to its customer (buyTown, the supply
// trip's cause buy): a post naming the customer in the far town calls it there, one in the
// town the trip starts at calls it to the zero point (the trip's own town); a customer with
// karma, with no post or with a post it does not buy is called nowhere. BuyTown and BuyCalled
// answer from it.
func TestCustomerBuyTown(t *testing.T) {
	tests := []struct {
		name   string
		at     botclient.Point // where the holder posts
		edit   func(h, c *tradeRig)
		trip   bool // the customer's trip starts in the first town
		called bool
		goal   botclient.Point
	}{
		{name: "a post in the far town", at: farTown, called: true, goal: farTown},
		{name: "a post in the trip's own town", trip: true, called: true},
		{name: "a post in the first town, no trip", called: true},
		{name: "karma", at: farTown, edit: func(_, c *tradeRig) { c.w.Self.Karma = 100 }},
		{name: "no post", at: farTown, edit: func(h, _ *tradeRig) { h.tr.Hand().Post = false }},
		{name: "a post it does not buy", at: farTown, edit: func(_, c *tradeRig) { c.m.pub.sent = nil }},
		{name: "a workshop", at: farTown, edit: func(_, c *tradeRig) {
			c.p.Workshop.TownMax = 1
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, c, _ := salePair(t)
			h.moveTo(tt.at)
			if tt.edit != nil {
				tt.edit(h, c)
			}
			if tt.trip {
				c.m.d.Trip = trip.New(trip.Deps{World: c.w, Persona: c.p, Cfg: c.cfg})
			}
			h.m.PostItemSale(at(time.Second))
			now := at(2 * time.Second)
			goal, ok := c.m.buyTown(now)
			if ok != tt.called || goal != tt.goal {
				t.Fatalf("buyTown = %v %v, want %v %v", goal, ok, tt.goal, tt.called)
			}
			if got := c.m.BuyCalled(now); got != tt.called {
				t.Errorf("BuyCalled = %v, want %v", got, tt.called)
			}
			if got := c.m.BuyTown(now); got != tt.goal {
				t.Errorf("BuyTown = %v, want %v", got, tt.goal)
			}
		})
	}
}

// TestSaleToWorkshop holds a workshop's want in the buyers of an item (itemBuyers): the
// workshop of the holder's town that wants the piece is a buyer at its want's price, a want of a
// workshop in another town or with no store of its own is none, the highest price wins and
// the holder's own want is no offer.
func TestSaleToWorkshop(t *testing.T) {
	const workshop, workshop2, price = int32(0x10000e21), int32(0x10000e22), int64(900)
	want := func(item int32, price int64) botclient.WantPiece {
		var w botclient.WantPiece
		w.SetItem(item)
		w.SetUnits(1)
		w.SetPrice(price)
		return w
	}
	tests := []struct {
		name    string
		setup   func(h *tradeRig, reg *botclient.StoreRegistry)
		buyers  []int32
		pays    int64
		hasSale bool
	}{
		{name: "the customer alone", buyers: []int32{selfID}, pays: int64(salePays), hasSale: true},
		{name: "a workshop of the town wants it at more", setup: func(h *tradeRig, reg *botclient.StoreRegistry) {
			h.publishAt(workshopListing(workshop, 0), 0)
			reg.SetWants(workshop, []botclient.WantPiece{want(skinTpl, price)})
		}, buyers: []int32{workshop}, pays: price, hasSale: true},
		{name: "a workshop with the same price too", setup: func(h *tradeRig, reg *botclient.StoreRegistry) {
			h.publishAt(workshopListing(workshop, 0), 0)
			reg.SetWants(workshop, []botclient.WantPiece{want(skinTpl, int64(salePays))})
		}, buyers: []int32{selfID, workshop}, pays: int64(salePays), hasSale: true},
		{name: "a workshop of another town", setup: func(h *tradeRig, reg *botclient.StoreRegistry) {
			h.publishAt(workshopListing(workshop, 0), 100000)
			reg.SetWants(workshop, []botclient.WantPiece{want(skinTpl, price)})
		}, buyers: []int32{selfID}, pays: int64(salePays), hasSale: true},
		{name: "a want with no store in town", setup: func(_ *tradeRig, reg *botclient.StoreRegistry) {
			reg.SetWants(workshop, []botclient.WantPiece{want(skinTpl, price)})
		}, buyers: []int32{selfID}, pays: int64(salePays), hasSale: true},
		{name: "the highest of two workshops", setup: func(h *tradeRig, reg *botclient.StoreRegistry) {
			h.publishAt(workshopListing(workshop, 0), 0)
			h.publishAt(workshopListing(workshop2, 0), 300)
			reg.SetWants(workshop, []botclient.WantPiece{want(skinTpl, price)})
			reg.SetWants(workshop2, []botclient.WantPiece{want(skinTpl, price+1)})
		}, buyers: []int32{workshop2}, pays: price + 1, hasSale: true},
		{name: "the holder's own want", setup: func(h *tradeRig, reg *botclient.StoreRegistry) {
			h.publishAt(workshopListing(holder, 0), 0)
			reg.SetWants(holder, []botclient.WantPiece{want(skinTpl, 5000)})
		}, buyers: []int32{selfID}, pays: int64(salePays), hasSale: true},
		{name: "a want of another item", setup: func(h *tradeRig, reg *botclient.StoreRegistry) {
			h.publishAt(workshopListing(workshop, 0), 0)
			reg.SetWants(workshop, []botclient.WantPiece{want(thread, price)})
		}, buyers: []int32{selfID}, pays: int64(salePays), hasSale: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _, reg := salePair(t)
			if tt.setup != nil {
				tt.setup(h, reg)
			}
			now := at(time.Second)
			buyers, pays := h.m.itemBuyers(skinTpl, 0, now)
			if !slices.Equal(buyers, tt.buyers) || pays != tt.pays {
				t.Fatalf("itemBuyers = %v at %d, want %v at %d", buyers, pays, tt.buyers, tt.pays)
			}
			if got := h.m.PostItemSale(now); got != tt.hasSale {
				t.Errorf("PostItemSale = %v, want %v", got, tt.hasSale)
			}
		})
	}
}

// TestWorkshopBuysItem holds the claim of a workshop's own want (BuysUnits for a workshop): its
// posted want price (pubSent) must reach the sale's price.
func TestWorkshopBuysItem(t *testing.T) {
	reg := twoTowns()
	r := newTradeRig(t, reg, selfID, adena(20000))
	r.p.Workshop.TownMax = 1
	var w botclient.WantPiece
	w.SetItem(skinTpl)
	w.SetUnits(1)
	w.SetPrice(900)
	r.m.hunt.pubSent = []botclient.WantPiece{w}
	for i, tc := range []struct {
		item  int32
		price int32
		buys  bool
	}{{skinTpl, 900, true}, {skinTpl, 901, false}, {thread, 1, false}} {
		id := reg.PostItemSale(holder+int32(i), tc.item, 0, []int32{selfID}, tc.price, botclient.SaleRosterTTL, t0)
		v, _ := reg.Snapshot(0, t0)
		var e botclient.MarketHandover
		for _, h := range v.Handovers() {
			if h.ID() == id {
				e = h
			}
		}
		if got := r.m.BuysUnits(e) > 0; got != tc.buys {
			t.Errorf("BuysUnits(item %d at %d) = %v, want %v", tc.item, tc.price, got, tc.buys)
		}
	}
}
