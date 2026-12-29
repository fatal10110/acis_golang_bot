package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of a sale its seller ends (#1658, docs/new-brain/market.md "A sale its seller ends"), on
// the new brain: the present brain leaves the entry to its claim's end and asks a claimer wherever it
// stands, and a spec says so where the brains differ (onNewBrain).
func init() {
	registerSpecs(TestSpecHandoverReleaseSellerGone, TestSpecHandoverReleaseClaimerInRange)
}

// releaseBot is a seller whose scroll sale's workshop claimed it and stands ready at saleAt, in sight.
func releaseBot(t *testing.T, at botclient.Point) (*logged, *botclient.StoreRegistry) {
	t.Helper()
	l, board := scrollSalesBot(t, nil, botclient.ProjectBoardWorkshop(scrollSaleWorkshop, botclient.SaleRecipeLvl))
	if !board.StandReady(selfID, scrollSaleWorkshop, saleAt, l.now) {
		t.Fatal("the workshop could not claim the sale")
	}
	l.feed(botclient.CharInfo{ObjectID: scrollSaleWorkshop, Name: "workshop", Pos: at, RunSpeed: 100, Running: true})
	return l, board
}

// Features: trade, market, supplytrip, project.
//
// A seller that dies, or stands out of every board town, takes its claimed sale off the board, so its
// claimer goes on at once; the present brain leaves it there.
func TestSpecHandoverReleaseSellerGone(t *testing.T) {
	tests := []struct {
		name  string
		event botclient.Event
	}{
		{"dies", botclient.Die{ObjectID: selfID}},
		{"leaves town", botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: saleAt.X + 50000, Y: saleAt.Y, Z: saleAt.Z}, Fast: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, board := releaseBot(t, saleAt)
			l.want(time.Minute, handRule, botwire.ClientTradeRequest{ObjectID: scrollSaleWorkshop})
			if st := board.HandoverStates(l.now); len(st) != 1 || st[0] != "ready" {
				t.Fatalf("board %v, want the claim ready", st)
			}
			l.feed(tt.event)
			l.framesFor(30 * time.Second)
			st := board.HandoverStates(l.now)
			if !onNewBrain(t) {
				if len(st) != 1 || st[0] != "ready" {
					t.Fatalf("board %v, want the present brain's entry left", st)
				}
				return
			}
			for _, s := range st {
				if s != "posted" {
					t.Fatalf("board %v, want the claimed sale off it", st)
				}
			}
		})
	}
}

// Features: trade, market, supplytrip, project.
//
// A claimer still on its way gets no request, however near it is as it passes: the seller follows it,
// and asks once it stands within reach. The present brain asks it on the way.
func TestSpecHandoverReleaseClaimerInRange(t *testing.T) {
	l, board := scrollSalesBot(t, nil, botclient.ProjectBoardWorkshop(scrollSaleWorkshop, botclient.SaleRecipeLvl))
	req := botwire.ClientTradeRequest{ObjectID: scrollSaleWorkshop}
	l.feed(botclient.CharInfo{ObjectID: scrollSaleWorkshop, Name: "workshop", Pos: saleAt, RunSpeed: 20, Running: true})
	l.feed(botclient.MoveToLocation{ObjectID: scrollSaleWorkshop, Origin: saleAt, Dest: botclient.Point{X: saleAt.X + 4000, Y: saleAt.Y, Z: saleAt.Z}})
	if !board.StandReady(selfID, scrollSaleWorkshop, saleAt, l.now) {
		t.Fatal("the workshop could not claim the sale")
	}
	if fs := l.framesFor(2 * time.Second); slices.Contains(fs, botwire.ClientPacket(req)) == onNewBrain(t) {
		t.Fatalf("frames %v to a claimer on its way, want a request from the present brain alone", fs)
	}
	if !onNewBrain(t) {
		return
	}
	l.feed(botclient.TeleportToLocation{ObjectID: scrollSaleWorkshop, Pos: saleAt, Fast: true})
	l.want(time.Minute, handRule, req)
}
