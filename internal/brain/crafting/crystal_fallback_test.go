package crafting

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// keeps wires r's Deps.KeepsFallback to object obj.
func keeps(r *rig, obj int32) {
	r.c.d.KeepsFallback = func(it botclient.Item) bool { return it.ObjectID == obj }
}

// TestCrystalExchangeKeepsFallback (#1704): the Crystal C batch does not count the weapon
// gear holds to fall back to as one of the swords already carried, so with it the batch
// buys as many as with no sword, and one is left of the template after the trade.
func TestCrystalExchangeKeepsFallback(t *testing.T) {
	const held = 700
	sword := func(obj int32) Item { return Item{ObjectID: obj, TemplateID: csArtisan, Count: 1} }
	for _, c := range []struct {
		name  string
		items []Item
		buy   []int32
	}{
		{name: "the held sword alone", items: []Item{sword(held)}, buy: []int32{csArtisan, csArtisan}},
		{name: "the held sword and one more", items: []Item{sword(held), sword(701)}, buy: []int32{csArtisan}},
		{name: "the held sword and two more", items: []Item{sword(held), sword(701), sword(702)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := workshopRig(t, 2, false, 0, 1, append([]Item{stackOf(10, adenaItem, 5000000)}, c.items...)...)
			keeps(r, held)
			o, ok := r.c.CrystalExchange()
			if !ok || !slices.Equal(o.Buy, c.buy) {
				t.Fatalf("CrystalExchange = %v %v, want to buy %v", o.Buy, ok, c.buy)
			}
		})
	}
}

// TestCrystalStockKeepsFallback (#1704): the Crystal C stock floor does not count the C
// weapon gear holds to fall back to, which the craft step never crystallizes, and counts
// another copy of it.
func TestCrystalStockKeepsFallback(t *testing.T) {
	const held = 700
	dual := func(obj int32) Item { return Item{ObjectID: obj, TemplateID: csDualC, Count: 1} }
	for _, c := range []struct {
		name  string
		items []Item
		short bool
	}{
		{name: "the held weapon alone", items: []Item{dual(held)}, short: true},
		{name: "another weapon alone", items: []Item{dual(701)}},
		{name: "the held weapon and a copy", items: []Item{dual(held), dual(701)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := workshopRig(t, 2, false, 0, 1, c.items...)
			keeps(r, held)
			if got := r.c.crystalCShort(); got != c.short {
				t.Fatalf("crystalCShort = %v, want %v", got, c.short)
			}
		})
	}
}
