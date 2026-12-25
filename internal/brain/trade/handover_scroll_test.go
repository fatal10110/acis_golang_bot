package trade

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The workshop's wait for the traded scroll to reach its bag (#1570): the trade's end comes
// before the InventoryUpdate that carries the scroll, so a bag without it ends the wait only
// once the scroll was seen there, or at the bound.

// TestHandoverHoldsScrollArrival plays the hold after the trade over a bag that changes with the
// time since the trade: the scroll not there yet, there, used.
func TestHandoverHoldsScrollArrival(t *testing.T) {
	one := botclient.Item{ObjectID: 0x30001, TemplateID: scrollID, Count: 1, Category: 4, SubCategory: 5}
	two := botclient.Item{ObjectID: 0x30002, TemplateID: scrollID, Count: 1, Category: 4, SubCategory: 5}
	bound := botclient.HandoverScrollWait
	type step struct {
		at   time.Duration
		bag  []botclient.Item
		hold bool
	}
	tests := []struct {
		name  string
		held  int32 // the scrolls the bag held when the trade ended
		steps []step
	}{
		{name: "not there yet, then there, then used", steps: []step{
			{at: 100 * time.Millisecond, hold: true},
			{at: 500 * time.Millisecond, bag: []botclient.Item{one}, hold: true},
			{at: time.Second, hold: false},
		}},
		{name: "never there: held to the bound", steps: []step{
			{at: bound - time.Millisecond, hold: true},
			{at: bound, hold: false},
		}},
		{name: "one held before: the arrival, then its use", held: 1, steps: []step{
			{at: 100 * time.Millisecond, bag: []botclient.Item{one}, hold: true},
			{at: 500 * time.Millisecond, bag: []botclient.Item{one, two}, hold: true},
			{at: time.Second, bag: []botclient.Item{one}, hold: false},
		}},
		{name: "one held before, nothing arrives: held as before", held: 1, steps: []step{
			{at: 10 * bound, bag: []botclient.Item{one}, hold: true},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := workshop(t, potions())
			reg.PostHandover(otherID, recipeID, 0, []int32{selfID}, 0, t0)
			if !r.tr.HandoverHolds(t0) {
				t.Fatal("the claim is not held")
			}
			h := r.tr.Hand()
			h.Traded, h.TradedAt, h.Held = true, t0, tt.held
			for _, s := range tt.steps {
				r.world.Apply(botclient.ItemList{Items: append([]botclient.Item{potions()}, s.bag...)}, t0)
				if got := r.tr.HandoverHolds(t0.Add(s.at)); got != s.hold {
					t.Fatalf("at +%v holds %v, want %v", s.at, got, s.hold)
				}
			}
		})
	}
}

// TestHandoverClaimForgetsTheScroll: the claim's trade time, baseline and sighting go with the
// rest of it when it is forgotten, and a new claim starts without them.
func TestHandoverClaimForgetsTheScroll(t *testing.T) {
	r, reg := workshop(t, potions())
	reg.PostHandover(otherID, recipeID, 0, []int32{selfID}, 0, t0)
	h := r.tr.Hand()
	dirty := func() { h.TradedAt, h.Held, h.Seen = t0, 3, true }
	dirty() // left over with no claim: the claim made now must not inherit it
	if !r.tr.HandoverHolds(t0) || h.Claim == 0 {
		t.Fatalf("claim %+v, want a claim held", *h)
	}
	if !h.TradedAt.IsZero() || h.Held != 0 || h.Seen {
		t.Fatalf("claim %+v, want the new claim without the scroll's state", *h)
	}
	dirty()
	r.tr.forgetClaim()
	if !h.TradedAt.IsZero() || h.Held != 0 || h.Seen {
		t.Fatalf("claim %+v after forgetClaim, want the scroll's state forgotten", *h)
	}
}
