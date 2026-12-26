package project

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestPostScrollSaleIntermediate: the scroll of an ungraded intermediate (its product has no
// crystal grade, no weapon or armor) is no sale scroll until a workshop wants it on the board; once
// the market's demand tick has seen the want, the carried scroll is posted for sale to that
// workshop at the want's price (#1580).
func TestPostScrollSaleIntermediate(t *testing.T) {
	dp := datapackOf()
	delete(dp.Grades, mid)
	r := newRigDP(t, dp, nil, nil, adena(5000), scrollOf(10, scMid))
	delete(r.tm.Equipment(), mid)
	r.workshop(shopA, 100, 1, rShirt)
	r.armPost()
	if got := r.pj.saleScrolls(); len(got) != 0 {
		t.Fatalf("saleScrolls %v before any want", got)
	}
	r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
	r.mk.DemandTick(at(time.Second))
	if got := r.pj.saleScrolls(); len(got) != 1 || got[0] != scMid {
		t.Fatalf("saleScrolls %v, want the intermediate's scroll %d", got, scMid)
	}
	if !r.pj.PostScrollSale(at(time.Minute)) {
		t.Fatal("the wanted intermediate's scroll is not posted")
	}
	if h := r.tr.Hand(); h.Sale != scMid || h.Price != 55000 {
		t.Fatalf("hand-over run sale %d price %d, want %d at 55000", h.Sale, h.Price, scMid)
	}
}
