package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestLootNearFullBag holds the last places of the bag (#1560), as the new
// brain's TestFitsNearFullBag does: within bagNear of the limit an item needing a
// place fits only when the bot has a use for it (wantsSlot): a recipe scroll of
// the travel map, or what it keeps. Junk is left for the town visit that sells it.
func TestLootNearFullBag(t *testing.T) {
	const (
		scroll int32 = 1805
		potion int32 = 1060
		stem   int32 = 1864
	)
	stack := func(tpl int32) GroundItem {
		return GroundItem{ObjectID: junkDrop, TemplateID: tpl, Stackable: true, Count: 1}
	}
	tests := []struct {
		name string
		n    int
		item GroundItem
		want bool
	}{
		{name: "six places free: junk", n: 74, item: stack(stem), want: true},
		{name: "five places free: junk is left", n: 75, item: stack(stem)},
		{name: "one place free: junk is left", n: 79, item: stack(stem)},
		{name: "five places free: a recipe scroll", n: 75, item: stack(scroll), want: true},
		{name: "one place free: a recipe scroll", n: 79, item: stack(scroll), want: true},
		{name: "no place free: a recipe scroll", n: 80, item: stack(scroll)},
		{name: "five places free: what the bot keeps", n: 75, item: stack(potion), want: true},
		{name: "no place free: a herb needs none", n: 80, item: GroundItem{ObjectID: junkDrop, TemplateID: herbOfLife, Count: 1}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newSlotLimitBrain(t, slotLimit, tt.n)
			b.persona.Potions = []int32{potion}
			b.cfg.Travel.recipes = map[int32]datapack.Recipe{1: {ID: 1, ScrollID: scroll}}
			if got := b.lootFits(tt.item); got != tt.want {
				t.Fatalf("lootFits = %v, want %v", got, tt.want)
			}
		})
	}
}
