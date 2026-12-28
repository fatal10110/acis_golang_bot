package view

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestShelfSpare (#1614): the book has no use for a recipe it holds, or for one of a full page that
// enough others know; a full page with no victim and a recipe above the craft keep the scroll.
func TestShelfSpare(t *testing.T) {
	const old, rare, hard, common int32 = 1, 2, 3, 4
	recipes := map[int32]datapack.Recipe{
		old:    {ID: old, Level: 1, Dwarven: true},
		rare:   {ID: rare, Level: 1, Dwarven: true},
		hard:   {ID: hard, Level: 3, Dwarven: true},
		common: {ID: common, Level: 1},
	}
	for _, tt := range []struct {
		name    string
		place   bool
		common  bool
		knowers int
		id      int32
		want    bool
	}{
		{name: "full, two know it", knowers: EnoughKnowers, id: rare, want: true},
		{name: "full, one knows it", knowers: 1, id: rare},
		{name: "full, above the craft, two know it", knowers: EnoughKnowers, id: hard, want: true},
		{name: "full, above the craft, one knows it", knowers: 1, id: hard},
		{name: "a place, two know it", place: true, knowers: EnoughKnowers, id: rare},
		{name: "the other page is full", knowers: EnoughKnowers, id: common},
		{name: "in the book", place: true, id: old, want: true},
		{name: "no such recipe", common: true, knowers: EnoughKnowers, id: 9},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := Shelf{
				recipes: recipes, knowers: map[int32]int{tt.id: tt.knowers}, needs: map[int32]bool{},
				full: map[bool]bool{true: !tt.place, false: tt.common}, held: []int32{old}, levels: map[bool]int32{true: 1, false: 1},
				isShot: func(int32) bool { return false },
			}
			if got := s.Spare(tt.id); got != tt.want {
				t.Fatalf("Spare(%d) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
	if (Shelf{}).Spare(rare) {
		t.Error("the zero Shelf has a use for every recipe")
	}
}
