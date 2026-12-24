package project

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestMargin is a chain's margin at reference prices: the product's value less its base materials'; no
// answer for a chain that does not plan or an item with no price.
func TestMargin(t *testing.T) {
	tests := []struct {
		name   string
		recipe int32
		mod    func(dp *datapack.Datapack)
		want   int64
		ok     bool
	}{
		{name: "the chain's margin", recipe: rProd, want: 500000 - 100 - 50 - 2*300, ok: true},
		{name: "a product with no price", recipe: rProd, mod: func(dp *datapack.Datapack) { delete(dp.Prices, prod) }},
		{name: "a material with no price", recipe: rProd, mod: func(dp *datapack.Datapack) { delete(dp.Prices, gem) }},
		{name: "a recipe of no chain", recipe: 999},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dp := datapackOf()
			if tt.mod != nil {
				tt.mod(dp)
			}
			r := newRigDP(t, dp, nil, nil, adena(5000))
			got, ok := r.pj.margin(tt.recipe)
			if ok != tt.ok || (ok && got != tt.want) {
				t.Fatalf("margin = %d, %v, want %d, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}
