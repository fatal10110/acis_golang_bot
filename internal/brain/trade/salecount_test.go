package trade

import (
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The count of a customer sale in the trade (#1595): the claimer takes one row of the count it
// claimed and pays for them all, the holder adds the count the board's entry carries for the price
// of them all.

// TestHandoverStepCountCrafter: a claimer of six units at 200 each pays 1200 in one adena row,
// confirms once one row of six is in and cancels any other count or a second row.
func TestHandoverStepCountCrafter(t *testing.T) {
	held := botclient.Item{ObjectID: adenaObj, TemplateID: adenaID, Count: 5000}
	row := func(n int32) TradeItem { return TradeItem{ObjectID: potionObj, TemplateID: potionID, Count: n} }
	tests := []struct {
		name string
		in   []TradeItem
		want botclient.ActionKind
	}{
		{name: "the six", in: []TradeItem{row(6)}, want: botclient.ActTradeConfirm},
		{name: "nothing yet", want: 0},
		{name: "one of the six", in: []TradeItem{row(1)}, want: botclient.ActTradeCancel},
		{name: "one more", in: []TradeItem{row(7)}, want: botclient.ActTradeCancel},
		{name: "a second add", in: []TradeItem{row(6), row(1)}, want: botclient.ActTradeCancel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, held)
			h := r.tr.Hand()
			h.Scroll, h.Pays, h.Units = potionID, 1200, 6
			r.open(t0, adenaRow(5000))
			r.tr.Sent(botclient.AddTradeItemAction(TradeItem{ObjectID: adenaObj, Count: 1200}), t0)
			r.world.Apply(botclient.TradeOwnAdd{Item: adenaRow(1200)}, t0)
			for _, it := range tt.in {
				r.world.Apply(botclient.TradeOtherAdd{Item: it}, t0)
			}
			if a := r.tr.handoverStep(true, t0); a.Kind() != tt.want {
				t.Errorf("got %v, want %v", a.Kind(), tt.want)
			}
		})
	}
}

// TestHandoverStepCountCustomer: a holder whose post of ten units at 200 was claimed for six waits
// for 1200 adena, adds the six, cancels when its stack holds fewer, and logs six sold and tells the
// market six.
func TestHandoverStepCountCustomer(t *testing.T) {
	stack := func(n int32) TradeItem { return TradeItem{ObjectID: potionObj, TemplateID: potionID, Count: n} }
	tests := []struct {
		name  string
		stack int32
		pays  int32
		want  botclient.ActionKind
	}{
		{name: "the price of the six", stack: 40, pays: 1200, want: botclient.ActTradeAdd},
		{name: "the price of one", stack: 40, pays: 200, want: botclient.ActTradeCancel},
		{name: "the price of five", stack: 40, pays: 1000, want: botclient.ActTradeCancel},
		{name: "a stack of five", stack: 5, pays: 1200, want: botclient.ActTradeCancel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, botclient.Item{ObjectID: potionObj, TemplateID: potionID, Count: tt.stack, SubCategory: 5})
			reg := board(r, 60)
			h := r.tr.Hand()
			h.ID = reg.PostItemSaleUnits(selfID, potionID, 0, []int32{buyer}, 200, 10, botclient.SaleRosterTTL, t0)
			h.Sale, h.Price, h.Sells, h.Offered = potionID, 200, true, 10
			if n, ok := reg.ClaimHandoverUnits(h.ID, buyer, 0, 6, t0); !ok || n != 6 {
				t.Fatalf("claim of %d (%v), want 6", n, ok)
			}
			reg.ReadyHandover(h.ID, buyer, Point{X: 60}, t0)
			h.Sent = t0
			r.open(t0, stack(tt.stack))
			r.world.Apply(botclient.TradeOtherAdd{Item: adenaRow(tt.pays)}, t0)
			a := r.tr.handoverStep(false, t0)
			if a.Kind() != tt.want {
				t.Fatalf("got %v, want %v", a.Kind(), tt.want)
			}
			if tt.want != botclient.ActTradeAdd {
				return
			}
			if string(a.Payload()) != string(botwire.EncodeAddTradeItem(potionObj, 6)) {
				t.Fatalf("the add is %x, want the six", a.Payload())
			}
			var sold int32
			r.tr.Hooks().ItemSaleOver = func(_, n int32) { sold = n }
			r.tr.Done(botclient.SendTradeDone{Success: true}, t0)
			if sold != 6 || !strings.Contains(r.logs.String(), `msg="demand: item sold"`) || !strings.Contains(r.logs.String(), "count=6") {
				t.Errorf("told %d sold, want 6: %s", sold, r.logs.String())
			}
		})
	}
}

// TestHandoverClaimUnits: a workshop's claim of a counted post hands the units it takes of it
// (Hooks.BuysUnits), bounded by the post's, and pays the price of them all; its end lets the
// count go.
func TestHandoverClaimUnits(t *testing.T) {
	for _, tt := range []struct{ takes, want int32 }{{takes: 6, want: 6}, {takes: 15, want: 10}} {
		r, reg := workshop(t, potions())
		r.tr.Hooks().BuysUnits = func(Handover) int32 { return tt.takes }
		reg.PostItemSaleUnits(otherID, potionID, 0, []int32{selfID}, 200, 10, botclient.SaleRosterTTL, t0)
		if !r.tr.handoverClaim(t0) {
			t.Fatal("no claim")
		}
		h := r.tr.Hand()
		if h.Units != tt.want || h.Pays != 200*tt.want {
			t.Errorf("takes %d of 10: claim of %d for %d, want %d", tt.takes, h.Units, h.Pays, tt.want)
		}
		r.tr.ForgetClaim()
		if h.Units != 0 {
			t.Errorf("a claim forgotten keeps %d units", h.Units)
		}
	}
}

// TestHandoverDoneUnits: the claimer's end of a counted sale tells the market the units bought.
func TestHandoverDoneUnits(t *testing.T) {
	r, reg := workshop(t, potions())
	r.tr.Hooks().BuysUnits = func(Handover) int32 { return 6 }
	var bought int32
	r.tr.Hooks().ItemBought = func(_, n int32, _ time.Time) { bought = n }
	id := reg.PostItemSaleUnits(otherID, potionID, 0, []int32{selfID}, 200, 10, botclient.SaleRosterTTL, t0)
	if !r.tr.handoverClaim(t0) {
		t.Fatal("no claim")
	}
	reg.ReadyHandover(id, selfID, Point{}, t0)
	r.world.Apply(botclient.TradeStart{PartnerID: otherID}, t0)
	r.tr.Done(botclient.SendTradeDone{Success: true}, t0)
	if bought != 6 {
		t.Errorf("told %d bought, want 6", bought)
	}
}
