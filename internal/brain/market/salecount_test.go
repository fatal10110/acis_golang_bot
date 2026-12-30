package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
)

// The count of a customer sale (#1595, docs/demand-hunts.md "The count of a sale"): the seller
// offers what it carries up to a want's open units, the claimer takes what it lacks, pays and
// carries. The material is skinTpl, which stacks.

// wantedUnits sets the units the fixture workshop wants of skinTpl at price a unit.
func wantedUnits(reg *botclient.StoreRegistry, owner, units, price int32) {
	var w botclient.WantPiece
	w.SetItem(skinTpl)
	w.SetUnits(units)
	w.SetPrice(int64(price))
	reg.SetWants(owner, []botclient.WantPiece{w})
}

// postedUnits is the units of board hand-over id.
func postedUnits(reg *botclient.StoreRegistry, id int, now time.Time) int32 {
	v, _ := reg.Snapshot(0, now)
	for _, h := range v.Handovers() {
		if h.ID() == id {
			return h.Count()
		}
	}
	return 0
}

// handover is board hand-over id at now.
func handover(t *testing.T, reg *botclient.StoreRegistry, id int, now time.Time) botclient.MarketHandover {
	t.Helper()
	v, _ := reg.Snapshot(0, now)
	for _, h := range v.Handovers() {
		if h.ID() == id {
			return h
		}
	}
	t.Fatalf("no hand-over %d", id)
	return botclient.MarketHandover{}
}

// TestCustomerBuysUnits: a customer takes of a counted post the units its piece still lacks, its
// adena past the gear floor pays and its load takes under the half-speed band, one of an item that
// is no countable stack; a price over its pays takes none.
func TestCustomerBuysUnits(t *testing.T) {
	const pays = 100
	piece := func(s *tradeRig, units int32) {
		var p botclient.DemandPiece
		p.SetItem(skinTpl)
		p.SetMost(pays)
		p.SetPays(pays)
		p.SetUnits(units)
		s.m.pub.sent = []botclient.DemandPiece{p}
	}
	tests := []struct {
		name         string
		offered      int32
		units, price int32
		carried      int32
		adena        int32
		edit         func(s *tradeRig)
		want         int32
	}{
		{name: "the whole post", offered: 30, units: 156, price: pays, adena: 101000, want: 30},
		{name: "a partial fill: the piece lacks fewer", offered: 200, units: 156, price: pays, carried: 10, adena: 101000, want: 146},
		{name: "too little adena", offered: 30, units: 156, price: pays, adena: 1750, want: 7},
		{name: "adena for none", offered: 30, units: 156, price: pays, adena: 1099, want: 0},
		{name: "too much weight", offered: 30, units: 156, price: pays, adena: 101000, edit: func(s *tradeRig) {
			s.tm.Weights()[skinTpl], s.w.Self.MaxLoad = 1000, 10000
		}, want: 6},
		{name: "no room for one", offered: 30, units: 156, price: pays, adena: 101000, edit: func(s *tradeRig) {
			s.tm.Weights()[skinTpl], s.w.Self.MaxLoad = 7000, 10000
		}, want: 0},
		{name: "a price over its pays", offered: 30, units: 156, price: pays + 1, adena: 101000, want: 0},
		{name: "a post of one", offered: 1, units: 156, price: pays, adena: 101000, want: 1},
		{name: "equipment hands one", offered: 30, units: 156, price: pays, adena: 101000, edit: func(s *tradeRig) { s.tm.Equipment()[skinTpl] = true }, want: 1},
		{name: "an item that does not stack hands one", offered: 30, units: 156, price: pays, adena: 101000, edit: func(s *tradeRig) { delete(s.tm.Stackable(), skinTpl) }, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := twoTowns()
			items := []botclient.Item{adena(tt.adena)}
			if tt.carried > 0 {
				items = append(items, botclient.Item{ObjectID: holdObj, TemplateID: skinTpl, Count: tt.carried})
			}
			c := newTradeRig(t, reg, selfID, items...)
			// The gear package weighs a purchase (Gear.LoadFits); its rebuild of the market
			// keeps the rig's trade.
			c.useGear()
			c.m.d.Trade, c.m.d.Now = c.tr, func() time.Time { return t0 }
			piece(c, tt.units)
			if tt.edit != nil {
				tt.edit(c)
			}
			id := reg.PostItemSaleUnits(holder, skinTpl, 0, []int32{selfID}, tt.price, tt.offered, botclient.SaleRosterTTL, t0)
			if got := c.m.BuysUnits(handover(t, reg, id, t0)); got != tt.want {
				t.Fatalf("takes %d, want %d", got, tt.want)
			}
		})
	}
}

