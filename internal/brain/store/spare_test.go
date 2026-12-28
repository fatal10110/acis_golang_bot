package store

import "testing"

// TestSpareScrollSold (#1614): a carried scroll the workshop has no use for is a product, though
// the book lacks its recipe.
func TestSpareScrollSold(t *testing.T) {
	for _, tt := range []struct {
		name  string
		spare bool
	}{{name: "kept"}, {name: "spare", spare: true}} {
		t.Run(tt.name, func(t *testing.T) {
			s := newProductsRig(t, nil)
			s.w.Recipes.Dwarven = []int32{helmRcp}
			s.ss.r.SpareScroll = func(id int32) bool { return tt.spare && id == scrollT }
			if got := s.ss.spareScroll(scrollT); got != tt.spare {
				t.Fatalf("spareScroll = %v, want %v", got, tt.spare)
			}
		})
	}
}
