package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The fixture of a town visit's sales (#1667): a holder carrying a piece a customer demands
// (visitGear, 4000 over a merchant), five of a cheap material (visitCheap, 50 over) and one of
// a dear one (visitDear, 300 over), the last two wanted by a workshop of the town.
const (
	visitGear  = int32(5001)
	visitCheap = skinTpl
	visitDear  = thread
	visitShop  = int32(0x10000e21)
)

// saleVisit is that holder and its board, the supply trip arrived.
func saleVisit(t *testing.T) (*tradeRig, *botclient.StoreRegistry) {
	t.Helper()
	reg := twoTowns()
	h := newTradeRig(t, reg, holder, adena(1000),
		botclient.Item{ObjectID: 0x30000e11, TemplateID: visitGear, Count: 1},
		botclient.Item{ObjectID: 0x30000e12, TemplateID: visitCheap, Count: 5},
		botclient.Item{ObjectID: 0x30000e13, TemplateID: visitDear, Count: 1})
	h.tm.Prices()[visitGear], h.tm.Prices()[visitCheap], h.tm.Prices()[visitDear] = 10000, 100, 600
	var gear botclient.DemandPiece
	gear.SetItem(visitGear)
	gear.SetMost(9000)
	gear.SetPays(9000)
	gear.SetUnits(1)
	reg.SetDemand(selfID, []botclient.DemandPiece{gear})
	h.publishAt(workshopListing(visitShop, 0), 0)
	shopWants(reg, visitCheap, 100, visitDear, 600)
	h.arrive()
	return h, reg
}

// shopWants sets the fixture workshop's wants: one unit of each item at its price.
func shopWants(reg *botclient.StoreRegistry, pairs ...int32) {
	var out []botclient.WantPiece
	for i := 0; i+1 < len(pairs); i += 2 {
		var w botclient.WantPiece
		w.SetItem(pairs[i])
		w.SetUnits(1)
		w.SetPrice(int64(pairs[i+1]))
		out = append(out, w)
	}
	reg.SetWants(visitShop, out)
}

// arrive is a supply trip's arrival in town, as the kernel tells the two features.
func (s *tradeRig) arrive() {
	s.m.Arrived()
	s.tr.Arrived()
}

// sale posts at now and returns the posted item, 0 for no post.
func (s *tradeRig) sale(now time.Time) int32 {
	if !s.m.PostItemSale(now) {
		return 0
	}
	return s.tr.Hand().Sale
}

// waits fails unless the posted sale is on the board until ttl after from, and gone then.
func (s *tradeRig) waits(reg *botclient.StoreRegistry, from time.Time, ttl time.Duration) {
	s.t.Helper()
	id := s.tr.Hand().ID
	on := func(now time.Time) bool {
		v, _ := reg.Snapshot(0, now)
		return slices.ContainsFunc(v.Handovers(), func(h botclient.MarketHandover) bool { return h.ID() == id })
	}
	if !on(from.Add(ttl - time.Millisecond)) {
		s.t.Fatalf("post %d gone before %v", id, ttl)
	}
	if on(from.Add(ttl)) {
		s.t.Fatalf("post %d still there after %v", id, ttl)
	}
}

// TestSaleVisitPosts: a visit posts the most over the merchant first, a customer's piece with
// a workshop's want behind it for HandoverPostTTL alone, then the workshop's wants, the dear
// one before the cheap, each for what is left of the window; a sold last unit is not posted
// again though the bag still shows it, an item still carried is, and the visit ends at
// itemVisitPosts. The next arrival starts afresh.
func TestSaleVisitPosts(t *testing.T) {
	h, reg := saleVisit(t)
	start := at(time.Second)
	if got := h.sale(start); got != visitGear {
		t.Fatalf("first post %d, want the piece", got)
	}
	h.waits(reg, start, botclient.HandoverPostTTL)

	// The snapshot past the wait expired the piece's post: the next goes.
	now := start.Add(botclient.HandoverPostTTL)
	if got := h.sale(now); got != visitDear {
		t.Fatalf("second post %d, want the dear material", got)
	}
	h.m.ItemSaleOver(visitDear, true)
	if got := h.sale(now.Add(time.Second)); got != visitCheap {
		t.Fatalf("third post %d, want the cheap material: the dear one's only unit is sold", got)
	}
	h.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: 0x30000e13, TemplateID: visitDear}}}}, now)
	h.m.ItemSaleOver(visitCheap, true)
	now = now.Add(2 * time.Second)
	if got := h.sale(now); got != visitCheap {
		t.Fatalf("fourth post %d, want the cheap material again", got)
	}
	h.m.ItemSaleOver(visitCheap, true)
	if got := h.sale(now.Add(time.Second)); got != 0 {
		t.Fatalf("fifth post %d, want none past %d", got, itemVisitPosts)
	}
	h.arrive()
	if got := h.sale(now.Add(2 * time.Second)); got != visitGear {
		t.Fatalf("post of the next visit %d, want the piece", got)
	}
}

// TestSaleVisitWindow: all of a visit's posts wait within itemVisitWait of the first, a later
// one for what is left of it, and none is made with less than HandoverPostTTL left.
func TestSaleVisitWindow(t *testing.T) {
	tests := []struct {
		name string
		left time.Duration
		post bool
	}{
		{"the least a post waits", botclient.HandoverPostTTL, true},
		{"less", botclient.HandoverPostTTL - time.Second, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, reg := saleVisit(t)
			start := at(time.Second)
			h.sale(start)
			h.m.ItemSaleOver(visitGear, true)
			now := start.Add(itemVisitWait - tt.left)
			if got := h.sale(now) != 0; got != tt.post {
				t.Fatalf("posted %v with %v left, want %v", got, tt.left, tt.post)
			}
			if tt.post {
				h.waits(reg, now, tt.left)
			}
		})
	}
}

