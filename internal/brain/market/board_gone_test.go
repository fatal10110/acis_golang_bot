package market

import (
	"testing"
	"time"
)

// TestBoardListingGone ends a board listing the board drops: its owner's listing leaves
// the cache on the next read of the board, its price held for ListingTTL and gone after
// it, and the TTL alone never ends a board listing (the present TestBoardListingsCache).
func TestBoardListingGone(t *testing.T) {
	r := newRig(t, nil, adena(10000))
	r.publish(600, false, sellListing(seller, sellRow(greater, 5, 450)))
	r.m.Board(t0)
	if l, ok := r.m.book.byOwner[seller]; !ok || !l.board || r.m.Price(greater) != 450 {
		t.Fatalf("listings %+v, price %d: want the board's", r.m.book.byOwner, r.m.Price(greater))
	}
	ttl := r.p.Market.ListingTTL
	r.m.ListingsTick(at(ttl + time.Second))
	if _, ok := r.m.book.byOwner[seller]; !ok {
		t.Fatal("a board listing ended on the TTL")
	}
	r.cfg.Market.Leave(seller)
	gone := at(ttl + 2*time.Second)
	r.m.Board(gone)
	if _, ok := r.m.book.byOwner[seller]; ok {
		t.Fatal("a board listing kept after the board dropped it")
	}
	if got := r.m.Price(greater); got != 450 {
		t.Fatalf("Price = %d after the listing went, want 450 held", got)
	}
	r.m.ListingsTick(gone.Add(ttl - time.Second))
	if got := r.m.Price(greater); got != 450 {
		t.Fatalf("Price = %d within the hold, want 450", got)
	}
	r.m.ListingsTick(gone.Add(ttl))
	if got := r.m.Price(greater); got != 0 {
		t.Fatalf("Price = %d after the hold, want none", got)
	}
}
