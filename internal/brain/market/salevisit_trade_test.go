package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The visit's sales as the trade runs them: its rule "handover" posts, and its ends of a sale
// reach the market (#1667).

// saleRule is saleVisit with the trade's sale hooks wired, its first sale, the customer's piece,
// expired and its second, the workshop's dear material, posted by the rule in one decision.
func saleRule(t *testing.T) (*tradeRig, *botclient.StoreRegistry, time.Time) {
	t.Helper()
	h, reg := saleVisit(t)
	// The request's approach walks: the trade over the market rig's walker.
	h.tr = trade.New(trade.Deps{World: h.w, Persona: h.p, Cfg: h.cfg, Recorder: h.m.d.Recorder, Shop: h.shop, Walker: walk.New(h.w, &fakeClock{now: t0}, nil, h.metrics, splitNav(t), walk.Hooks{})})
	h.m.d.Trade = h.tr
	h.tr.Arrived()
	hk := h.tr.Hooks()
	hk.PostItemSale, hk.ItemSaleOver, hk.ItemSaleStands = h.m.PostItemSale, h.m.ItemSaleOver, h.m.ItemSaleStands
	start := at(time.Second)
	if _, ok := h.tr.HandoverRule(start); !ok || h.tr.Hand().Sale != visitGear {
		t.Fatalf("first decision: held %v, sale %d", ok, h.tr.Hand().Sale)
	}
	// The same decision holds the turn: a rule below could start the way back otherwise.
	now := start.Add(botclient.HandoverPostTTL)
	if _, ok := h.tr.HandoverRule(now); !ok || h.tr.Hand().Sale != visitDear {
		t.Fatalf("decision at the expiry: held %v, sale %d", ok, h.tr.Hand().Sale)
	}
	return h, reg, now
}

// ready has the fixture workshop claim the posted sale and stand ready beside the holder.
func (s *tradeRig) ready(reg *botclient.StoreRegistry, now time.Time) {
	s.t.Helper()
	id := s.tr.Hand().ID
	if !reg.ClaimHandover(id, visitShop, 0, now) || !reg.ReadyHandover(id, visitShop, botclient.Point{}, now) {
		s.t.Fatal("the workshop could not claim the sale")
	}
	s.w.Apply(botclient.CharInfo{ObjectID: visitShop, Name: "shop", Pos: botclient.Point{}, RunSpeed: 100, Running: true}, now)
}

// TestSaleVisitTradeEnds: a sold sale is followed by the next post; a refused one, or one of a
// bot that died, ends the visit's sales.
func TestSaleVisitTradeEnds(t *testing.T) {
	tests := []struct {
		name string
		end  func(h *tradeRig, now time.Time)
		next int32
	}{
		{"sold", func(h *tradeRig, now time.Time) {
			h.w.Apply(botclient.TradeStart{PartnerID: visitShop}, now)
			h.tr.Done(botclient.SendTradeDone{Success: true}, now)
			h.w.Apply(botclient.SendTradeDone{Success: true}, now)
		}, visitCheap},
		{"unsettled", func(h *tradeRig, now time.Time) {
			h.w.Apply(botclient.TradeStart{PartnerID: visitShop}, now)
			h.tr.Done(botclient.SendTradeDone{}, now)
			h.w.Apply(botclient.SendTradeDone{}, now)
		}, 0},
		{"died", func(h *tradeRig, now time.Time) {
			h.w.Apply(botclient.Die{ObjectID: h.w.Self.ObjectID}, now)
			h.tr.HandoverTick(now)
			h.w.Apply(botclient.Revive{ObjectID: h.w.Self.ObjectID}, now)
		}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, reg, now := saleRule(t)
			h.ready(reg, now)
			a, ok := h.tr.HandoverRule(now)
			if !ok || a.Kind() != botclient.ActTradeRequest {
				t.Fatalf("%v %v, want the trade request; gave up %v, hand %+v", a.Kind(), ok, h.gaveUp(), h.tr.Hand())
			}
			h.tr.Sent(a, now)
			tt.end(h, now)
			// The decision that reads the dropped entry, and the one after.
			h.tr.HandoverRule(now.Add(time.Second))
			h.tr.HandoverRule(now.Add(2 * time.Second))
			var got int32
			if h.tr.Hand().ID != 0 {
				got = h.tr.Hand().Sale
			}
			if got != tt.next {
				t.Fatalf("sale %d after it, want %d", got, tt.next)
			}
		})
	}
}

// TestSaleClaimedPostStands: a claimed sale whose want goes is the claimer's to end: the holder
// holds it.
func TestSaleClaimedPostStands(t *testing.T) {
	h, reg, now := saleRule(t)
	id := h.tr.Hand().ID
	if !reg.ClaimHandover(id, visitShop, 0, now) {
		t.Fatal("the workshop could not claim the sale")
	}
	reg.SetWants(visitShop, nil)
	if _, ok := h.tr.HandoverRule(now.Add(time.Second)); !ok || h.tr.Hand().ID != id {
		t.Fatalf("held %v, hand %+v, want the claimed post %d", ok, h.tr.Hand(), id)
	}
}
