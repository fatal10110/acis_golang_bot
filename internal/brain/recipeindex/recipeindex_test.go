package recipeindex

import (
	"maps"
	"slices"
	"sync"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// mapOf is a travel map whose recipes teach from the scroll templates of scrolls, by recipe id.
func mapOf(scrolls map[int32]int32) *botclient.TravelMap {
	recipes := map[int32]datapack.Recipe{}
	for id, s := range scrolls {
		recipes[id] = datapack.Recipe{ID: id, ScrollID: s}
	}
	return botclient.NewTravelMap(&datapack.Datapack{Spawnlist: &datapack.Spawnlist{}, Recipes: recipes}, botclient.SupplyConfig{})
}

// check holds x to the ids and the scroll table, every slice with no room an append could write in.
func check(t *testing.T, x *Index, ids []int32, scrolls map[int32][]int32) {
	t.Helper()
	if !slices.Equal(x.IDs, ids) || cap(x.IDs) != len(x.IDs) {
		t.Errorf("IDs = %v (cap %d), want %v, clipped", x.IDs, cap(x.IDs), ids)
	}
	if !maps.EqualFunc(x.Scrolls, scrolls, slices.Equal[[]int32]) {
		t.Errorf("Scrolls = %v, want %v", x.Scrolls, scrolls)
	}
	for s, got := range x.Scrolls {
		if cap(got) != len(got) {
			t.Errorf("Scrolls[%d] has room for %d, want %d", s, cap(got), len(got))
		}
	}
}

func TestOf(t *testing.T) {
	tests := []struct {
		name    string
		recipes map[int32]int32
		ids     []int32
		scrolls map[int32][]int32
	}{
		{name: "no recipes", scrolls: map[int32][]int32{}},
		{
			name:    "one scroll of three recipes, in id order",
			recipes: map[int32]int32{9: 100, 3: 100, 5: 100, 4: 200},
			ids:     []int32{3, 4, 5, 9},
			scrolls: map[int32][]int32{100: {3, 5, 9}, 200: {4}},
		},
		{
			name:    "a recipe no scroll teaches",
			recipes: map[int32]int32{1: 0, 2: 100},
			ids:     []int32{1, 2},
			scrolls: map[int32][]int32{100: {2}},
		},
		{
			// Five ids, so the sorted list grew past them.
			name:    "a recipe a scroll",
			recipes: map[int32]int32{1: 11, 2: 12, 3: 13, 4: 14, 5: 15},
			ids:     []int32{1, 2, 3, 4, 5},
			scrolls: map[int32][]int32{11: {1}, 12: {2}, 13: {3}, 14: {4}, 15: {5}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, Of(mapOf(tt.recipes)), tt.ids, tt.scrolls)
		})
	}
}

// TestOfBuildsOnce holds that a travel map's index is built once, and that another travel map is
// never read through it.
func TestOfBuildsOnce(t *testing.T) {
	a, b := mapOf(map[int32]int32{1: 100}), mapOf(map[int32]int32{2: 200})
	first := Of(a)
	if Of(a) != first {
		t.Error("the index of one travel map was built twice")
	}
	check(t, Of(b), []int32{2}, map[int32][]int32{200: {2}})
	check(t, Of(a), []int32{1}, map[int32][]int32{100: {1}})
}

// TestOfConcurrently holds that bots that ask at once get one index (CI runs it with -race).
func TestOfConcurrently(t *testing.T) {
	tm := mapOf(map[int32]int32{1: 100, 2: 100, 3: 200})
	got := make([]*Index, 32)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() {
			<-start
			got[i] = Of(tm)
		})
	}
	close(start)
	wg.Wait()
	for i, x := range got {
		if x != got[0] {
			t.Fatalf("goroutine %d got its own index", i)
		}
	}
	check(t, got[0], []int32{1, 2, 3}, map[int32][]int32{100: {1, 2}, 200: {3}})
}

// TestInters holds the ungraded intermediates' scrolls: every recipe such a scroll teaches makes a
// product with no grade that is no weapon or armor.
func TestInters(t *testing.T) {
	const plain, graded, armor, gradedArmor = 1, 2, 3, 4
	recipe := func(scroll, product int32) datapack.Recipe {
		return datapack.Recipe{ScrollID: scroll, Product: datapack.Ingredient{ItemID: product, Count: 1}}
	}
	got := build(map[int32]datapack.Recipe{
		1: recipe(10, plain),
		2: recipe(20, graded),
		3: recipe(30, armor),
		4: recipe(40, gradedArmor),
		5: recipe(50, plain), 6: recipe(50, plain),
		7: recipe(60, plain), 8: recipe(60, graded),
		9: recipe(70, armor), 10: recipe(70, plain),
		11: recipe(0, plain),
	}, map[int32]int{graded: 1, gradedArmor: 1}, map[int32]bool{armor: true, gradedArmor: true}).Inters
	if want := map[int32]bool{10: true, 50: true}; !maps.Equal(got, want) {
		t.Errorf("Inters = %v, want %v", got, want)
	}
}
