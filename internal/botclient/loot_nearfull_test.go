package botclient

import (
	"fmt"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestLootNearFullBag holds the last places of the bag (#1560), as the new
// brain's TestFitsNearFullBag does: within bagNear of the limit an item needing a
// place fits only when the bot has a use for it (wantsSlot): gear, a crafting
// material, a recipe scroll it keeps, or what it keeps otherwise. A recipe scroll
// nobody wants, a spellbook and the like are left for the town visit that sells them.
func TestLootNearFullBag(t *testing.T) {
	const (
		keptScroll int32 = 1805
		junkScroll int32 = 1806
		potion     int32 = 1060
		stem       int32 = 1864
		coal       int32 = 1870
		magicBook  int32 = 316
		rod        int32 = 6534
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
		{name: "five places free: a recipe scroll nobody wants is left", n: 75, item: stack(junkScroll)},
		{name: "one place free: a recipe scroll nobody wants is left", n: 79, item: stack(junkScroll)},
		{name: "five places free: a recipe scroll the bot keeps", n: 75, item: stack(keptScroll), want: true},
		{name: "one place free: a recipe scroll the bot keeps", n: 79, item: stack(keptScroll), want: true},
		{name: "no place free: a recipe scroll the bot keeps", n: 80, item: stack(keptScroll)},
		{name: "five places free: a piece of gear", n: 75, item: GroundItem{ObjectID: junkDrop, TemplateID: slotSword, Count: 1}, want: true},
		{name: "five places free: a magic book, which no class wields", n: 75, item: GroundItem{ObjectID: junkDrop, TemplateID: magicBook, Count: 1}, want: true},
		{name: "one place free: a magic book, which no class wields", n: 79, item: GroundItem{ObjectID: junkDrop, TemplateID: magicBook, Count: 1}, want: true},
		{name: "one place free: a fishing rod", n: 79, item: GroundItem{ObjectID: junkDrop, TemplateID: rod, Count: 1}, want: true},
		{name: "no place free: a magic book", n: 80, item: GroundItem{ObjectID: junkDrop, TemplateID: magicBook, Count: 1}},
		{name: "one place free: a new material", n: 79, item: stack(coal), want: true},
		{name: "five places free: what the bot keeps", n: 75, item: stack(potion), want: true},
		{name: "no place free: a herb needs none", n: 80, item: GroundItem{ObjectID: junkDrop, TemplateID: herbOfLife, Count: 1}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newSlotLimitBrain(t, slotLimit, tt.n)
			b.persona.Potions = []int32{potion}
			b.persona.Shop.Keep = []int32{keptScroll}
			b.cfg.Travel.recipes = map[int32]datapack.Recipe{
				1: {ID: 1, ScrollID: keptScroll, Materials: []datapack.Ingredient{{ItemID: coal, Count: 1}}},
				2: {ID: 2, ScrollID: junkScroll},
			}
			b.cfg.Travel.craftItems = indexCraftItems(b.cfg.Travel.recipes)
			b.cfg.Travel.equipment = map[int32]bool{magicBook: true, rod: true}
			if got := b.lootFits(tt.item); got != tt.want {
				t.Fatalf("lootFits = %v, want %v", got, tt.want)
			}
		})
	}
}

// rareStone is a priced template that is no gear.
const rareStone int32 = 9500

// TestLootNearFullBagWants holds the other kinds of item the last places of the
// bag stay free for (wantsSlot): what the party's keeper takes, a piece that
// beats what the bot wears, and a valuable; the same item with the bag a
// place short of that is left.
func TestLootNearFullBagWants(t *testing.T) {
	fill := func(b *Brain, n int) {
		items := []Item{{ObjectID: 0x50000000, TemplateID: adenaID, Count: 100}}
		if worn, ok := b.world.Inventory.Items[201]; ok {
			items = append(items, worn)
		}
		for i := range int32(n - len(items)) {
			items = append(items, Item{ObjectID: 0x50000001 + i, TemplateID: fillerItem + i, Count: 1})
		}
		b.world.Apply(ItemList{Items: items}, t0)
		b.world.Self.InvLimit = slotLimit
	}
	sword := Item{ObjectID: 201, TemplateID: shortSword, Equipped: true, BodySlot: partRHand}
	for _, tt := range []struct {
		name  string
		build func(t *testing.T) (*Brain, GroundItem)
	}{
		{name: "a keeper's item", build: func(t *testing.T) (*Brain, GroundItem) {
			b := newSlotLimitBrain(t, slotLimit, 1)
			b.ploot.orders = []int32{2001}
			return b, GroundItem{ObjectID: junkDrop, TemplateID: 2001, Stackable: true, Count: 1}
		}},
		{name: "a piece that beats the worn one", build: func(t *testing.T) (*Brain, GroundItem) {
			b := newGearBrain(t, 0, sword)
			return b, GroundItem{ObjectID: junkDrop, TemplateID: longSword, Count: 1}
		}},
		{name: "a valuable", build: func(t *testing.T) (*Brain, GroundItem) {
			b := newMeterBrain(t, classHumanFight)
			m := b.cfg.Travel
			m.prices = map[int32]int32{rareStone: 250000}
			m.supply = map[int32]itemSupply{rareStone: {perHour: 1}}
			b.persona.Valuables = DefaultValuablePolicy()
			return b, GroundItem{ObjectID: junkDrop, TemplateID: rareStone, Stackable: true, Count: 1}
		}},
	} {
		for _, free := range []struct {
			n    int
			want bool
		}{{n: 75, want: true}, {n: 79, want: true}, {n: 80}} {
			t.Run(fmt.Sprintf("%s, %d items", tt.name, free.n), func(t *testing.T) {
				b, item := tt.build(t)
				fill(b, free.n)
				if got := b.slotsFit(item); got != free.want {
					t.Fatalf("with %d items of 80: slotsFit = %v, want %v", free.n, got, free.want)
				}
			})
		}
	}
}
