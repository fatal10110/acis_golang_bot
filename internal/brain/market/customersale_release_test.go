package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestCustomerClaimerStandsReadyOnlyStill: a customer that claims a sale on its way holds the turn
// and stands ready once it stands (#1658).
func TestCustomerClaimerStandsReadyOnlyStill(t *testing.T) {
	h, c, reg := salePair(t)
	if !h.m.PostItemSale(at(time.Second)) {
		t.Fatal("the holder posted no sale")
	}
	c.w.Apply(botclient.MoveToLocation{ObjectID: selfID, Dest: botclient.Point{X: 200}}, at(time.Second))
	if a, ok := c.m.ItemBuy(at(time.Second)); !ok || a.Kind() != 0 || !c.tr.Hand().ReadyAt.IsZero() {
		t.Fatalf("walking: %v %v ready %v, want the turn held, not ready", a.Kind(), ok, c.tr.Hand().ReadyAt)
	}
	if v, _ := reg.Snapshot(0, at(time.Second)); v.Handovers()[0].State() != botclient.HandoverClaimed {
		t.Fatalf("board %v, want claimed", v.Handovers()[0].State())
	}
	if _, ok := c.m.ItemBuy(at(5 * time.Second)); !ok || !c.tr.Hand().ReadyAt.Equal(at(5*time.Second)) {
		t.Fatalf("standing: ready %v, want it now", c.tr.Hand().ReadyAt)
	}
}

// TestCustomerClaimWaitedOutLeavesTheBoard: a customer's claim waited out takes the sale off the
// board, so its holder waits no longer, in the customer's sight or not.
func TestCustomerClaimWaitedOutLeavesTheBoard(t *testing.T) {
	h, c, reg := salePair(t)
	if !h.m.PostItemSale(at(time.Second)) {
		t.Fatal("the holder posted no sale")
	}
	c.w.Apply(botclient.CharInfo{ObjectID: holder, Name: "holder", RunSpeed: 100, Running: true}, at(time.Second))
	c.m.ItemBuy(at(time.Second))
	if _, ok := c.m.ItemBuy(at(time.Second + botclient.HandoverWait)); ok {
		t.Fatal("the turn is held past HandoverWait")
	}
	if v, _ := reg.Snapshot(0, at(time.Second+botclient.HandoverWait)); len(v.Handovers()) != 0 {
		t.Fatalf("board %v, want the sale gone", v.Handovers())
	}
}
