package craftplan

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Full Plate Armor's chain as the shipped recipes.xml has it (recipes 28-40
// and 124): items by template id.
const (
	fullPlate, fpaPart, frame, alloy, purity, crystalC, gemC = 356, 1986, 1892, 1890, 1887, 1459, 2131
	silverMold, steelBar, bonePowder, hemp, cokes            = 1886, 1880, 1881, 1878, 1879
	stem, varnish, ironOre, animalBone, coalOre, charcoal    = 1864, 1865, 1869, 1872, 1870, 1871
	silverNugget, purityStone, mithrilOre                    = 1873, 1875, 1876
)

// fpaRecipes are recipe 124 and every recipe under it, with their shipped
// levels, MP and scrolls.
var fpaRecipes = func() map[int32]datapack.Recipe {
	at := func(r datapack.Recipe, lvl, mp, scroll int32) datapack.Recipe {
		r.Level, r.MPCost, r.ScrollID = lvl, mp, scroll
		return r
	}
	out := map[int32]datapack.Recipe{}
	for _, r := range []datapack.Recipe{
		at(rec(124, fullPlate, 1, fpaPart, 11, frame, 4, alloy, 36, purity, 12, crystalC, 140, gemC, 73), 6, 165, 2231),
		at(rec(40, frame, 1, silverMold, 1, purity, 5, mithrilOre, 10), 4, 40, 2147),
		at(rec(38, alloy, 1, purity, 1, steelBar, 2, mithrilOre, 1), 4, 40, 2145),
		at(rec(35, purity, 1, bonePowder, 3, varnish, 3, purityStone, 1), 2, 20, 2142),
		at(rec(34, silverMold, 1, hemp, 5, cokes, 5, silverNugget, 10), 2, 20, 2141),
		at(rec(31, bonePowder, 1, animalBone, 10), 1, 10, 2138),
		at(rec(30, steelBar, 1, varnish, 5, ironOre, 5), 1, 10, 2137),
		at(rec(29, cokes, 1, coalOre, 3, charcoal, 3), 1, 10, 2136),
		at(rec(28, hemp, 1, stem, 5), 1, 10, 2135),
	} {
		out[r.ID] = r
	}
	return out
}()

var fpaBook = []int32{124, 40, 38, 35, 34, 31, 30, 29, 28}

