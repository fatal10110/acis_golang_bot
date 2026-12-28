package view

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestShelfMakingRoom (#1614): a full page takes only a recipe the fleet is short of, that the book
// lacks and the craft reaches now, and only while a recipe of the page may be deleted: one two other
// workshops know that is not kept.
func TestShelfMakingRoom(t *testing.T) {
	const old, rare, other, hard, common int32 = 1, 2, 3, 4, 5
	recipes := map[int32]datapack.Recipe{
		old:    {ID: old, Level: 1, Dwarven: true},
		rare:   {ID: rare, Level: 1, Dwarven: true},
		other:  {ID: other, Level: 1, Dwarven: true},
		hard:   {ID: hard, Level: 3, Dwarven: true},
		common: {ID: common, Level: 1},
	}
	shelf := func(knowers map[int32]int) Shelf {
		return Shelf{
			recipes: recipes, knowers: knowers, needs: map[int32]bool{},
			full: map[bool]bool{true: true}, held: []int32{old, other}, levels: map[bool]int32{true: 1, false: 1},
			isShot: func(int32) bool { return false },
		}
	}
	none := func(int32) bool { return false }
	for _, tt := range []struct {
		name    string
		knowers map[int32]int
		keep    func(int32) bool
		id      int32
		want    bool
	}{
		{name: "a short recipe, a victim", knowers: map[int32]int{old: 2}, keep: none, id: rare, want: true},
		{name: "one other knows the new one", knowers: map[int32]int{old: 2, rare: 1}, keep: none, id: rare, want: true},
		{name: "two others know the new one", knowers: map[int32]int{old: 2, rare: 2}, keep: none, id: rare},
		{name: "only one other knows the book's", knowers: map[int32]int{old: 1}, keep: none, id: rare},
		{name: "the book's is kept", knowers: map[int32]int{old: 2}, keep: func(id int32) bool { return id == old }, id: rare},
		{name: "a recipe the book has", knowers: map[int32]int{old: 2}, keep: none, id: other},
		{name: "above the craft", knowers: map[int32]int{old: 2}, keep: none, id: hard},
		{name: "the common page is not full", knowers: map[int32]int{old: 2}, keep: none, id: common},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := shelf(tt.knowers)
			if tt.id != common && s.Takes(tt.id) {
				t.Fatal("a full page takes nothing before MakingRoom")
			}
			s = s.MakingRoom(tt.keep, nil)
			if got := s.MakesRoom(tt.id); got != tt.want {
				t.Fatalf("MakesRoom(%d) = %v, want %v", tt.id, got, tt.want)
			}
			if tt.id != common && s.Takes(tt.id) != tt.want {
				t.Fatalf("Takes(%d) = %v, want %v", tt.id, !tt.want, tt.want)
			}
		})
	}
	if got := shelf(map[int32]int{old: 2}).MakingRoom(none, nil).VictimsFor(rare); !slices.Equal(got, []int32{old}) {
		t.Fatalf("victims = %v, want the book's one", got)
	}
}

// TestBookSum: two books of one size differ, the order of a page does not.
func TestBookSum(t *testing.T) {
	sum := func(ids ...int32) uint64 { return BookSum(&botclient.RecipeBook{Dwarven: ids}) }
	if sum(1, 2, 3) == sum(1, 2, 4) || sum(1, 4) == sum(2, 3) {
		t.Fatal("two books of one size add up alike")
	}
	if sum(1, 2, 3) != sum(3, 1, 2) {
		t.Fatal("the order of a page changes the sum")
	}
}