// TestCustomerClaimsUnits: the claim fixes the count at what the claimer takes, on the board and in
// the trade's run, whose price is of them all; a claim of the present brain's takes one.
func TestCustomerClaimsUnits(t *testing.T) {
	reg := twoTowns()
	c := newTradeRig(t, reg, selfID, adena(2000))
	c.demands(reg, 100)
	c.m.pub.sent[0].SetUnits(156)
	id := reg.PostItemSaleUnits(holder, skinTpl, 0, []int32{selfID}, 100, 30, botclient.SaleRosterTTL, t0)
	if _, ok := c.m.ItemBuy(at(time.Second)); !ok {
		t.Fatal("no claim")
	}
	h := c.tr.Hand()
	spare := (2000 - c.m.floor(tierOf(c))) / 100
	if got := postedUnits(reg, id, at(time.Second)); h.Units != int32(spare) || got != h.Units || int64(h.Pays) != 100*spare {
		t.Fatalf("claim of %d units on the board %d, pays %d, want %d units", h.Units, got, h.Pays, spare)
	}

	other := reg.PostItemSaleUnits(holder+1, skinTpl, 0, []int32{selfID}, 100, 30, botclient.SaleRosterTTL, t0)
	if !reg.ClaimHandover(other, selfID, 0, at(time.Second)) || postedUnits(reg, other, at(time.Second)) != 1 {
		t.Fatalf("a plain claim hands %d, want 1", postedUnits(reg, other, at(time.Second)))
	}
}

// TestWorkshopBuysUnits: a workshop takes of a counted post the units its want has not bought, and
// none once it bought them all.
func TestWorkshopBuysUnits(t *testing.T) {
	r, reg := scrollRig(t, adena(100000))
	r.p.Workshop.TownMax = time.Hour
	r.m.d.Trade = trade.New(trade.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Recorder: r.m.d.Recorder, Shop: r.shop})
	var w botclient.WantPiece
	w.SetItem(skinTpl)
	w.SetUnits(24)
	w.SetPrice(100)
	r.m.hunt.pubSent = []botclient.WantPiece{w}
	id := reg.PostItemSaleUnits(holder, skinTpl, 0, []int32{selfID}, 100, 30, botclient.SaleRosterTTL, t0)
	for _, step := range []struct {
		bought, want int32
	}{{0, 24}, {4, 20}, {20, 0}} {
		if step.bought > 0 {
			r.m.ItemBought(skinTpl, step.bought, at(time.Second))
		}
		if got := r.m.BuysUnits(handover(t, reg, id, t0)); got != step.want {
			t.Fatalf("after %d more bought: takes %d, want %d", step.bought, got, step.want)
		}
	}
}

