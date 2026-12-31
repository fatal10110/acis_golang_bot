package view

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestShelfWaitedIntermediate (#1614): a full page also makes room for an intermediate its book
// waits for that no monster gives, however many know it, and never by deleting a recipe whose
// chain takes it.
func TestShelfWaitedIntermediate(t *testing.T) {
	const direct, deep, frame, old, inter, chance, hard int32 = 1, 2, 3, 4, 5, 6, 7
	const varnish, frameItem, coal int32 = 500, 600, 700
	rcp := func(id, product, rate, level int32, material int32) datapack.Recipe {
		return datapack.Recipe{
			ID: id, Level: level, Dwarven: true, SuccessRate: rate,
			Product: datapack.Ingredient{ItemID: product, Count: 1}, Materials: []datapack.Ingredient{{ItemID: material, Count: 1}},
		}
	}
	recipes := map[int32]datapack.Recipe{
		direct: rcp(direct, 101, 100, 1, varnish),
		deep:   rcp(deep, 102, 100, 1, frameItem),
		frame:  rcp(frame, frameItem, 100, 1, varnish),
		old:    rcp(old, 104, 100, 1, coal),
		inter:  rcp(inter, varnish, 100, 1, coal),
		chance: rcp(chance, varnish, 60, 1, coal),
		hard:   rcp(hard, varnish, 100, 3, coal),
	}
	noMonster := func(item int32) bool { return item != varnish && item != frameItem }
	dropped := func(int32) bool { return true }
	for _, tt := range []struct {
		name  string
		needs map[int32]bool
		given func(int32) bool
		id    int32
		room  bool
		spare bool
	}{
		{name: "waited for", needs: map[int32]bool{varnish: true}, given: noMonster, id: inter, room: true},
		{name: "a monster gives it", needs: map[int32]bool{varnish: true}, given: dropped, id: inter, spare: true},
		{name: "not told what monsters give", needs: map[int32]bool{varnish: true}, id: inter, spare: true},
		{name: "nothing of the book waits", needs: map[int32]bool{}, given: noMonster, id: inter, spare: true},
		{name: "a chance recipe", needs: map[int32]bool{varnish: true}, given: noMonster, id: chance, spare: true},
		{name: "above the craft", needs: map[int32]bool{varnish: true}, given: noMonster, id: hard},
	} {
		t.Run(tt.name, func(t *testing.T) {
			knowers := make(map[int32]int)
			for id := range recipes {
				knowers[id] = 2
			}
			s := Shelf{
				recipes: recipes, knowers: knowers, needs: tt.needs,
				full: map[bool]bool{true: true}, held: []int32{direct, deep, frame, old}, levels: map[bool]int32{true: 1},
				isShot: func(int32) bool { return false },
			}.Given(tt.given)
			if got := s.Spare(tt.id); got != tt.spare {
				t.Fatalf("before MakingRoom Spare(%d) = %v, want %v", tt.id, got, tt.spare)
			}
			s = s.MakingRoom(func(int32) bool { return false }, map[int32][]int32{varnish: {inter, chance, hard}, frameItem: {frame}})
			if got := s.Takes(tt.id); got != tt.room {
				t.Fatalf("Takes(%d) = %v, want %v", tt.id, got, tt.room)
			}
			if !tt.room {
				return
			}
			if got := s.VictimsFor(tt.id); !slices.Equal(got, []int32{old}) {
				t.Fatalf("victims = %v, want only the recipe whose chain takes no Varnish", got)
			}
		})
	}
}
