package botclient

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestLedgerPublishStock (DH3): a rostered workshop publishes its craft
// stock, carried and in its private warehouse, once per demandGap and only
// when it changed; off the roster it takes it off the board.
func TestLedgerPublishStock(t *testing.T) {
	w := newWorkshopBrain(t, time.Hour, time.Hour, Item{ObjectID: 800, TemplateID: wsOre, Count: 5})
	r := NewStoreRegistry(nil, nil, 5, 150)
	w.cfg.Market = r
	self := w.world.Self.ObjectID
	w.wh.private.Contents = []WarehouseItem{{TemplateID: wsGem, Count: 3}, {TemplateID: 7777, Count: 9}}
	w.publishStock(t0, true)
	want := []stockCount{{item: wsOre, count: 5}, {item: wsGem, count: 3}}
	if got := r.board.stock[self]; !reflect.DeepEqual(got, want) {
		t.Fatalf("stock %+v, want %+v", got, want)
	}
	w.wh.private.Contents = []WarehouseItem{{TemplateID: wsGem, Count: 1}}
	w.publishStock(t0.Add(demandGap-time.Second), true)
	if got := r.board.stock[self]; !reflect.DeepEqual(got, want) {
		t.Fatalf("stock %+v republished before demandGap", got)
	}
	w.publishStock(t0.Add(demandGap), true)
	want = []stockCount{{item: wsOre, count: 5}, {item: wsGem, count: 1}}
	if got := r.board.stock[self]; !reflect.DeepEqual(got, want) {
		t.Fatalf("stock %+v after demandGap, want %+v", got, want)
	}
	w.publishStock(t0.Add(2*demandGap), false)
	if _, ok := r.board.stock[self]; ok || w.ws.stock != nil {
		t.Fatal("stock kept off the roster")
	}
}

// TestLedgerProjectPieces (DH3): an open project publishes the drop-only
// ingredients it still lacks, at the reference price bounded by the adena
// past its project floor.
func TestLedgerProjectPieces(t *testing.T) {
	b := newWorkshopBrain(t, 0, 0, adenaStack(20000), Item{ObjectID: 801, TemplateID: wsGem, Count: 4})
	b.cfg.Travel.prices[wsStone] = 50000
	s := &b.proj
	s.lacks = []datapack.Ingredient{{ItemID: wsGem, Count: 5}, {ItemID: wsStone, Count: 2}, {ItemID: wsOre, Count: 7}}
	s.carriedAt = map[int32]int32{wsGem: 1}
	if got := b.projectPieces(); got != nil {
		t.Fatalf("pieces %+v with no hunt set", got)
	}
	s.hunt = map[int32]bool{wsGem: true, wsStone: true}
	left := max(20000-b.floor(tierProject), 0)
	// 4 gems carried, 1 at the plan: 3 came, 2 left to find.
	want := []wantPiece{{item: wsGem, units: 2, price: min(20, left)}, {item: wsStone, units: 2, price: min(50000, left)}}
	if got := b.projectPieces(); !reflect.DeepEqual(got, want) {
		t.Fatalf("project pieces %+v, want %+v", got, want)
	}
}