// TestSellerCountsUnits: a seller offers the units it carries up to the largest open want among the
// buyers, not their sum; the units on the way to a buyer count against its want, and a want they
// fill is not posted; a done sale counts no more. After a sale the next post offers what is left,
// before the InventoryUpdate, and the sale posted and standing holds its units.
func TestSellerCountsUnits(t *testing.T) {
	seller := func(t *testing.T, have int32, wants ...int32) (*tradeRig, *botclient.StoreRegistry) {
		t.Helper()
		reg := twoTowns()
		h := newTradeRig(t, reg, holder, adena(1000), botclient.Item{ObjectID: holdObj, TemplateID: skinTpl, Count: have})
		h.tm.Prices()[skinTpl] = 100
		for i, units := range wants {
			owner := selfID + int32(i)
			h.publishAt(workshopListing(owner, 0), int32(200*i))
			wantedUnits(reg, owner, units, 100)
		}
		h.arrive()
		return h, reg
	}
	offered := func(h *tradeRig, reg *botclient.StoreRegistry, now time.Time) int32 {
		if !h.m.PostItemSale(now) {
			return 0
		}
		return postedUnits(reg, h.tr.Hand().ID, now)
	}

	t.Run("the largest open want, not their sum", func(t *testing.T) {
		h, reg := seller(t, 40, 24, 10)
		if got := offered(h, reg, t0); got != 24 || h.tr.Hand().Offered != 24 {
			t.Fatalf("offered %d (run %d), want 24", got, h.tr.Hand().Offered)
		}
		if held := h.m.visitHolds(t0)[skinTpl]; held < 24 {
			t.Fatalf("held %d, want the standing sale's 24", held)
		}
	})
	t.Run("the units on the way", func(t *testing.T) {
		h, reg := seller(t, 40, 24)
		other := reg.PostItemSaleUnits(holder+1, skinTpl, 0, []int32{selfID}, 100, 10, botclient.SaleRosterTTL, t0)
		if got := offered(h, reg, t0); got != 14 {
			t.Fatalf("with 10 posted: offered %d, want 14", got)
		}
		reg.ClaimHandoverUnits(other, selfID, 0, 10, t0)
		reg.ReleaseHandover(h.tr.Hand().ID, holder)
		h.arrive()
		if got := offered(h, reg, t0); got != 14 {
			t.Fatalf("with 10 claimed: offered %d, want 14", got)
		}
		reg.ReleaseHandover(h.tr.Hand().ID, holder)
		reg.ReadyHandover(other, selfID, botclient.Point{}, t0)
		reg.DoneHandover(other, selfID, t0)
		h.arrive()
		if got := offered(h, reg, t0); got != 24 {
			t.Fatalf("with 10 done: offered %d, want 24", got)
		}
	})
	t.Run("a want filled by the units on the way", func(t *testing.T) {
		h, reg := seller(t, 40, 24)
		reg.PostItemSaleUnits(holder+1, skinTpl, 0, []int32{selfID}, 100, 24, botclient.SaleRosterTTL, t0)
		if got := offered(h, reg, t0); got != 0 {
			t.Fatalf("offered %d, want no post", got)
		}
	})
	t.Run("what is left after a sale", func(t *testing.T) {
		h, reg := seller(t, 40, 24)
		if got := offered(h, reg, t0); got != 24 {
			t.Fatalf("offered %d, want 24", got)
		}
		reg.ReleaseHandover(h.tr.Hand().ID, holder)
		h.tr.Hand().ID = 0
		h.m.ItemSaleOver(skinTpl, 24)
		// The bag still shows 40.
		if got := offered(h, reg, at(time.Second)); got != 16 {
			t.Fatalf("after selling 24 of 40: offered %d, want 16", got)
		}
	})
}

// tierOf is the adena tier rig s pays a bought item from.
func tierOf(s *tradeRig) needs.Tier {
	if s.m.workshops() {
		return needs.TierWorkshop
	}
	return needs.TierGear
}

// TestSellerCountsCustomerUnits: a customer's demand piece is open for its units, the shots of a
// craft's batch.
func TestSellerCountsCustomerUnits(t *testing.T) {
	reg := twoTowns()
	h := newTradeRig(t, reg, holder, adena(1000), botclient.Item{ObjectID: holdObj, TemplateID: skinTpl, Count: 200})
	h.tm.Prices()[skinTpl] = 100
	var p botclient.DemandPiece
	p.SetItem(skinTpl)
	p.SetMost(100)
	p.SetPays(100)
	p.SetUnits(156)
	reg.SetDemand(selfID, []botclient.DemandPiece{p})
	h.arrive()
	// No workshop wants it: the first post alone is what holds the buy store off.
	if held := h.m.visitHolds(t0)[skinTpl]; held != 156 {
		t.Fatalf("armed: held %d, want the first post's 156", held)
	}
	if !h.m.PostItemSale(t0) {
		t.Fatal("no post")
	}
	if got := postedUnits(reg, h.tr.Hand().ID, t0); got != 156 {
		t.Fatalf("offered %d, want the piece's 156", got)
	}
}

// TestVisitHoldsCounts: the buy store is held off the units of the visit's first post still to
// make, and of the post standing, not one of each.
func TestVisitHoldsCounts(t *testing.T) {
	reg := twoTowns()
	h := newTradeRig(t, reg, holder, adena(1000), botclient.Item{ObjectID: holdObj, TemplateID: skinTpl, Count: 40})
	h.tm.Prices()[skinTpl] = 100
	h.publishAt(workshopListing(selfID, 0), 0)
	wantedUnits(reg, selfID, 24, 100)
	h.arrive()
	// The first post takes the whole open want, and the posts after it find none left of it.
	if held := h.m.visitHolds(t0)[skinTpl]; held != 24 {
		t.Fatalf("armed: held %d, want the first post's 24", held)
	}
	if !h.m.PostItemSale(t0) {
		t.Fatal("no post")
	}
	h.m.items.over = true
	if held := h.m.visitHolds(t0)[skinTpl]; held != 24 {
		t.Fatalf("standing: held %d, want its 24", held)
	}
}
