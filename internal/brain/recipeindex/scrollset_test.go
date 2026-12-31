package recipeindex

import (
	"math"
	"math/rand/v2"
	"testing"
)

// TestScrollSetIsTheScrolls holds the set of scroll templates to the keys of the scroll table (#1613),
// over random tables and ids: below zero, past the set's end and at its word edges among them.
func TestScrollSetIsTheScrolls(t *testing.T) {
	for seed := range uint64(50) {
		rng := rand.New(rand.NewPCG(seed, 1613))
		table := map[int32]int32{}
		for id := range int32(rng.IntN(40)) {
			// A recipe in four has no scroll.
			if rng.IntN(4) == 0 {
				table[id+1] = 0
			} else {
				table[id+1] = int32(1 + rng.IntN(700))
			}
		}
		x := Of(mapOf(table))
		if x.ScrollSet == nil {
			t.Fatalf("seed %d: no set", seed)
		}
		ids := []int32{math.MinInt32, -65, -64, -1, 0, 63, 64, 127, 128, 701, 767, 768, math.MaxInt32}
		for id := range int32(900) {
			ids = append(ids, id-100)
		}
		for _, id := range ids {
			if got, want := x.ScrollSet.Has(id), len(x.Scrolls[id]) > 0; got != want {
				t.Fatalf("seed %d: Has(%d) = %v, want %v", seed, id, got, want)
			}
		}
	}
}