// TestShortfall checks what a chain lacks per base material from a partial
// stock (docs/crafter-market.md, section 2).
func TestShortfall(t *testing.T) {
	// fpaStock is a partial stock: the parts, gemstones and one frame
	// carried, the rest in the private warehouse.
	fpaStock := func() Input {
		return Input{
			Inventory: map[int32]int64{fpaPart: 11, gemC: 73, frame: 1},
			Stock:     map[int32]int64{purity: 2, varnish: 50, mithrilOre: 20, crystalC: 100, adenaID: 1000000},
			// A clan warehouse and its reservations are ignored in
			// own-stock mode.
			Warehouse: map[int32]int64{alloy: 36, stem: 1000},
			Reserved:  map[int32]int64{varnish: 50},
			Recipes:   fpaRecipes, Book: fpaBook, DwarvenLevel: 6, CommonLevel: 0, MaxMP: 500,
		}
	}
	workshop := func(book []int32, lvl int32) Input {
		// A customer with no craft of its own plans the chain the
		// workshop's book and Create Item level craft.
		return Input{
			Inventory: map[int32]int64{varnish: 5, mithrilOre: 2},
			Recipes:   fpaRecipes, Book: book, DwarvenLevel: lvl,
		}
	}
	cases := []struct {
		name   string
		in     Input
		recipe int32
		times  int64
		want   Need
	}{
		{
			name: "full plate armor from a partial stock", in: fpaStock(), recipe: 124, times: 1,
			want: Need{
				Steps: steps(28, 15, 29, 15, 34, 3, 31, 39, 35, 13, 40, 3,
					31, 108, 35, 36, 30, 72, 38, 36,
					31, 36, 35, 12, 124, 1),
				Takes: ing(crystalC, 100, varnish, 50, mithrilOre, 20, purity, 2, frame, 1, fpaPart, 11, gemC, 73),
				Lacks: ing(crystalC, 40, stem, 75, varnish, 493, ironOre, 360, coalOre, 45, charcoal, 45,
					animalBone, 1830, silverNugget, 30, purityStone, 61, mithrilOre, 46),
			},
		},
		{
			name: "full plate armor from nothing is its whole need", in: Input{Recipes: fpaRecipes, Book: fpaBook, DwarvenLevel: 6},
			recipe: 124, times: 1,
			want: Need{
				Steps: steps(28, 20, 29, 20, 34, 4, 31, 60, 35, 20, 40, 4,
					31, 108, 35, 36, 30, 72, 38, 36,
					31, 36, 35, 12, 124, 1),
				Lacks: ing(crystalC, 140, stem, 100, varnish, 564, ironOre, 360, coalOre, 60, charcoal, 60,
					animalBone, 2040, silverNugget, 40, purityStone, 68, mithrilOre, 76, fpaPart, 11, gemC, 73),
			},
		},
		{
			name: "a workshop without the varnish of purity recipe", in: workshop([]int32{38, 30}, 4), recipe: 38, times: 2,
			want: Need{
				Steps: steps(30, 4, 38, 2),
				Takes: ing(varnish, 5, mithrilOre, 2),
				Lacks: ing(varnish, 15, ironOre, 20, purity, 2),
			},
		},
		{
			name: "a workshop holding the recipe under its level", in: workshop([]int32{38, 35, 31, 30}, 1), recipe: 38, times: 2,
			// Only steel (level 1) is crafted below: varnish of purity
			// (level 2) is a base material for this workshop.
			want: Need{
				Steps: steps(30, 4, 38, 2),
				Takes: ing(varnish, 5, mithrilOre, 2),
				Lacks: ing(varnish, 15, ironOre, 20, purity, 2),
			},
		},
		{
			name: "a workshop crafting it all", in: workshop([]int32{38, 35, 31, 30}, 4), recipe: 38, times: 2,
			want: Need{
				Steps: steps(31, 6, 35, 2, 30, 4, 38, 2),
				Takes: ing(varnish, 5, mithrilOre, 2),
				Lacks: ing(varnish, 21, ironOre, 20, animalBone, 60, purityStone, 2),
			},
		},
		{
			name: "a step yielding ten credits its leftover", in: input(nil, 40, 50), recipe: 50, times: 3,
			want: Need{Steps: steps(40, 2, 50, 3), Lacks: ing(wood, 2, tip, 3)},
		},
		{
			name: "adena is listed, never taken", in: input(map[int32]int64{adenaID: 1000}, 120), recipe: 120, times: 1,
			want: Need{Steps: steps(120, 1), Lacks: ing(adenaID, 100)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Shortfall(tc.in, DefaultConfig(), tc.recipe, tc.times)
			if !ok {
				t.Fatal("not planned")
			}
			got.Work = 0
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got\n%+v\nwant\n%+v", got, tc.want)
			}
		})
	}
}

// TestShortfallRefused checks the inputs Shortfall refuses and its work
// bound.
func TestShortfallRefused(t *testing.T) {
	in := Input{Recipes: fpaRecipes, Book: fpaBook, DwarvenLevel: 6}
	if _, ok := Shortfall(in, DefaultConfig(), 999, 1); ok {
		t.Error("planned an unknown recipe")
	}
	if _, ok := Shortfall(in, DefaultConfig(), 124, 0); ok {
		t.Error("planned zero crafts")
	}
	got, ok := Shortfall(in, Config{MaxWork: 5}, 124, 1)
	if !ok || !got.Exhausted || got.Work != 5 {
		t.Errorf("got %+v, want exhausted at 5 nodes", got)
	}
}

