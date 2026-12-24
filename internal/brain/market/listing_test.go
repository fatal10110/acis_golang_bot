package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestListing caches the rows of a read list at or under their price cap, the cheapest
// listing pricing a template, and holds the price of a template whose last listing is gone
// for ListingTTL.
func TestListing(t *testing.T) {
	r := newRig(t, nil, adena(10000), potions(50))
	ttl := r.p.Market.ListingTTL
	// The Greater potion's cap is 1.5 x 300; the Lesser's is the grocer's 103.
	r.m.Listing(listOf(seller, 0, greaterRow(1, 5, 450, 300), greaterRow(2, 5, 460, 300), lesserRow(3, 5, 104), lesserRow(4, 5, 90), greaterRow(5, 0, 400, 300)), t0)
	if got := r.m.Prices(); len(got) != 2 || got[greater] != 450 || got[lesser] != 90 || r.m.Price(greater) != 450 {
		t.Fatalf("Prices = %v, want the Greater at 450 and the Lesser at 90", got)
	}
	// A package store sells only whole: not cached.
	r.m.Listing(botclient.PrivateStoreListSell{OwnerID: buyer, Packaged: true, Items: []botclient.StoreItem{greaterRow(1, 5, 300, 300)}}, t0)
	if r.m.Price(greater) != 450 {
		t.Fatal("a package store priced the Greater")
	}
	// A cheaper listing prices it; a map held before never moves.
	before, _ := r.m.Listings()
	r.m.Listing(listOf(crafter, 0, greaterRow(1, 5, 400, 300)), at(time.Minute))
	if before[greater] != 450 || r.m.Price(greater) != 400 {
		t.Fatalf("held %v and now %v, want a rebuilt map: 450 held, 400 now", before[greater], r.m.Price(greater))
	}
	// The first owner's list is read again: it replaces the first.
	r.m.Listing(listOf(seller, 0, lesserRow(3, 5, 80)), at(time.Minute))
	if r.m.Price(lesser) != 80 || r.m.Price(greater) != 400 {
		t.Fatalf("prices %v, want the Lesser at 80 and the Greater still at 400", r.m.Prices())
	}
	// The crafter's listing was read at 1 minute and goes ListingTTL after it; the seller's
	// is newer by nothing: both go, the prices held for ListingTTL.
	r.m.ListingsTick(at(time.Minute + ttl))
	if r.m.Price(greater) != 400 || r.m.Price(lesser) != 80 {
		t.Fatalf("after the TTL: %v, want the held prices", r.m.Prices())
	}
	r.m.ListingsTick(at(time.Minute + 2*ttl))
	if r.m.Prices() != nil || len(r.m.book.faded) != 0 {
		t.Fatalf("after the hold: %v faded %v, want none", r.m.Prices(), r.m.book.faded)
	}
}

// TestListingOff caches nothing when store buying or the cache is off, or with no travel
// map: the market price of a bot that buys from no store is none.
func TestListingOff(t *testing.T) {
	for name, mod := range map[string]func(r *rig){
		"no store buying": func(r *rig) { r.p.Market.MaxOverReference = 0 },
		"no cache":        func(r *rig) { r.p.Market.ListingTTL = 0 },
		"no travel map":   func(r *rig) { r.cfg.Travel = nil },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, nil, adena(10000))
			mod(r)
			r.m.Listing(listOf(seller, 0, lesserRow(3, 5, 90)), t0)
			if r.m.Prices() != nil || len(r.m.book.byOwner) != 0 {
				t.Fatalf("Prices = %v, want none", r.m.Prices())
			}
		})
	}
}

