package botmetrics

import (
	"encoding/json"
	"maps"
	"testing"
	"time"
)

// TestRegistryMarket checks the crafter market counters (docs/crafter-market.md
// section 9): safe on a nil Bot, every label present from the first
// snapshot on, summed over the bots, an unknown label counting nothing, and
// their JSON names.
func TestRegistryMarket(t *testing.T) {
	var none *Bot
	none.MarketStoreSession(StoreKindSell)
	none.MarketOrder(OrderMade)
	none.MarketStoreSell()
	none.MarketPeek()

	r := NewRegistry()
	wantSessions := map[string]uint64{"sell": 0, "buy": 0, "manufacture": 0}
	wantOrders := map[string]uint64{"made": 0, "failed": 0, "missing": 0, "no_adena": 0, "no_mp": 0, "silent": 0}
	last := r.Last()
	if !maps.Equal(last.MarketStoreSessions, wantSessions) || !maps.Equal(last.MarketOrders, wantOrders) || last.MarketStoreSells != 0 || last.MarketPeeks != 0 {
		t.Errorf("empty snapshot holds sessions %v, orders %v, sells %d, peeks %d", last.MarketStoreSessions, last.MarketOrders, last.MarketStoreSells, last.MarketPeeks)
	}

	a, b := r.NewBot(), r.NewBot()
	a.MarketStoreSession(StoreKindSell)
	b.MarketStoreSession(StoreKindSell)
	a.MarketStoreSession(StoreKindBuy)
	b.MarketStoreSession(StoreKindManufacture)
	b.MarketStoreSession("duel") // another set's label
	b.MarketStoreSession("")
	a.MarketOrder(OrderMade)
	b.MarketOrder(OrderMade)
	a.MarketOrder(OrderFailed)
	b.MarketOrder(OrderMissing)
	a.MarketOrder(OrderNoAdena)
	b.MarketOrder(OrderNoMP)
	a.MarketOrder(OrderSilent)
	b.MarketOrder("cast") // another set's label
	a.MarketStoreSell()
	b.MarketStoreSell()
	b.MarketStoreSell()
	a.MarketPeek()
	b.MarketPeek()
	s := r.Collect(time.Unix(0, 0))

	wantSessions = map[string]uint64{"sell": 2, "buy": 1, "manufacture": 1}
	wantOrders = map[string]uint64{"made": 2, "failed": 1, "missing": 1, "no_adena": 1, "no_mp": 1, "silent": 1}
	if !maps.Equal(s.MarketStoreSessions, wantSessions) {
		t.Errorf("sessions %v, want %v", s.MarketStoreSessions, wantSessions)
	}
	if !maps.Equal(s.MarketOrders, wantOrders) {
		t.Errorf("orders %v, want %v", s.MarketOrders, wantOrders)
	}
	if s.MarketStoreSells != 3 || s.MarketPeeks != 2 {
		t.Errorf("sells %d, peeks %d, want 3 and 2", s.MarketStoreSells, s.MarketPeeks)
	}

	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"market_store_sessions_total", "market_orders_total", "market_store_sells_total", "market_peeks_total"} {
		if _, ok := fields[name]; !ok {
			t.Errorf("snapshot JSON lacks %s", name)
		}
	}
}
