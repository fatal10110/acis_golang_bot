package botclient

import (
	"log/slog"
	"testing"
	"time"
)

// The workshop's wait for the traded scroll to reach its bag (#1570): the trade's end comes
// before the InventoryUpdate that carries the scroll, so a bag without it ends the wait only
// once the scroll was seen there, or at the bound.

// TestScrollGone plays scrollGone over a bag that changes with the time since the trade.
func TestScrollGone(t *testing.T) {
	const tmpl = int32(5500)
	one, two := lootStack(0x30001, tmpl, 1), lootStack(0x30002, tmpl, 1)
	bound := handoverScrollWait
	type step struct {
		at   time.Duration
		bag  []Item
		gone bool
	}
	tests := []struct {
		name  string
		held  int32 // the scrolls the bag held when the trade ended
		steps []step
	}{
		{name: "not there yet, then there, then used", steps: []step{
			{at: 100 * time.Millisecond},
			{at: 500 * time.Millisecond, bag: []Item{one}},
			{at: time.Second, gone: true},
		}},
		{name: "never there: gone at the bound", steps: []step{
			{at: bound - time.Millisecond},
			{at: bound, gone: true},
		}},
		{name: "one held before: the arrival, then its use", held: 1, steps: []step{
			{at: 100 * time.Millisecond, bag: []Item{one}},
			{at: 500 * time.Millisecond, bag: []Item{one, two}},
			{at: time.Second, bag: []Item{one}, gone: true},
		}},
		{name: "one held before, nothing arrives: not gone", held: 1, steps: []step{
			{at: 10 * bound, bag: []Item{one}},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &Brain{world: &World{}}
			b.world.Inventory.Items = map[int32]Item{}
			b.hand = handoverRun{claim: 1, scroll: tmpl, traded: true, tradedAt: at(0), held: tt.held}
			for _, s := range tt.steps {
				clear(b.world.Inventory.Items)
				for _, it := range s.bag {
					b.world.Inventory.Items[it.ObjectID] = it
				}
				if got := b.scrollGone(at(s.at)); got != s.gone {
					t.Fatalf("at +%v gone %v, want %v", s.at, got, s.gone)
				}
			}
		})
	}
}

// TestHandoverClaimForgetsTheScroll: the claim's trade time, baseline and sighting go with the
// rest of it when it is forgotten, and a new claim starts without them.
func TestHandoverClaimForgetsTheScroll(t *testing.T) {
	b := &Brain{world: &World{}}
	b.cfg.log = slog.New(slog.DiscardHandler)
	h := &b.hand
	dirty := func() { h.tradedAt, h.held, h.seen = at(0), 3, true }
	dirty()
	b.forgetClaim()
	if !h.tradedAt.IsZero() || h.held != 0 || h.seen {
		t.Fatalf("claim %+v after forgetClaim, want the scroll's state forgotten", *h)
	}
	dirty() // left over with no claim: the next claim must not inherit it
	b.claimed(MarketHandover{id: 1, customer: 2, item: 9, price: 5})
	if !h.tradedAt.IsZero() || h.held != 0 || h.seen {
		t.Fatalf("claim %+v, want the new claim without the scroll's state", *h)
	}
}
