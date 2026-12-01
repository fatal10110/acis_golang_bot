package botclient

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The hunt fixture's templates: Full Plate Armor, its recipe and the
// recipe's scroll (Recipe: Full Plate Armor, 2231), and the far toads'
// template.
const (
	huntPlate       int32 = 356
	huntPlateRcp    int32 = 9141
	huntPlateScroll int32 = 2231
	huntToad              = toadNPC + 2
)

// huntRecipes is the hunt fixture's one recipe: Full Plate Armor from two
// ore, level 1, a Dwarven recipe Create Item 1 reaches.
var huntRecipes = map[int32]datapack.Recipe{
	huntPlateRcp: {
		ID: huntPlateRcp, ScrollID: huntPlateScroll, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: huntPlate, Count: 1},
	},
}

// huntSpots are two level 5 toad spots: the near one at 1,000 of the
// template toadNPC, the far one at 3,000 of huntToad.
func huntSpots() []datapack.Spot {
	far := earnSpot("far", 3000)
	far.Mobs = []datapack.Mob{{NPCID: huntToad, Level: 5, Count: 5, Combat: giantToad}}
	far.Monsters = far.Mobs
	return []datapack.Spot{earnSpot("near", 1000), far}
}

// dropsOf is an NPC template whose one category of kind at chance gives
// item at drop chance, min to max.
func dropsOf(kind datapack.DropKind, chance float64, item int32, drop float64, lo, hi int32) datapack.NPC {
	return datapack.NPC{Drops: []datapack.DropCategory{{Kind: kind, Chance: chance, Drops: []datapack.Drop{{ItemID: item, Min: lo, Max: hi, Chance: drop}}}}}
}

// newHuntBrain is a level 6 squire at the origin picking from spots, playing
// the workshop with Create Item 1 and an empty book, the hunt recipes and
// Full Plate Armor on its travel map, npcs its DROP index.
func newHuntBrain(t *testing.T, npcs map[int32]datapack.NPC, spots ...datapack.Spot) *Brain {
	t.Helper()
	b := newSpotBrain(t, squire6.level, spots...)
	b.persona.Potions = []int32{lesserHealingPotion}
	setSquire(b, squire6, 0)
	b.persona.Workshop = wsPolicy(time.Hour, time.Hour)
	m := b.cfg.Travel
	m.recipes, m.craftItems = huntRecipes, indexCraftItems(huntRecipes)
	m.gear = map[int32]gearItem{huntPlate: {}}
	m.prices = map[int32]int32{huntPlate: 1_000_000, wsOre: 300, wsGem: 400}
	m.drops = indexDrops(npcs)
	b.world.Recipes = RecipeBook{DwarvenKnown: true, CommonKnown: true}
	b.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: 1}
	return b
}

// TestHuntClaim checks the hunt in spot choice (#788): among the spots that
// fit, the one whose monsters drop a wanted item in a DROP category ranks
// ahead of a nearer one without; a spoil-only source for a bot that does
// not spoil (spots_hunt_scroll_test.go has one that does), an item held or
// learned, a merchant's item or HuntWeight 0 adds nothing, so the nearer
// spot is claimed as before; a spot the model rejects or one full to its cap
// is never claimed for its drops, nor one beyond MaxTravel ahead of one
// within it; the project hook adds its ingredients for any preset.
func TestHuntClaim(t *testing.T) {
	scroll := map[int32]datapack.NPC{huntToad: dropsOf(datapack.DropKindDrop, 70, huntPlateScroll, 1, 1, 1)}
	ore := map[int32]datapack.NPC{huntToad: dropsOf(datapack.DropKindDrop, 50, wsOre, 20, 1, 3)}
	learned := func(b *Brain) { b.world.Recipes.Dwarven = []int32{huntPlateRcp} }
	tests := []struct {
		name  string
		npcs  map[int32]datapack.NPC
		spots []datapack.Spot
		edit  func(b *Brain)
		want  int
	}{
		{name: "the scroll drops far: the farther", npcs: scroll, want: 1},
		{name: "no workshop and no project: the nearer", npcs: scroll, edit: func(b *Brain) { b.persona.Workshop = WorkshopPolicy{} }, want: 0},
		{name: "a spoil-only scroll: the nearer", npcs: map[int32]datapack.NPC{huntToad: dropsOf(datapack.DropKindSpoil, 100, huntPlateScroll, 100, 1, 1)}, want: 0},
		{name: "the scroll carried: the nearer", npcs: scroll, edit: func(b *Brain) {
			b.world.Apply(ItemList{Items: []Item{{ObjectID: 900, TemplateID: huntPlateScroll, Count: 1}}}, t0)
		}, want: 0},
		{name: "the scroll stored: the nearer", npcs: scroll, edit: func(b *Brain) {
			b.wh.private.Contents = []WarehouseItem{{TemplateID: huntPlateScroll, Count: 1}}
		}, want: 0},
		{name: "the recipe learned: the nearer", npcs: scroll, edit: learned, want: 0},
		{name: "HuntWeight 0: the nearer", npcs: scroll, edit: func(b *Brain) { b.persona.Spots.HuntWeight = 0 }, want: 0},
		{name: "a drop-only material of a learned target: the farther", npcs: ore, edit: learned, want: 1},
		{name: "a material a merchant sells: the nearer", npcs: ore, edit: func(b *Brain) {
			learned(b)
			b.cfg.Travel.cheapest = map[int32]int32{wsOre: 150}
		}, want: 0},
		{name: "the project's ingredient, no workshop: the farther", npcs: map[int32]datapack.NPC{huntToad: dropsOf(datapack.DropKindDrop, 50, wsGem, 10, 1, 1)}, edit: func(b *Brain) {
			b.persona.Workshop = WorkshopPolicy{}
			b.proj.hunt = map[int32]bool{wsGem: true}
		}, want: 1},
		{
			name:  "the model rejects the drop spot: the nearer",
			npcs:  map[int32]datapack.NPC{toadNPC + 1: dropsOf(datapack.DropKindDrop, 70, huntPlateScroll, 1, 1, 1)},
			spots: []datapack.Spot{earnSpot("near", 1000), wolfSpot("wolves", 3000, 6)},
			want:  0,
		},
		{name: "the drop spot beyond MaxTravel, inside Wander: the nearer", npcs: scroll, edit: func(b *Brain) {
			b.persona.Spots.MaxTravel = 2000
		}, want: 0},
		{name: "the drop spot full: the nearer", npcs: scroll, edit: func(b *Brain) {
			for {
				if _, ok := b.cfg.Spots.claimN([]int{1}, 1); !ok {
					break
				}
			}
		}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spots := tt.spots
			if spots == nil {
				spots = huntSpots()
			}
			b := newHuntBrain(t, tt.npcs, spots...)
			if tt.edit != nil {
				tt.edit(b)
			}
			b.pickSpot(at(time.Second))
			if v := &b.spot; !v.held || v.idx != tt.want {
				t.Fatalf("spot %d held %v, want %d", v.idx, v.held, tt.want)
			}
		})
	}
}