// TestListingClosed ends the listing of an owner in sight whose store closed at once, and
// keeps that of one out of sight until the TTL.
func TestListingClosed(t *testing.T) {
	r := newRig(t, nil, adena(10000))
	r.m.Listing(listOf(seller, 0, lesserRow(3, 5, 90)), t0)
	r.m.Listing(listOf(crafter, 0, greaterRow(1, 5, 400, 300)), t0)
	r.store(seller, 600, botclient.StoreTypeSell)
	r.m.ListingsTick(at(time.Second))
	if len(r.m.book.byOwner) != 2 {
		t.Fatal("a store still open lost its listing")
	}
	r.store(seller, 600, 0)
	r.m.ListingsTick(at(2 * time.Second))
	if _, ok := r.m.book.byOwner[seller]; ok || len(r.m.book.byOwner) != 1 {
		t.Fatalf("listings %v, want the closed store's gone and the one out of sight kept", r.m.book.byOwner)
	}
	if r.m.Price(lesser) != 90 {
		t.Fatal("the price of a closed store's template was not held")
	}
}

// TestListingStoreOnly lists a wearable no merchant sells as a store-only piece.
func TestListingStoreOnly(t *testing.T) {
	r := newRig(t, nil, adena(10000))
	r.m.Listing(listOf(seller, 0, botclient.StoreItem{ObjectID: 1, TemplateID: legs, Count: 1, Price: 6000, ReferencePrice: 5000},
		botclient.StoreItem{ObjectID: 2, TemplateID: shirt, Count: 1, Price: 2000, ReferencePrice: 2430}), t0)
	prices, items := r.m.Listings()
	if !slices.Equal(items, []int32{legs}) || prices[legs] != 6000 || prices[shirt] != 2000 {
		t.Fatalf("Listings = %v %v, want the legs store-only at 6000 and the shirt priced", prices, items)
	}
}

// TestBoardListings takes the board's sell store listings into the cache without a click:
// the rows within their cap, held across a board that did not move, the bot's own store
// left out, and kept past the TTL (the board ends them).
func TestBoardListings(t *testing.T) {
	r := newRig(t, nil, adena(10000))
	r.publish(600, false, sellListing(seller, sellRow(greater, 5, 450), sellRow(greater, 5, 460), sellRow(lesser, 1, 90)))
	r.publish(1200, false, sellListing(selfID, sellRow(greater, 5, 100)))
	if v := r.m.Board(t0); len(v.Listings()) != 2 {
		t.Fatalf("Board = %d listings, want 2", len(v.Listings()))
	}
	if got := r.m.Prices(); len(got) != 2 || got[greater] != 450 || got[lesser] != 90 {
		t.Fatalf("Prices = %v, want the other store's rows within the cap only", got)
	}
	if !r.m.book.byOwner[seller].board {
		t.Fatal("a board listing is not marked")
	}
	r.m.ListingsTick(at(time.Hour))
	if r.m.Price(greater) != 450 {
		t.Fatal("the TTL ended a board listing")
	}
	if !r.m.storeOffers(greater, at(time.Hour)) || r.m.storeOffers(skinTpl, at(time.Hour)) {
		t.Fatal("storeOffers: want the listed Greater offered and the skin not")
	}
}

// TestWalkListed walks to a board sell store out of sight in the town the bot stands in,
// and gives the visit up when its listing is gone from the board or stands elsewhere.
func TestWalkListed(t *testing.T) {
	r := newRig(t, nil, adena(10000), potions(50))
	r.publish(600, false, sellListing(seller, sellRow(greater, 5, 400)))
	// With no navigation here the walk to the listing is unreachable: the visit started at
	// the board's place, and ends with that reason (the legs are the walker's tests').
	if _, ok := r.rule(at(time.Second)); ok || r.m.Active() {
		t.Fatalf("an unreachable listing: visit running %v, want it over", r.m.Active())
	}
	if got := r.gaveUp(); !slices.Equal(got, []string{"step=walk reason=unreachable"}) {
		t.Fatalf("give-ups %v, want the walk unreachable", got)
	}
	if !r.m.cooled.Held(seller, at(time.Second)) {
		t.Fatal("the seller is not cooling down")
	}
	// The listing stands elsewhere than the visit set out for: gone.
	r.m.begin(seller, Point{X: 1})
	if _, ok := r.rule(at(2 * time.Second)); ok || r.m.Active() {
		t.Fatal("a listing that moved: want the visit over")
	}
	if got := r.gaveUp(); len(got) == 0 || got[len(got)-1] != "step=walk reason=lost" {
		t.Fatalf("give-ups %v, want the walk lost", got)
	}
}
