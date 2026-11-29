package botclient

import (
	"maps"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestMarketStoreSessionCounter: a store opening counts once under its
// kind when the server shows it open (market_store_sessions_total), a sell
// store of products as a sell store; an opening still listed counts none.
func TestMarketStoreSessionCounter(t *testing.T) {
	tests := []struct {
		name     string
		kind     storeKind
		products bool
		open     bool
		want     map[string]uint64
	}{
		{"sell", storeSell, false, true, map[string]uint64{"sell": 1}},
		{"sell of products", storeSell, true, true, map[string]uint64{"sell": 1}},
		{"buy", storeBuy, false, true, map[string]uint64{"buy": 1}},
		{"manufacture", storeManufacture, false, true, map[string]uint64{"manufacture": 1}},
		{"not shown open yet", storeBuy, false, false, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newManufactureBrain(t)
			reg := metered(b)
			st := &b.store
			st.kind, st.products, st.step = tc.kind, tc.products, storeListed
			st.waitUntil = at(time.Minute)
			if tc.open {
				b.world.Self.StoreType = storeKinds[tc.kind].open[0]
			}
			for _, d := range []time.Duration{time.Second, 2 * time.Second} {
				b.decide(at(d))
			}
			got := reg.Collect(at(time.Minute)).MarketStoreSessions
			want := map[string]uint64{"sell": 0, "buy": 0, "manufacture": 0}
			maps.Copy(want, tc.want)
			if !maps.Equal(got, want) {
				t.Fatalf("sessions %v, want %v", got, want)
			}
		})
	}
}

// TestMarketOrderCounter: each order's 0xda counts under its outcome
// (market_orders_total): made, failed, missing, no_adena, no_mp, and silent
// when no outcome message came.
func TestMarketOrderCounter(t *testing.T) {
	info := workshopInfo(chainLow, 300)
	tests := []struct {
		name   string
		events []Event
		want   string
	}{
		{"made", orderCrafted(chainLow, madeA, carriedX), botmetrics.OrderMade},
		{"failed", []Event{SystemMessage{ID: msgS1FailedToCreateS2ForS3Adena}, info}, botmetrics.OrderFailed},
		{"missing", []Event{SystemMessage{ID: msgMissingS2S1ToCreate}, info}, botmetrics.OrderMissing},
		{"no adena", []Event{SystemMessage{ID: msgNotEnoughAdena}, info}, botmetrics.OrderNoAdena},
		{"no MP", []Event{SystemMessage{ID: msgNotEnoughMP}, info}, botmetrics.OrderNoMP},
		{"silent", []Event{info}, botmetrics.OrderSilent},
		{"no 0xda yet", []Event{SystemMessage{ID: msgNotEnoughMP}}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newChainBrain(t, allChainFee, carriedX, carriedY, carriedZ)
			reg := metered(b)
			runTrainerSteps(t, b, workshopSteps(300, trainerStep{wantRule: "market", wantKind: actOrder, wantPayload: orderOf(chainLow)}))
			if err := b.handle(tc.events, at(3200*time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			want := map[string]uint64{"made": 0, "failed": 0, "missing": 0, "no_adena": 0, "no_mp": 0, "silent": 0}
			if tc.want != "" {
				want[tc.want] = 1
			}
			if got := reg.Collect(at(time.Minute)).MarketOrders; !maps.Equal(got, want) {
				t.Fatalf("orders %v, want %v", got, want)
			}
		})
	}
}

// TestMarketSellCounter: a sell store that closes counts one market store
// sell per listed row that sold units (market_store_sells_total), whether
// it listed loot or products, and none for a row nobody bought.
func TestMarketSellCounter(t *testing.T) {
	tests := []struct {
		name     string
		products bool
		// left are the units each of the two rows' objects still carries.
		left [2]int64
		want uint64
	}{
		{"both rows sold", false, [2]int64{0, 3}, 2},
		{"one row sold", false, [2]int64{5, 3}, 1},
		{"products", true, [2]int64{5, 2}, 1},
		{"nothing sold", false, [2]int64{5, 5}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newManufactureBrain(t)
			reg := metered(b)
			var items []Item
			var listed []listedRow
			for i, id := range []int32{wsSword, wsHelm} {
				obj := int32(8000 + i)
				if tc.left[i] > 0 {
					items = append(items, Item{ObjectID: obj, TemplateID: id, Count: int32(tc.left[i])})
				}
				listed = append(listed, listedRow{row: storeRow{Object: obj, Count: 5, Price: 100}, item: id, atList: 5})
			}
			b.world.Apply(ItemList{Items: append(items, adenaStack(1500))}, t0)
			st := &b.store
			st.kind, st.products, st.step, st.adenaAtOpen, st.listed = storeSell, tc.products, storeOpen, 1000, listed
			b.countSold()
			if got := reg.Collect(at(time.Minute)).MarketStoreSells; got != tc.want {
				t.Fatalf("sells %d, want %d", got, tc.want)
			}
			if tc.products && st.productsSold != 500 || !tc.products && st.sold != 500 {
				t.Fatalf("sold %d, products %d, want 500 in the store's own budget", st.sold, st.productsSold)
			}
		})
	}
}

// TestMarketPeekCounter: a peek visit that starts counts once
// (market_peeks_total), one still within PeekGap none.
func TestMarketPeekCounter(t *testing.T) {
	b := newPeekBrain(t, 1000000)
	reg := metered(b)
	b.world.Apply(sellStore(sellerObj, 600), t0)
	for _, d := range []time.Duration{time.Second, 2 * time.Second} {
		b.startPeek(at(d))
	}
	if got := reg.Collect(at(time.Minute)).MarketPeeks; got != 1 {
		t.Fatalf("peeks %d, want 1", got)
	}
}

// TestBuyCounted: a buy store that closes counts the units its listed rows
// took in, at most each row's count and at its price, once: a second count
// of the same session adds nothing.
func TestBuyCounted(t *testing.T) {
	b := newBuyBrain(t)
	st := &b.store
	st.kind, st.step = storeBuy, storeOpen
	st.buy.rows = []buyListed{
		{row: botwire.BuyListRow{TemplateID: wsGem, Count: 2, Price: 280}, atList: 1},
		{row: botwire.BuyListRow{TemplateID: wsOre, Count: 1, Price: 210}, atList: 1},
	}
	// Three gems came (two wanted), no ore.
	b.world.Apply(ItemList{Items: []Item{adenaStack(1000), {ObjectID: buyGem.ObjectID, TemplateID: wsGem, Count: 4}, buyOre}}, t0)
	b.countSold()
	b.countSold()
	if st.bought != 2 || st.spent != 560 {
		t.Fatalf("bought %d for %d, want 2 for 560", st.bought, st.spent)
	}
}