// TestTargets checks the products a crafter aims at: reach now or at the
// next level, a recipe target outside the book, value by demand weight.
func TestTargets(t *testing.T) {
	far := withLevel(rec(140, 1140, 1, steel, 1), 4)
	gear := map[int32]int64{weapon: 1, ring: 2, hilt: 1, 1140: 1}
	lvl := func(in Input, dwarven int32) Input { in.DwarvenLevel = dwarven; return in }
	withFar := func(in Input) Input { in.Recipes = withRecipe(far); return in }
	cases := []struct {
		name string
		in   Input
		gear map[int32]int64
		want []Target
	}{
		{
			name: "next level is a recipe target, the book's variant first",
			in:   withFar(lvl(input(nil, 25, 61), 1)), gear: gear,
			want: []Target{
				{Product: weapon, Recipe: 30, Scroll: weaponScroll, Value: 5000},
				{Product: ring, Recipe: 61, Scroll: 5061, Learned: true, Value: 2000},
				{Product: hilt, Recipe: 25, Scroll: 5025, Learned: true, Value: 500},
			},
		},
		{
			name: "no book entry takes the surer recipe",
			in:   lvl(input(nil), 2), gear: map[int32]int64{ring: 1},
			want: []Target{{Product: ring, Recipe: 60, Scroll: 5060, Value: 1000}},
		},
		{
			name: "no craft has no target", in: lvl(input(nil, 25), 0), gear: gear,
		},
		{
			name: "full plate armor under Create Item 6 is a recipe target",
			in:   Input{Recipes: fpaRecipes, Prices: map[int32]int32{fullPlate: 1000000}, DwarvenLevel: 5},
			gear: map[int32]int64{fullPlate: 3},
			want: []Target{{Product: fullPlate, Recipe: 124, Scroll: 2231, Value: 3000000}},
		},
		{
			name: "a craft making many is worth all of them",
			in: Input{
				Recipes:      map[int32]datapack.Recipe{20: {ID: 20, ScrollID: 1804, Level: 2, SuccessRate: 100, Dwarven: true, Product: datapack.Ingredient{ItemID: 1463, Count: 156}}},
				Prices:       map[int32]int32{1463: 10},
				Book:         []int32{20},
				DwarvenLevel: 2,
			},
			gear: map[int32]int64{1463: 1},
			want: []Target{{Product: 1463, Recipe: 20, Scroll: 1804, Learned: true, Value: 1560}},
		},
		{
			name: "full plate armor in the book",
			in:   Input{Recipes: fpaRecipes, Prices: map[int32]int32{fullPlate: 1000000}, Book: fpaBook, DwarvenLevel: 6},
			gear: map[int32]int64{fullPlate: 1},
			want: []Target{{Product: fullPlate, Recipe: 124, Scroll: 2231, Learned: true, Value: 1000000}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Targets(tc.in, tc.gear); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got\n%+v\nwant\n%+v", got, tc.want)
			}
		})
	}
}

// TestBuildStock checks own-stock mode: the plan takes from Stock in place
// of the clan warehouse, and the board's reservations do not apply.
func TestBuildStock(t *testing.T) {
	in := input(map[int32]int64{ore: 1000, coal: 1000}, 10, 110)
	in.Stock = map[int32]int64{ore: 10, coal: 10}
	in.Reserved = map[int32]int64{ore: 10}
	got := Build(in, DefaultConfig())
	want := Plan{
		Withdraw: ing(ore, 10, coal, 10),
		Chains:   []Chain{{Product: blade, Count: 1, Order: -1, Margin: 800, Steps: steps(10, 2, 110, 1)}},
	}
	got.Work = 0
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%+v\nwant\n%+v", got, want)
	}
}

// TestShortfallShipped checks fpaRecipes against the shipped recipes.xml
// when BOT_DATAPACK_XML names it (skipped otherwise), and Full Plate
// Armor's whole need on the full recipe set.
func TestShortfallShipped(t *testing.T) {
	in := shippedInput(t)
	for id, want := range fpaRecipes {
		got := in.Recipes[id]
		if got.Level != want.Level || got.ScrollID != want.ScrollID || got.MPCost != want.MPCost ||
			got.Product != want.Product || !reflect.DeepEqual(got.Materials, want.Materials) {
			t.Errorf("recipe %d is %+v, test has %+v", id, got, want)
		}
	}
	in.Warehouse, in.Orders = nil, nil
	got, ok := Shortfall(in, DefaultConfig(), 124, 1)
	if !ok || got.Exhausted || len(got.Takes) != 0 {
		t.Fatalf("got %+v", got)
	}
	want, _ := Shortfall(Input{Recipes: fpaRecipes, Book: fpaBook, DwarvenLevel: 6}, DefaultConfig(), 124, 1)
	if !reflect.DeepEqual(got.Lacks, want.Lacks) {
		t.Errorf("shipped lacks %v, want %v", got.Lacks, want.Lacks)
	}
}
