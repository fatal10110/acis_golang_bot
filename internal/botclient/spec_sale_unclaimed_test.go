package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The spec of the wait of a customer sale only customers are named in (#1671, docs/new-brain/market.md "A
// sale only customers are named in"), on the new brain: the present brain waits the whole window, and the
// spec says so (onNewBrain).
func init() {
	registerSpecs(TestSpecSaleUnclaimedCustomerWait)
}

// Features: market, supplytrip, trade.
//
// A piece only a customer pays for is posted at the visit's arrival and, claimed by nobody, waits ten
// minutes and no longer: the post goes off the board and the bot's hold of the town with it.
func TestSpecSaleUnclaimedCustomerWait(t *testing.T) {
	l, market := saleRoundsBot(t, func(m *botclient.StoreRegistry) {
		botclient.BoardNoWants(m, saleBuyer)
		m.DemandPays(saleRoundsCustomer, saleRoundsGear, 100000)
	}, itemGained(0x30000032, saleRoundsGear, 1))
	if got := salesPosted(l); !slices.Equal(got, []int32{saleRoundsGear}) {
		t.Fatalf("posts %v, want the piece", got)
	}
	l.framesFor(9 * time.Minute)
	if st := market.HandoverStates(l.now); !slices.Equal(st, []string{"posted"}) {
		t.Fatalf("board %v after nine minutes, want the post", st)
	}
	l.framesFor(90 * time.Second)
	want, gone := []string{}, []string{"itemsale/timeout"}
	if !onNewBrain(t) {
		want, gone = []string{"posted"}, nil
	}
	if st := market.HandoverStates(l.now); !slices.Equal(st, want) {
		t.Fatalf("board %v past ten minutes, want %v", st, want)
	}
	var gaveUp []string
	for _, r := range l.records("errand: gave up") {
		if r["errand"] == "itemsale" {
			gaveUp = append(gaveUp, r["errand"].(string)+"/"+r["reason"].(string))
		}
	}
	if !slices.Equal(gaveUp, gone) {
		t.Fatalf("give-ups %v, want %v", gaveUp, gone)
	}
}
