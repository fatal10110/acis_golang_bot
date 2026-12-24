package project

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// TestQueueAnchorAndRetry is the request's anchor, where the bot stands: a keeper out of reach of it
// ends the request, and the failed request holds the next one a gap off, the due open kept.
func TestQueueAnchorAndRetry(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
	r.keeperInSight()
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 20000}, Fast: true}, t0)
	r.pj.Arrived()
	r.pj.Queue(at(time.Hour))
	if r.wh.Running() {
		t.Fatal("a keeper 19900 away is under way from an anchor that Reach 8000 does not cover")
	}
	if r.pj.due {
		t.Fatal("the due open is kept past a request that started")
	}
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{}, Fast: true}, t0)
	r.pj.Arrived()
	r.pj.Queue(at(time.Hour + 10*time.Second))
	if r.wh.Running() || !r.pj.due {
		t.Fatalf("running %v due %v, want the failed request's gap to hold the next and keep the open", r.wh.Running(), r.pj.due)
	}
	r.pj.Queue(at(time.Hour + 2*time.Minute))
	if !r.wh.Running() || r.wh.From() != warehouse.SourceProject || r.pj.due {
		t.Fatalf("running %v from %v due %v, want the project's request after the gap", r.wh.Running(), r.wh.From(), r.pj.due)
	}
}

// TestWorkableOrderable is a complete project that goes to a workshop only a seen one lists: no board
// town to hand the scroll over in.
func TestWorkableOrderable(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), stack(10, matA, 1), stack(11, matB, 1), stack(12, gem, 1))
	r.keeperInSight()
	r.know(stored(900, scProd, 1), stored(901, gem, 1))
	r.w.Apply(botclient.CharInfo{ObjectID: 0x7002, Name: "crafter", Pos: Point{X: 50}, StoreType: botclient.StoreTypeManufacture}, t0)
	r.mk.Order(botclient.RecipeShopSellList{CrafterID: 0x7002, MaxMP: 500, Offered: []botclient.WorkshopOffer{{RecipeID: rProd, Cost: 10}, {RecipeID: rMid, Cost: 10}}}, at(time.Second))
	if !r.pj.Complete() || !r.pj.workable(at(time.Minute)) {
		t.Fatalf("complete %v workable %v, want a project a seen workshop covers", r.pj.Complete(), r.pj.workable(at(time.Minute)))
	}
}
