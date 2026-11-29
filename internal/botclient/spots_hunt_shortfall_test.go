package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// huntOreNPCs is the far toads dropping ore in a DROP category.
var huntOreNPCs = map[int32]datapack.NPC{huntToad: dropsOf(datapack.DropKindDrop, 50, wsOre, 20, 1, 3)}

// TestHuntShortfall checks the hunt's materials against the stock (#826): a
// learned target's base material is wanted, at its reference price by
// HuntWeight, only while the inventory and the private warehouse together
// lack it for a craft; held in full, carried, stored or split, it adds no
// hunt value and the nearer spot is claimed.
func TestHuntShortfall(t *testing.T) {
	carry := func(n int32) func(b *Brain) {
		return func(b *Brain) {
			b.world.Apply(ItemList{Items: []Item{{ObjectID: 900, TemplateID: wsOre, Count: n}}}, t0)
		}
	}
	store := func(n int32) func(b *Brain) {
		return func(b *Brain) { b.wh.private.Contents = []WarehouseItem{{TemplateID: wsOre, Count: n}} }
	}
	tests := []struct {
		name   string
		edits  []func(b *Brain)
		wanted bool
		spot   int
	}{
		{name: "none held: wanted, the farther", wanted: true, spot: 1},
		{name: "one carried: wanted, the farther", edits: []func(b *Brain){carry(1)}, wanted: true, spot: 1},
		{name: "one stored: wanted, the farther", edits: []func(b *Brain){store(1)}, wanted: true, spot: 1},
		{name: "two carried: held in full, the nearer", edits: []func(b *Brain){carry(2)}, spot: 0},
		{name: "two stored: held in full, the nearer", edits: []func(b *Brain){store(2)}, spot: 0},
		{name: "one carried, one stored: held in full, the nearer", edits: []func(b *Brain){carry(1), store(1)}, spot: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newHuntBrain(t, huntOreNPCs, huntSpots()...)
			b.world.Recipes.Dwarven = []int32{huntPlateRcp}
			for _, e := range tt.edits {
				e(b)
			}
			got, ok := b.huntWants()[wsOre]
			if ok != tt.wanted {
				t.Fatalf("ore wanted %v (worth %v), want %v", ok, got, tt.wanted)
			}
			if exp := 300 * b.persona.Spots.HuntWeight; ok && got != exp {
				t.Fatalf("ore worth %v, want %v", got, exp)
			}
			b.pickSpot(at(time.Second))
			if v := &b.spot; !v.held || v.idx != tt.spot {
				t.Fatalf("spot %d held %v, want %d", v.idx, v.held, tt.spot)
			}
		})
	}
}

// TestHuntShortfallCache checks the shortfall is planned again only on a
// change (#826): spot picks and further hunt wants reuse it, a change of an
// item no recipe uses keeps it, and a change of the crafting stock, carried
// or stored, or of the book plans it again.
func TestHuntShortfallCache(t *testing.T) {
	b := newHuntBrain(t, huntOreNPCs, huntSpots()...)
	b.world.Recipes.Dwarven = []int32{huntPlateRcp}
	if _, ok := b.huntWants()[wsOre]; !ok {
		t.Fatal("ore not wanted with none held")
	}
	// plant marks the cached shortfall: wsGem wanted means it was reused.
	plant := func() { b.ws.hunt.lacks[wsGem] = true }
	reused := func(step string, want bool) {
		t.Helper()
		if _, ok := b.huntWants()[wsGem]; ok != want {
			t.Fatalf("%s: cache reused %v, want %v", step, ok, want)
		}
	}
	plant()
	for range 3 {
		b.huntWants()
	}
	b.pickSpot(at(time.Second))
	reused("after spot picks", true)

	b.world.Apply(ItemList{Items: []Item{{ObjectID: 901, TemplateID: lesserHealingPotion, Count: 5}}}, t0)
	reused("a potion carried", true)

	b.world.Apply(ItemList{Items: []Item{{ObjectID: 901, TemplateID: lesserHealingPotion, Count: 5}, {ObjectID: 900, TemplateID: wsOre, Count: 2}}}, t0)
	reused("ore carried", false)
	if _, ok := b.huntWants()[wsOre]; ok {
		t.Fatal("ore wanted with two carried")
	}

	plant()
	b.world.Apply(ItemList{Items: []Item{{ObjectID: 900, TemplateID: wsOre, Count: 1}}}, t0)
	reused("one ore deposited", false)
	plant()
	b.wh.private.Contents = []WarehouseItem{{TemplateID: wsOre, Count: 1}}
	reused("one ore stored", false)
	if _, ok := b.huntWants()[wsOre]; ok {
		t.Fatal("ore wanted with one carried and one stored")
	}

	plant()
	b.world.Recipes.Dwarven = nil
	reused("the recipe forgotten", false)
	if _, ok := b.huntWants()[wsOre]; ok {
		t.Fatal("ore wanted with no learned target")
	}
}