// TestSaleVisitFirstWait: a first post naming a workshop waits the whole window, one naming
// customers alone itemCustomerWait, and HandoverPostTTL with a workshop's want behind it.
func TestSaleVisitFirstWait(t *testing.T) {
	tests := []struct {
		name string
		edit func(reg *botclient.StoreRegistry)
		item int32
		ttl  time.Duration
	}{
		{"a customer's with no want behind it", func(reg *botclient.StoreRegistry) { shopWants(reg) }, visitGear, itemCustomerWait},
		{"a workshop's", func(reg *botclient.StoreRegistry) { reg.SetDemand(selfID, nil) }, visitDear, itemVisitWait},
		{"a customer's with a want behind it", func(*botclient.StoreRegistry) {}, visitGear, botclient.HandoverPostTTL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, reg := saleVisit(t)
			tt.edit(reg)
			start := at(time.Second)
			if got := h.sale(start); got != tt.item {
				t.Fatalf("post %d, want %d", got, tt.item)
			}
			h.waits(reg, start, tt.ttl)
		})
	}
}

// TestSaleVisitEnds: no further post after a failed sale, out of the first one's town, or with
// no workshop's want left (a customer's piece is a first post alone), and an ended visit stays
// ended though the cause is gone.
func TestSaleVisitEnds(t *testing.T) {
	tests := []struct {
		name string
		end  func(h *tradeRig, reg *botclient.StoreRegistry)
		undo func(h *tradeRig, reg *botclient.StoreRegistry)
	}{
		{"a failed sale", func(h *tradeRig, _ *botclient.StoreRegistry) { h.m.ItemSaleOver(visitDear, false) }, func(*tradeRig, *botclient.StoreRegistry) {}},
		{"another board town", func(h *tradeRig, reg *botclient.StoreRegistry) {
			h.publishAt(workshopListing(visitShop+1, 0), farTown.X)
			var w botclient.WantPiece
			w.SetItem(visitCheap)
			w.SetUnits(1)
			w.SetPrice(100)
			reg.SetWants(visitShop+1, []botclient.WantPiece{w})
			h.moveTo(farTown)
		}, func(h *tradeRig, _ *botclient.StoreRegistry) { h.moveTo(botclient.Point{}) }},
		{
			"out of every town", func(h *tradeRig, _ *botclient.StoreRegistry) { h.moveTo(botclient.Point{X: 50000}) },
			func(h *tradeRig, _ *botclient.StoreRegistry) { h.moveTo(botclient.Point{}) },
		},
		{
			"no want left", func(_ *tradeRig, reg *botclient.StoreRegistry) { shopWants(reg) },
			func(_ *tradeRig, reg *botclient.StoreRegistry) { shopWants(reg, visitCheap, 100) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, reg := saleVisit(t)
			shopWants(reg, visitDear, 600, visitCheap, 100)
			reg.SetDemand(selfID, nil)
			h.sale(at(time.Second))
			tt.end(h, reg)
			if got := h.sale(at(2 * time.Second)); got != 0 {
				t.Fatalf("post %d, want none", got)
			}
			tt.undo(h, reg)
			if got := h.sale(at(3 * time.Second)); got != 0 {
				t.Fatalf("post %d of an ended visit, want none", got)
			}
		})
	}
}

// TestSaleVisitArrival: a visit that posted another kind of hand-over (no armed post left)
// gets no item sale from the visit before it, whose window still runs.
func TestSaleVisitArrival(t *testing.T) {
	h, _ := saleVisit(t)
	h.sale(at(time.Second))
	h.arrive()
	h.tr.Hand().Post = false
	if got := h.sale(at(2 * time.Second)); got != 0 {
		t.Fatalf("post %d, want none", got)
	}
}

// TestSpecSaleDearBeforeFoundOnly: a found-only material comes after the others however much
// over the merchant's price it sells, since a buy store takes it besides.
func TestSpecSaleDearBeforeFoundOnly(t *testing.T) {
	stack := func(obj, id int32) botclient.Item {
		return botclient.Item{ObjectID: obj, TemplateID: id, Count: 5, SubCategory: 5}
	}
	reg := twoTowns()
	r := catRig(t, datapack.DropKindDrop, []int32{chainY}, []int32{chainY, chainZ}, stack(401, chainY), stack(403, thread))
	r.cfg.Market = reg
	r.tm.Prices()[chainY], r.tm.Prices()[thread] = 1000, 10
	r.publishAt(workshopListing(visitShop, 0), 0)
	shopWants(reg, chainY, 1000, thread, 10)
	var items []int32
	for _, o := range r.m.saleOffers(0, t0) {
		items = append(items, o.item)
	}
	if want := []int32{thread, chainY}; !slices.Equal(items, want) {
		t.Fatalf("offers %v, want %v", items, want)
	}
}

// TestSaleVisitEquippedCopy: a sold spare of a piece the bot also wears leaves none to post,
// though the bag still shows the spare and the worn one is carried.
func TestSaleVisitEquippedCopy(t *testing.T) {
	h, reg := saleVisit(t)
	reg.SetDemand(selfID, nil)
	shopWants(reg, visitDear, 600)
	h.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 0x30000e14, TemplateID: visitDear, Count: 1, Equipped: true}}}}, t0)
	if got := h.sale(at(time.Second)); got != visitDear {
		t.Fatalf("first post %d, want the spare", got)
	}
	h.m.ItemSaleOver(visitDear, true)
	if got := h.sale(at(2 * time.Second)); got != 0 {
		t.Fatalf("post %d, want none", got)
	}
}
