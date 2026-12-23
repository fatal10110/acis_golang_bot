package botclient

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestShopListAccessors holds the accessors of a buylist to the fields
// indexShops fills, read through the value of TravelMap.Shops, and the crystal
// count of TravelMap.Crystals.
func TestShopListAccessors(t *testing.T) {
	products := []datapack.Product{{ItemID: 736, Price: 400}, {ItemID: 1060, Price: 100}}
	shops, cheapest := indexShops([]datapack.BuyList{{ID: 14, NPCID: 30004, Products: products}})
	m := &TravelMap{shops: shops, cheapest: cheapest, crystals: map[int32]crystalYield{7: {grade: 1, crystal: 1458, count: 40}}}
	lists := m.Shops()[30004]
	if len(lists) != 1 {
		t.Fatalf("lists of 30004 = %d, want 1", len(lists))
	}
	l := lists[0]
	if l.ID() != 14 || !slices.Equal(l.Products(), products) {
		t.Errorf("ID %d, Products %v", l.ID(), l.Products())
	}
	for _, tt := range []struct {
		item  int32
		price int32
		ok    bool
	}{{736, 400, true}, {1060, 100, true}, {5, 0, false}} {
		if price, ok := l.Sells(tt.item); price != tt.price || ok != tt.ok {
			t.Errorf("Sells(%d) = %d, %v, want %d, %v", tt.item, price, ok, tt.price, tt.ok)
		}
	}
	if got := m.Crystals()[7].Count(); got != 40 {
		t.Errorf("Count = %d, want 40", got)
	}
	if got := m.Crystals()[8].Count(); got != 0 {
		t.Errorf("Count of an absent template = %d, want 0", got)
	}
}
