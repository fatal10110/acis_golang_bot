package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestProductPrice: a product lists at the markup of its reference price,
// under the price of a spawned merchant selling it, never under the price
// of a list whose NPC has no spawn: the Sales Cat (31075), the only one
// selling Crystal D and C, never spawns (#908).
func TestProductPrice(t *testing.T) {
	shops, cheapest := indexShops([]datapack.BuyList{
		{ID: 5720, NPCID: 31075, Products: []datapack.Product{{ItemID: crystalD, Price: 100}, {ItemID: crystalC, Price: 300}}},
		{ID: 1, NPCID: 30001, Products: []datapack.Product{{ItemID: wsHelm, Price: 2500}, {ItemID: wsSwordScroll, Price: 1}}},
	})
	spawns := map[int32][]Point{30001: {{X: 5000}}}
	tests := []struct {
		name   string
		t      int32
		markup int
		want   int32
	}{
		{name: "Crystal D at markup 100", t: crystalD, markup: 100, want: 650},
		{name: "Crystal D at markup 120", t: crystalD, markup: 120, want: 780},
		{name: "Crystal D at markup 90", t: crystalD, markup: 90, want: 585},
		{name: "Crystal C at markup 110", t: crystalC, markup: 110, want: 3300},
		{name: "a spawned merchant's helm, under its price", t: wsHelm, markup: 120, want: 2499},
		{name: "a spawned merchant's helm, below its price", t: wsHelm, markup: 90, want: 1980},
		{name: "a spawned merchant's price leaving no room", t: wsSwordScroll, markup: 100, want: 0},
		{name: "no reference price", t: wsOre, markup: 120, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newProductBrain(t)
			m := b.cfg.Travel
			m.shops, m.cheapest, m.spawns, m.spawnedSold = shops, cheapest, spawns, spawnedSold(shops, spawns)
			m.prices[crystalD], m.prices[wsHelm], m.prices[wsOre] = 650, 2200, 0
			if got := b.productPrice(tt.t, tt.markup); got != tt.want {
				t.Errorf("productPrice(%d, %d) = %d, want %d", tt.t, tt.markup, got, tt.want)
			}
		})
	}
}