// TestHuntValue checks a spot's hunt value: the wanted item's expected count
// a kill (category x drop x mean count) times its worth, over the monsters
// by their spawn totals, times the kills an hour; a scroll's worth is its
// target's value capped by RecipeValueMax.
func TestHuntValue(t *testing.T) {
	npcs := map[int32]datapack.NPC{huntToad: dropsOf(datapack.DropKindDrop, 70, huntPlateScroll, 2, 1, 3)}
	b := newHuntBrain(t, npcs, huntSpots()...)
	want := b.huntWants()
	if got := want[huntPlateScroll]; got != float64(b.persona.Spots.RecipeValueMax) {
		t.Fatalf("scroll worth %v, want RecipeValueMax %d", got, b.persona.Spots.RecipeValueMax)
	}
	s := &b.cfg.Spots.spots[1]
	kill, ok := b.killTime(s)
	if !ok {
		t.Fatal("no kill time at the far toads")
	}
	each := 0.70 * 0.02 * 2.0
	if got, exp := b.huntValue(s, want), each*want[huntPlateScroll]*3600/kill; math.Abs(got-exp) > 1e-6*exp {
		t.Fatalf("hunt value %v, want %v", got, exp)
	}
	if got := b.huntValue(&b.cfg.Spots.spots[0], want); got != 0 {
		t.Fatalf("near toads hunt value %v, want 0", got)
	}
}

// TestIndexDrops checks the per-NPC DROP and SPOIL index: category x drop
// x mean count, an item named by two categories of a kind summed, a SPOIL
// entry apart from a DROP one, and HERB and CURRENCY categories left out
// with templates dropping nothing.
func TestIndexDrops(t *testing.T) {
	npcs := map[int32]datapack.NPC{
		1: {Drops: []datapack.DropCategory{
			{Kind: datapack.DropKindDrop, Chance: 50, Drops: []datapack.Drop{{ItemID: huntPlateScroll, Min: 1, Max: 3, Chance: 10}, {ItemID: wsOre, Min: 2, Max: 2, Chance: 90}}},
			{Kind: datapack.DropKindDrop, Chance: 100, Drops: []datapack.Drop{{ItemID: huntPlateScroll, Min: 1, Max: 1, Chance: 100}}},
			{Kind: datapack.DropKindSpoil, Chance: 100, Drops: []datapack.Drop{{ItemID: wsGem, Min: 1, Max: 1, Chance: 100}, {ItemID: wsOre, Min: 1, Max: 1, Chance: 40}}},
			{Kind: datapack.DropKindHerb, Chance: 100, Drops: []datapack.Drop{{ItemID: 8600, Min: 1, Max: 1, Chance: 100}}},
			{Kind: datapack.DropKindCurrency, Chance: 70, Drops: []datapack.Drop{{ItemID: adenaID, Min: 10, Max: 20, Chance: 100}}},
		}},
		2: dropsOf(datapack.DropKindSpoil, 100, huntPlateScroll, 100, 1, 1),
		3: dropsOf(datapack.DropKindHerb, 100, 8600, 100, 1, 1),
	}
	got := indexDrops(npcs)
	if _, ok := got[3]; ok || len(got) != 2 {
		t.Fatalf("index %v, want templates 1 and 2", got)
	}
	want := map[int32][]itemDrop{
		1: {{item: huntPlateScroll, each: 0.5*0.1*2 + 1}, {item: wsOre, each: 0.5 * 0.9 * 2}, {item: wsGem, each: 1, spoil: true}, {item: wsOre, each: 0.4, spoil: true}},
		2: {{item: huntPlateScroll, each: 1, spoil: true}},
	}
	for id, ds := range want {
		if len(got[id]) != len(ds) {
			t.Fatalf("template %d drops %v, want %v", id, got[id], ds)
		}
		for i, d := range ds {
			g := got[id][i]
			if g.item != d.item || g.spoil != d.spoil || math.Abs(g.each-d.each) > 1e-9 {
				t.Fatalf("template %d drop %d = %+v, want %+v", id, i, g, d)
			}
		}
	}
}
