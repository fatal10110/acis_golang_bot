package botclient

import (
	"testing"
	"time"
)

// TestShotFactorMarket (#879): a sell store the market board lists with
// D-grade soulshots within the bot's price cap backs a D-grade weapon, so
// it beats the no-grade one wielded with its shots; with no such listing,
// one over the cap, or one gone, the no-grade weapon stays.
func TestShotFactorMarket(t *testing.T) {
	const seller int32 = 7001
	tests := []struct {
		name string
		rows []marketSellRow
		gone bool
		want bool
	}{
		{name: "no listing"},
		{name: "a store lists Soulshot D", rows: []marketSellRow{{item: dSoulshot, count: 156, price: 12}}, want: true},
		{name: "a store lists Soulshot D over the cap", rows: []marketSellRow{{item: dSoulshot, count: 156, price: 16}}},
		{name: "a store lists Spiritshot D only", rows: []marketSellRow{{item: dSpiritshot, count: 100, price: 21}}},
		{name: "a store lists none left", rows: []marketSellRow{{item: dSoulshot, count: 0, price: 12}}},
		{name: "the listing gone past ListingTTL", rows: []marketSellRow{{item: dSoulshot, count: 156, price: 12}}, gone: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newShotBrain(t, classHumanFight, false, wielded(1, ngSword), shotStack(10, soulshotNoGrade, 500))
			b.cfg.Travel.prices = map[int32]int32{dSoulshot: 10, dSpiritshot: 18}
			b.persona.Market.MaxOverReference, b.persona.Market.ListingTTL = 150, 30*time.Minute
			r := NewStoreRegistry([]Point{{}}, nil, 5, 150)
			b.cfg.Market = r
			if tt.rows != nil {
				claim, ok := r.claim(Point{}, false)
				if !ok || !r.publish(claim, marketListing{kind: storeSell, owner: seller, name: "workshop", sell: tt.rows}, t0) {
					t.Fatal("publish the sell listing")
				}
				b.readBoard(at(time.Second))
				if tt.gone {
					r.leave(seller)
					b.readBoard(at(2 * time.Second))
					b.listingsTick(at(2*time.Second + 31*time.Minute))
				}
			}
			w := b.worn()
			if got := b.beats(dSword, &w); got != tt.want {
				t.Errorf("beats(D sword) = %v, want %v (market prices %v)", got, tt.want, b.listings.prices)
			}
		})
	}
}
